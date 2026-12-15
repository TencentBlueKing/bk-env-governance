package environment

import (
	"bytes"
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type templateApply struct {
	template     *model.EnvironmentTemplate
	environment  *model.Environment
	config       *pb.EnvironmentConfig
	annotations  model.StringMap
	preview      *ApplyManifest
	renderedYAML string
	deployError  string
}

// CreateEnvironmentFromTemplate 在所属空间预检或仅创建新的环境。
func (s *Service) CreateEnvironmentFromTemplate(
	ctx context.Context, req *pb.CreateEnvironmentFromTemplateRequest,
) (*pb.CreateEnvironmentResponse, error) {
	if !namePattern.MatchString(req.GetName()) {
		return nil, toGRPCError(ErrInvalidName)
	}
	spaceID, err := s.templateSpace(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}
	tmpl, err := s.scopedTemplate(ctx, spaceID, req.GetTemplateId())
	if err != nil {
		return nil, err
	}
	if err := checkUsableTemplate(tmpl, req.GetTemplateVersion()); err != nil {
		return nil, err
	}
	deploy := req.GetAutoDeploy()
	if req.Deploy != nil {
		deploy = req.GetDeploy()
	}
	if deploy && !req.GetDryRun() {
		if err := auth.Authorize(ctx, s.authorizer, spaceID, auth.PermEnvDeploy, "space", ""); err != nil {
			return nil, err
		}
	}
	metadata := ApplyManifestMetadata{
		Name: req.GetName(), DisplayName: req.GetDisplayName(), Description: req.GetDescription(),
		BcsProject: req.GetBcsProject().GetProjectCode(), Labels: req.GetLabels(),
	}
	if numbering := req.GetNumbering(); numbering != nil {
		metadata.Numbering = &ApplyManifestNumbering{Count: int(numbering.GetCount())}
	}
	variables, err := templateVariables(tmpl)
	if err != nil {
		return nil, err
	}
	manifest, err := renderTemplateManifest(tmpl.ManifestYAML, variables, req.GetVariables(), metadata)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "template render: %s", redact.SafeErrorMessage(err))
	}
	yamlContent, err := MarshalApplyManifest(manifest)
	if err != nil {
		return nil, templateStorageError(err)
	}
	origin := &templateApply{template: tmpl, config: req.GetConfig()}
	// 预检另行渲染敏感变量占位值，避免敏感变量流入没有 x-secret 注解的字段。
	if req.GetDryRun() {
		values, err := templateValues(variables, req.GetVariables(), false)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "模板变量无效")
		}
		for _, variable := range variables {
			if variable.GetSensitive() {
				values[variable.Name] = redact.Masked
			}
		}
		origin.preview, err = decodeTemplateManifest(tmpl.ManifestYAML, values, &metadata)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "无法生成脱敏模板预览")
		}
	}
	result, err := s.applyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: spaceID, YamlContent: yamlContent, DryRun: req.GetDryRun(), Deploy: deploy,
	}, origin)
	if err != nil {
		return nil, err
	}
	out := &pb.CreateEnvironmentResponse{
		DryRun: result.GetDryRun(), RenderedYaml: origin.renderedYAML,
		Diff: result.GetDiff(), Summary: result.GetSummary(),
		TaskId: result.GetTaskId(), DeleteTaskId: result.GetDeleteTaskId(), DeployError: origin.deployError,
	}
	if origin.environment != nil {
		out.Environment = EnvironmentToProto(origin.environment)
		out.Environment.Numbering = buildEnvironmentNumberingProto(origin.environment, nil)
	}
	return out, nil
}

func renderTemplatePreview(origin *templateApply, templates map[string]*model.ComponentTemplate) (string, error) {
	for i := range origin.preview.Components {
		component := &origin.preview.Components[i]
		tmpl := templates[component.Name]
		if err := maskManifestSecrets(component, component.InputConfig, tmpl, component.InstanceType); err != nil {
			return "", err
		}
	}
	content, err := MarshalApplyManifest(origin.preview)
	if err != nil {
		return "", err
	}
	root, err := templateYAML(content)
	if err != nil {
		return "", err
	}
	safe, err := redactTemplateYAML(root)
	if err != nil {
		return "", err
	}
	output, err := yaml.Marshal(safe)
	return string(output), err
}

func (s *Service) persistTemplateApply(
	ctx context.Context, origin *templateApply, req *pb.CreateEnvironmentRequest, plan *ApplyPlan,
) (*model.Environment, error) {
	var environment *model.Environment
	err := s.withTemplateWrite(ctx, req.GetSpaceId(), func(tx *Service) error {
		current, err := tx.scopedTemplate(ctx, req.GetSpaceId(), origin.template.TemplateID)
		if err != nil {
			return err
		}
		if err := checkUsableTemplate(current, origin.template.Version); err != nil {
			return err
		}
		if current.ManifestYAML != origin.template.ManifestYAML ||
			!bytes.Equal(current.Variables, origin.template.Variables) {
			return status.Error(codes.FailedPrecondition, "环境模板已更新，请重新预检")
		}
		spaceModel, err := tx.spaceStore.GetBySpaceID(ctx, req.GetSpaceId())
		if err != nil {
			return err
		}
		if err := validateApplyQuota(spaceModel, nil, plan); err != nil {
			return status.Errorf(codes.ResourceExhausted, "apply quota: %s", redact.SafeErrorMessage(err))
		}
		// Apply 外层在事务提交后记录整体结果。
		tx.auditHelper = nil
		result, err := tx.createEnvironment(ctx, req, origin)
		if err != nil {
			return err
		}
		environment, err = tx.envStore.GetByEnvironmentID(ctx, result.GetEnvironment().GetEnvironmentId())
		if err != nil {
			return err
		}
		if err := tx.executeApplyPlan(ctx, plan, environment); err != nil {
			return err
		}
		if err := tx.envStore.UpdateComponentCount(ctx, environment.ID, len(plan.Creates)); err != nil {
			return err
		}
		environment.ComponentCount = len(plan.Creates)
		return tx.templateStore.IncrementUsageCount(ctx, current.ID)
	})
	return environment, err
}

func (s *Service) deployTemplateApply(
	ctx context.Context, req *pb.ApplyEnvironmentRequest, origin *templateApply, env *model.Environment, plan *ApplyPlan,
) (*pb.ApplyEnvironmentResponse, error) {
	response := applyPlanResponse(plan, env, false, "", "")
	if !req.GetDeploy() || len(plan.Creates) == 0 {
		return response, nil
	}
	if s.taskClient == nil {
		origin.deployError = "发布任务服务不可用"
		return response, nil
	}
	deployed, err := s.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId: req.GetSpaceId(), EnvironmentId: env.EnvironmentID,
	})
	if err != nil {
		origin.deployError = strings.TrimSpace(redact.SafeErrorMessage(err))
		return response, nil
	}
	response.TaskId, response.DeleteTaskId = deployed.GetTaskId(), deployed.GetDeleteTaskId()
	if latest, err := s.envStore.GetByEnvironmentID(ctx, env.EnvironmentID); err == nil && latest != nil {
		origin.environment = latest
	}
	return response, nil
}
