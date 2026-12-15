package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
)

func (s *Service) templateSpace(ctx context.Context, spaceID string) (string, error) {
	if strings.TrimSpace(spaceID) == "" {
		return "", toGRPCError(ErrSpaceRequired)
	}
	if s.templateStore == nil || s.spaceStore == nil {
		return "", status.Error(codes.Internal, "environment template store is not configured")
	}
	return s.resolveSpaceBusinessID(ctx, spaceID)
}

func (s *Service) scopedTemplate(ctx context.Context, spaceID, templateID string) (*model.EnvironmentTemplate, error) {
	if strings.TrimSpace(templateID) == "" {
		return nil, toGRPCError(ErrInvalidID)
	}
	template, err := s.templateStore.GetByTemplateID(ctx, templateID)
	if err != nil {
		return nil, templateStorageError(err)
	}
	if template == nil || template.SpaceID != spaceID || template.ManifestYAML == "" {
		return nil, toGRPCError(ErrTemplateNotFound)
	}
	return template, nil
}

func templateStorageError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	return status.Errorf(codes.Internal, "environment template storage: %s", redact.SafeErrorMessage(err))
}

// withTemplateWrite 在同一个空间锁下串行化模板写入和环境实例化。
// 参与实例化写入的环境、组件、空间统计和模板用量都使用同一个数据库事务。
func (s *Service) withTemplateWrite(ctx context.Context, spaceID string, run func(*Service) error) error {
	if s.db == nil {
		return status.Error(codes.Internal, "environment template transaction is not configured")
	}
	return templateStorageError(s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := envStore.LockSpaceForEnvironmentWrite(ctx, tx, spaceID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return toGRPCError(ErrSpaceNotFound)
			}
			return err
		}
		scoped := *s
		scoped.envStore = envStore.NewMySQLEnvironmentStore(tx)
		scoped.templateStore = envStore.NewMySQLEnvironmentTemplateStore(tx)
		scoped.spaceStore = space.NewMySQLStore(tx)
		scoped.componentInstanceStore = componentStore.NewMySQLComponentInstanceStore(tx)
		return run(&scoped)
	}))
}

func templateVariables(template *model.EnvironmentTemplate) ([]*pb.TemplateVariable, error) {
	var variables []*pb.TemplateVariable
	if len(template.Variables) != 0 {
		if err := json.Unmarshal(template.Variables, &variables); err != nil {
			return nil, templateStorageError(err)
		}
	}
	return variables, nil
}

func templateToProto(template *model.EnvironmentTemplate, detail bool) (*pb.EnvironmentTemplate, error) {
	out := &pb.EnvironmentTemplate{
		Id: template.TemplateID, TemplateId: template.TemplateID, SpaceId: template.SpaceID,
		Name: template.Name, DisplayName: template.DisplayName, Description: template.Description,
		Version: template.Version, Status: template.Status, Enabled: template.Enabled,
		ComponentCount: int32(template.ComponentCount), UsageCount: int32(template.UsageCount),
		CreatedBy: template.CreatedBy, UpdatedBy: template.UpdatedBy,
		CreatedAt: timestamppb.New(template.CreatedAt), UpdatedAt: timestamppb.New(template.UpdatedAt),
	}
	if detail {
		out.ManifestYaml = template.ManifestYAML
		var err error
		out.Variables, err = templateVariables(template)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func bindTemplateManifest(template *model.EnvironmentTemplate, variables []*pb.TemplateVariable) error {
	if !namePattern.MatchString(template.Name) {
		return toGRPCError(ErrInvalidName)
	}
	if strings.TrimSpace(template.DisplayName) == "" || utf8.RuneCountInString(template.DisplayName) > 256 {
		return status.Error(codes.InvalidArgument, "显示名称不能为空且最多 256 个字符")
	}
	if strings.TrimSpace(template.Version) == "" || utf8.RuneCountInString(template.Version) > 32 {
		return status.Error(codes.InvalidArgument, "版本不能为空且最多 32 个字符")
	}
	manifest, err := parseTemplateManifest(template.ManifestYAML, variables)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "manifest: %s", redact.SafeErrorMessage(err))
	}
	for _, component := range manifest.Components {
		if template.SpaceID == "" && configsetref.Contains(component.InputConfig) {
			return status.Error(codes.InvalidArgument, "全局环境模板不能包含空间配置集引用")
		}
		if err := configsetref.Validate(component.InputConfig); err != nil {
			return status.Errorf(codes.InvalidArgument, "配置集引用: %s", redact.SafeErrorMessage(err))
		}
	}
	encoded, err := json.Marshal(variables)
	if err != nil {
		return templateStorageError(err)
	}
	template.Variables = encoded
	template.ComponentCount = len(manifest.Components)
	return nil
}

func (s *Service) checkTemplateName(ctx context.Context, template *model.EnvironmentTemplate) error {
	matches, _, err := s.templateStore.ListBySpace(ctx, template.SpaceID, &envStore.ListOptions{
		Page: 1, PageSize: 2, Filters: map[string]any{"name": template.Name}, ManifestOnly: true,
	})
	if err != nil {
		return templateStorageError(err)
	}
	for _, match := range matches {
		if match.ID != template.ID {
			return status.Error(codes.AlreadyExists, "空间内已存在同名模板")
		}
	}
	return nil
}

// RegisterTemplate 在空间内注册基于 Manifest 的环境模板。
func (s *Service) RegisterTemplate(
	ctx context.Context, req *pb.RegisterTemplateRequest,
) (*pb.RegisterTemplateResponse, error) {
	if err := rejectGlobalTemplateConfigSetRefs(req.GetSpaceId(), req.GetComponents()); err != nil {
		return nil, err
	}
	spaceID, err := s.templateSpace(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}
	tmpl := &model.EnvironmentTemplate{
		TemplateID: idgen.TemplateID(), SpaceID: spaceID, Name: req.GetName(),
		DisplayName: req.GetDisplayName(), Description: req.GetDescription(), Version: req.GetVersion(),
		Status: model.StatusPublished, Enabled: true, ManifestYAML: req.GetManifestYaml(),
		AuditFields: model.AuditFields{CreatedBy: auth.GetOperator(ctx), UpdatedBy: auth.GetOperator(ctx)},
	}
	if err := bindTemplateManifest(tmpl, req.GetVariables()); err != nil {
		return nil, err
	}
	err = s.withTemplateWrite(ctx, spaceID, func(tx *Service) error {
		if err := tx.checkTemplateName(ctx, tmpl); err != nil {
			return err
		}
		if err := tx.templateStore.Create(ctx, tmpl); err != nil {
			return err
		}
		if req.Enabled != nil && !req.GetEnabled() {
			tmpl.Enabled = false
			return tx.templateStore.Update(ctx, tmpl)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out, err := templateToProto(tmpl, true)
	return &pb.RegisterTemplateResponse{Template: out}, err
}

// UpdateTemplate 更新空间内模板的定义，不修改已创建的环境。
func (s *Service) UpdateTemplate(
	ctx context.Context, req *pb.UpdateTemplateRequest,
) (*pb.UpdateTemplateResponse, error) {
	if err := rejectGlobalTemplateConfigSetRefs(req.GetSpaceId(), req.GetComponents()); err != nil {
		return nil, err
	}
	var out *pb.EnvironmentTemplate
	update := func(tx *Service, tmpl *model.EnvironmentTemplate) error {
		variables, err := templateVariables(tmpl)
		if err != nil {
			return err
		}
		if len(req.GetVariables()) > 0 || req.GetReplaceVariables() {
			variables = req.GetVariables()
		}
		if req.Name != nil {
			tmpl.Name = req.GetName()
		}
		if req.Version != nil {
			tmpl.Version = req.GetVersion()
		}
		if req.DisplayName != nil {
			tmpl.DisplayName = req.GetDisplayName()
		}
		if req.Description != nil {
			tmpl.Description = req.GetDescription()
		}
		if req.ManifestYaml != nil {
			tmpl.ManifestYAML = req.GetManifestYaml()
		}
		if req.Enabled != nil {
			tmpl.Enabled = req.GetEnabled()
		}
		if err := bindTemplateManifest(tmpl, variables); err != nil {
			return err
		}
		if err := tx.checkTemplateName(ctx, tmpl); err != nil {
			return err
		}
		tmpl.UpdatedBy = auth.GetOperator(ctx)
		if err := tx.templateStore.Update(ctx, tmpl); err != nil {
			return err
		}
		out, err = templateToProto(tmpl, true)
		return err
	}
	err := s.modifyTemplate(ctx, req.GetSpaceId(), req.GetTemplateId(), update)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateTemplateResponse{Template: out}, nil
}

// GetTemplate 返回空间内的模板详情及 Manifest。
func (s *Service) GetTemplate(ctx context.Context, req *pb.GetTemplateRequest) (*pb.GetTemplateResponse, error) {
	spaceID, err := s.templateSpace(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}
	tmpl, err := s.scopedTemplate(ctx, spaceID, req.GetTemplateId())
	if err != nil {
		return nil, err
	}
	out, err := templateToProto(tmpl, true)
	return &pb.GetTemplateResponse{Template: out}, err
}

// ListTemplates 分页返回空间内的模板摘要。
func (s *Service) ListTemplates(ctx context.Context, req *pb.ListTemplatesRequest) (*pb.ListTemplatesResponse, error) {
	spaceID, err := s.templateSpace(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}
	page, pageSize := max(1, req.GetPage()), req.GetPageSize()
	if pageSize <= 0 {
		pageSize = 20
	}
	pageSize = min(pageSize, 100)
	opts := &envStore.ListOptions{
		Page: int(page), PageSize: int(pageSize), Keyword: strings.TrimSpace(req.GetKeyword()), ManifestOnly: true,
		Filters: make(map[string]any), OrderBy: "updated_at DESC, id DESC",
	}
	if req.Enabled != nil {
		opts.Filters["enabled"] = req.GetEnabled()
	}
	if req.GetStatus() != "" {
		opts.Filters["status"] = req.GetStatus()
	}
	templates, total, err := s.templateStore.ListBySpace(ctx, spaceID, opts)
	if err != nil {
		return nil, templateStorageError(err)
	}
	out := &pb.ListTemplatesResponse{Page: page, PageSize: pageSize, Total: int32(total)}
	for _, tmpl := range templates {
		summary, err := templateToProto(tmpl, false)
		if err != nil {
			return nil, err
		}
		out.Templates = append(out.Templates, summary)
	}
	return out, nil
}

func (s *Service) modifyTemplate(
	ctx context.Context, requestedSpace, templateID string, modify func(*Service, *model.EnvironmentTemplate) error,
) error {
	spaceID, err := s.templateSpace(ctx, requestedSpace)
	if err != nil {
		return err
	}
	return s.withTemplateWrite(ctx, spaceID, func(tx *Service) error {
		tmpl, err := tx.scopedTemplate(ctx, spaceID, templateID)
		if err != nil {
			return err
		}
		return modify(tx, tmpl)
	})
}

// DeleteTemplate 仅删除未被使用的空间模板。
func (s *Service) DeleteTemplate(ctx context.Context, req *pb.DeleteTemplateRequest) error {
	remove := func(tx *Service, tmpl *model.EnvironmentTemplate) error {
		count, err := tx.envStore.CountByTemplate(ctx, tmpl.TemplateID)
		if err != nil {
			return err
		}
		if count > 0 || tmpl.UsageCount > 0 {
			return status.Error(codes.FailedPrecondition, "已使用的模板不能删除")
		}
		return tx.templateStore.Delete(ctx, tmpl.ID)
	}
	return s.modifyTemplate(ctx, req.GetSpaceId(), req.GetTemplateId(), remove)
}

// SetTemplateEnabled 控制模板能否用于创建新环境。
func (s *Service) SetTemplateEnabled(ctx context.Context, req *pb.SetTemplateEnabledRequest) error {
	setEnabled := func(tx *Service, tmpl *model.EnvironmentTemplate) error {
		tmpl.Enabled = req.GetEnabled()
		tmpl.UpdatedBy = auth.GetOperator(ctx)
		return tx.templateStore.Update(ctx, tmpl)
	}
	return s.modifyTemplate(ctx, req.GetSpaceId(), req.GetTemplateId(), setEnabled)
}

// SaveEnvironmentAsTemplate 将环境声明导出为空间模板。
func (s *Service) SaveEnvironmentAsTemplate(
	ctx context.Context, req *pb.SaveEnvironmentAsTemplateRequest,
) (*pb.SaveEnvironmentAsTemplateResponse, error) {
	if err := auth.Authorize(ctx, s.authorizer, req.GetSpaceId(), auth.PermEnvRead, "space", ""); err != nil {
		return nil, err
	}
	exported, err := s.ExportEnvironment(ctx, &pb.ExportEnvironmentRequest{
		SpaceId: req.GetSpaceId(), EnvironmentId: req.GetEnvironmentId(), ManifestVersion: manifestVersion2,
	})
	if err != nil {
		return nil, err
	}
	root, err := templateYAML(exported.GetYamlContent())
	if err != nil {
		return nil, templateStorageError(err)
	}
	*yamlMappingKeys(root)["metadata"] = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	root, err = redactTemplateYAML(root)
	if err != nil {
		return nil, templateStorageError(err)
	}
	var variables []*pb.TemplateVariable
	if req.GetExtractVariables() {
		variables, err = extractTemplateVariables(root)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "提取模板参数: %s", redact.SafeErrorMessage(err))
		}
	}
	content, err := yaml.Marshal(root)
	if err != nil {
		return nil, templateStorageError(err)
	}
	if req.GetDryRun() {
		return &pb.SaveEnvironmentAsTemplateResponse{Template: &pb.EnvironmentTemplate{
			Name: req.GetName(), DisplayName: req.GetDisplayName(), Description: req.GetDescription(),
			Version: req.GetVersion(), ManifestYaml: string(content), Variables: variables,
		}}, nil
	}
	registered, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: req.GetSpaceId(), Name: req.GetName(), DisplayName: req.GetDisplayName(),
		Description: req.GetDescription(), Version: req.GetVersion(), ManifestYaml: string(content), Variables: variables,
	})
	if err != nil {
		return nil, err
	}
	return &pb.SaveEnvironmentAsTemplateResponse{Template: registered.GetTemplate()}, nil
}

func extractTemplateVariables(root *yaml.Node) ([]*pb.TemplateVariable, error) {
	var variables []*pb.TemplateVariable
	seen := make(map[string]bool)
	err := walkTemplateVariableRefs(root, func(_ *yaml.Node, name string) error {
		if !seen[name] {
			variables = append(variables, &pb.TemplateVariable{Name: name, Type: "string", Required: true})
			seen[name] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return variables, nil
}

func checkUsableTemplate(tmpl *model.EnvironmentTemplate, version string) error {
	if !tmpl.IsPublished() {
		return status.Error(codes.FailedPrecondition, "环境模板未启用")
	}
	if version != "" && tmpl.Version != version {
		return status.Error(codes.FailedPrecondition, fmt.Sprintf("环境模板当前版本为 %s", tmpl.Version))
	}
	return nil
}
