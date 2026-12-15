// Package environment provides environment management service.
package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ApplyEnvironment applies a declarative environment manifest.
func (s *Service) ApplyEnvironment(
	ctx context.Context,
	req *pb.ApplyEnvironmentRequest,
) (*pb.ApplyEnvironmentResponse, error) {
	return s.applyEnvironment(ctx, req, nil)
}

func (s *Service) applyEnvironment(
	ctx context.Context, req *pb.ApplyEnvironmentRequest, origin *templateApply,
) (response *pb.ApplyEnvironmentResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var auditBefore any
	defer func() {
		if auditOpts == nil {
			return
		}
		if response != nil {
			auditOpts.ResourceID = response.EnvironmentId
			auditOpts.ResourceName = response.EnvironmentName
			auditOpts.Labels = environmentAuditLabels(
				response.EnvironmentId,
				response.TaskId,
				response.DeleteTaskId,
			)
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(
				ctx,
				*auditOpts,
				fmt.Errorf("%s", redact.SafeErrorMessage(retErr)),
				auditBefore,
				nil,
			)
			return
		}
		s.auditHelper.RecordSuccess(ctx, *auditOpts, auditBefore, applyAuditSnapshot(response))
	}()

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is nil")
	}
	if strings.TrimSpace(req.SpaceId) == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	opts := makeEnvironmentAuditOptions(req.SpaceId, audithelper.ActionApply, nil)
	opts.ResourceID = req.SpaceId
	opts.ResourceName = "未解析环境声明"
	opts.Metadata = map[string]any{
		"dry_run": req.DryRun,
		"deploy":  req.Deploy && !req.DryRun,
	}
	auditOpts = &opts
	manifest, err := ParseApplyManifest(req.YamlContent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "manifest: %s", redact.SafeErrorMessage(err))
	}
	auditOpts.ResourceName = manifest.Metadata.Name
	auditOpts.ResourceID = req.SpaceId + "/" + manifest.Metadata.Name
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %s", redact.SafeErrorMessage(err))
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}
	spaceID := spaceModel.SpaceID
	environment, err := s.envStore.GetBySpaceAndName(ctx, spaceID, manifest.Metadata.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to locate environment: %s", redact.SafeErrorMessage(err))
	}
	if origin != nil && environment != nil {
		return nil, toGRPCError(ErrEnvironmentExists)
	}
	updatedAuditOpts := makeEnvironmentAuditOptions(spaceID, audithelper.ActionApply, environment)
	updatedAuditOpts.Metadata = auditOpts.Metadata
	if environment == nil {
		updatedAuditOpts.ResourceName = manifest.Metadata.Name
		updatedAuditOpts.ResourceID = spaceID + "/" + manifest.Metadata.Name
	}
	auditOpts = &updatedAuditOpts
	auditBefore = environmentAuditMetadataSnapshot(environment)
	if !req.DryRun && environment != nil {
		if len(environment.ActiveTasks) > 0 {
			active := environment.ActiveTasks[0]
			taskStatus := "unavailable"
			if s.taskClient != nil {
				taskResponse, taskErr := s.taskClient.GetTask(ctx, &taskpb.GetTaskRequest{TaskId: active.TaskID})
				if taskErr == nil && taskResponse.GetTask() != nil &&
					strings.TrimSpace(taskResponse.GetTask().GetStatus()) != "" {
					taskStatus = taskResponse.GetTask().GetStatus()
				}
			}
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"environment has active task %s (%s); query the task before retrying",
				active.TaskID,
				redact.RedactText(taskStatus),
			)
		}
		if !environment.CanSaveCanvas() {
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"environment %s cannot be applied in status %s",
				environment.EnvironmentID,
				environment.Status,
			)
		}
	}

	existing, err := s.listApplyEnvironmentInstances(ctx, environment)
	if err != nil {
		return nil, err
	}
	templates, err := s.resolveApplyTemplates(ctx, spaceID, manifest, existing)
	if err != nil {
		return nil, applyPreflightGRPCError("template resolution", err)
	}
	dependencies, err := s.resolveApplyDependencies(ctx, spaceID, manifest, existing)
	if err != nil {
		return nil, applyPreflightGRPCError("dependencies", err)
	}
	sharedTargets, err := s.listApplySharedTargets(ctx, spaceID)
	if err != nil {
		return nil, applyPreflightGRPCError("shared dependencies", err)
	}
	// 校验 metadata.numbering 与已有环境声明的一致性（创建后只读，省略时自动沿用原值）
	var effectiveNumberCount int
	var numberingSpec *pb.EnvironmentNumberingSpec
	if environment != nil {
		existingCount := 0
		if environment.RequestedNumberCount != nil {
			existingCount = *environment.RequestedNumberCount
		}
		if manifest.Metadata.Numbering != nil {
			if manifest.Metadata.Numbering.Count != existingCount {
				return nil, status.Errorf(
					codes.FailedPrecondition,
					"环境 %s 创建后不允许修改 metadata.numbering.count（已保存：%d，本次声明：%d）",
					environment.EnvironmentID,
					existingCount,
					manifest.Metadata.Numbering.Count,
				)
			}
		}
		effectiveNumberCount = existingCount
	} else if manifest.Metadata.Numbering != nil {
		effectiveNumberCount = manifest.Metadata.Numbering.Count
		numberingSpec = &pb.EnvironmentNumberingSpec{Count: int32(manifest.Metadata.Numbering.Count)}
	}
	envHasNumbering := effectiveNumberCount > 0

	if err := s.validateApplyManifestComponentsWithNumbering(
		ctx, spaceID, manifest, existing, templates, envHasNumbering,
	); err != nil {
		if status.Code(err) == codes.Internal {
			return nil, err
		}
		return nil, status.Errorf(codes.InvalidArgument, "apply validation: %s", redact.SafeErrorMessage(err))
	}
	if err := s.validateApplyReferenceSources(ctx, spaceID, manifest, templates); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "apply validation: %s", redact.SafeErrorMessage(err))
	}
	plan, err := buildApplyPlan(spaceID, manifest, environment, existing, templates, dependencies, sharedTargets)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "apply plan: %s", redact.SafeErrorMessage(err))
	}
	if err := validateApplyQuota(spaceModel, environment, plan); err != nil {
		return nil, status.Errorf(codes.ResourceExhausted, "apply quota: %s", redact.SafeErrorMessage(err))
	}

	manifestProjectCode := manifest.Metadata.BcsProject
	var bcsProjectRef *pb.BcsProjectRef
	if manifestProjectCode != "" {
		bcsProjectRef = &pb.BcsProjectRef{ProjectCode: manifestProjectCode}
	}
	if environment != nil {
		if manifestProjectCode != environment.BcsProjectCode {
			return nil, bcsProjectMismatchError(manifestProjectCode, environment.BcsProjectCode)
		}
	} else if req.DryRun {
		// dry-run 不落库，走不到 CreateEnvironment 里的引用校验，在此提前校验
		if _, resolveErr := s.resolveBcsProjectCode(ctx, spaceID, bcsProjectRef); resolveErr != nil {
			return nil, resolveErr
		}
		if _, numErr := s.resolveRequestedNumberCount(ctx, spaceID, numberingSpec); numErr != nil {
			return nil, numErr
		}
	}

	if req.DryRun && envHasNumbering && s.numberingStore != nil {
		hasEffectiveChanges := len(plan.Creates) > 0 || len(plan.Updates) > 0
		var alreadyBound bool
		if environment != nil {
			binding, bindErr := s.numberingStore.GetBindingByEnvironmentID(ctx, environment.EnvironmentID)
			if bindErr != nil {
				return nil, mapEnvNumberingStoreError(bindErr)
			}
			alreadyBound = binding != nil
		}
		if !alreadyBound && hasEffectiveChanges {
			if _, capErr := s.numberingStore.CheckCapacity(ctx, spaceID, effectiveNumberCount); capErr != nil {
				return nil, mapEnvNumberingStoreError(capErr)
			}
		}
	}

	deploy := req.Deploy && !req.DryRun
	if origin != nil {
		if req.DryRun {
			origin.renderedYAML, err = renderTemplatePreview(origin, templates)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "template preview: %s", redact.SafeErrorMessage(err))
			}
			return applyPlanResponse(plan, nil, true, "", ""), nil
		}
		createReq := &pb.CreateEnvironmentRequest{
			SpaceId: spaceID, Name: manifest.Metadata.Name, DisplayName: manifest.Metadata.DisplayName,
			Description: manifest.Metadata.Description, Labels: manifest.Metadata.Labels,
			BcsProject: bcsProjectRef, Numbering: numberingSpec, Config: origin.config,
		}
		origin.annotations = model.StringMap(manifest.Metadata.Annotations)
		environment, err = s.persistTemplateApply(ctx, origin, createReq, plan)
		if err != nil {
			return nil, err
		}
		origin.environment = environment
		auditOpts.ResourceID = environment.EnvironmentID
		return s.deployTemplateApply(ctx, req, origin, environment, plan)
	}
	if req.DryRun {
		return applyPlanResponse(plan, environment, true, "", ""), nil
	}

	if environment == nil {
		createResp, createErr := s.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
			SpaceId:     req.SpaceId,
			Name:        manifest.Metadata.Name,
			DisplayName: manifest.Metadata.DisplayName,
			Description: manifest.Metadata.Description,
			Labels:      copyStringMapFromGeneric(manifest.Metadata.Labels),
			BcsProject:  bcsProjectRef,
			Numbering:   numberingSpec,
		})
		if createErr != nil {
			return nil, createErr
		}
		environment, err = s.envStore.GetByEnvironmentID(ctx, createResp.Environment.EnvironmentId)
		if err != nil || environment == nil {
			return nil, status.Errorf(codes.Internal, "created environment could not be reloaded")
		}
		environment.Annotations = model.StringMap(copyStringMapFromGeneric(manifest.Metadata.Annotations))
		if err := s.envStore.Update(ctx, environment); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to persist environment metadata: %s", redact.SafeErrorMessage(err))
		}
		auditOpts.ResourceID = environment.EnvironmentID
	} else if plan.EnvironmentMetadataWillUpdate {
		environment.DisplayName = manifest.Metadata.DisplayName
		environment.Description = manifest.Metadata.Description
		environment.Labels = model.StringMap(copyStringMapFromGeneric(manifest.Metadata.Labels))
		environment.Annotations = model.StringMap(copyStringMapFromGeneric(manifest.Metadata.Annotations))
		environment.UpdatedBy = auth.GetOperator(ctx)
		if err := s.envStore.Update(ctx, environment); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to persist environment metadata: %s", redact.SafeErrorMessage(err))
		}
	}

	if err := s.executeApplyPlan(ctx, plan, environment); err != nil {
		return nil, err
	}
	var deleteTaskID, taskID string
	if deploy {
		pendingCount, countErr := s.componentInstanceStore.CountPendingChangesByEnvironment(ctx, environment.ID)
		if countErr != nil {
			return nil, status.Errorf(codes.Internal, "failed to count pending changes: %s", redact.SafeErrorMessage(countErr))
		}
		if pendingCount > 0 {
			deployResp, deployErr := s.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
				SpaceId:       req.SpaceId,
				EnvironmentId: environment.EnvironmentID,
			})
			if deployErr != nil {
				return nil, deployErr
			}
			deleteTaskID = deployResp.DeleteTaskId
			taskID = deployResp.TaskId
		}
	}
	return applyPlanResponse(plan, environment, false, deleteTaskID, taskID), nil
}

func applyPreflightGRPCError(stage string, err error) error {
	code := codes.InvalidArgument
	var infrastructureErr *applyInfrastructureError
	if errors.As(err, &infrastructureErr) {
		code = codes.Internal
	}
	return status.Errorf(code, "%s: %s", stage, redact.SafeErrorMessage(err))
}

func validateApplyQuota(space *model.Space, environment *model.Environment, plan *ApplyPlan) error {
	if space == nil || plan == nil {
		return nil
	}
	if environment == nil &&
		space.Quota.MaxEnvironments > 0 &&
		space.Statistics.EnvironmentCount >= space.Quota.MaxEnvironments {
		return fmt.Errorf(
			"environment quota exceeded: %d/%d",
			space.Statistics.EnvironmentCount,
			space.Quota.MaxEnvironments,
		)
	}
	newRows := 0
	deletedDrafts := 0
	for _, item := range plan.Creates {
		if item.Existing == nil {
			newRows++
		}
	}
	for _, item := range plan.Deletes {
		if item.PendingTransition == pendingTransitionDeleteDraft {
			deletedDrafts++
		}
	}
	projected := space.Statistics.ComponentCount + newRows - deletedDrafts
	if space.Quota.MaxComponents > 0 && projected > space.Quota.MaxComponents {
		return fmt.Errorf(
			"component quota exceeded: projected %d, limit %d",
			projected,
			space.Quota.MaxComponents,
		)
	}
	return nil
}

func applyAuditSnapshot(response *pb.ApplyEnvironmentResponse) map[string]any {
	if response == nil {
		return nil
	}
	snapshot := map[string]any{
		"environment_id":                   response.EnvironmentId,
		"environment_name":                 response.EnvironmentName,
		"dry_run":                          response.DryRun,
		"environment_metadata_will_update": response.EnvironmentMetadataWillUpdate,
		"delete_task_id":                   response.DeleteTaskId,
		"task_id":                          response.TaskId,
	}
	if response.Summary != nil {
		snapshot["summary"] = map[string]any{
			"create":    response.Summary.Create,
			"update":    response.Summary.Update,
			"delete":    response.Summary.Delete,
			"unchanged": response.Summary.Unchanged,
		}
	}
	return snapshot
}

func (s *Service) listApplyEnvironmentInstances(
	ctx context.Context,
	environment *model.Environment,
) ([]*model.ComponentInstance, error) {
	if environment == nil {
		return nil, nil
	}
	instances, _, err := s.componentInstanceStore.ListByEnvironment(
		ctx,
		environment.ID,
		&componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list environment components: %v", err)
	}
	return instances, nil
}

func (s *Service) resolveApplyTemplates(
	ctx context.Context,
	spaceID string,
	manifest *ApplyManifest,
	existing []*model.ComponentInstance,
) (map[string]*model.ComponentTemplate, error) {
	// 已有实例名集合：deprecated 模板只允许这些存量实例继续出现。
	existingNames := make(map[string]bool, len(existing))
	for _, instance := range existing {
		if instance != nil {
			existingNames[instance.Name] = true
		}
	}
	resolved := make(map[string]*model.ComponentTemplate, len(manifest.Components))
	for _, component := range manifest.Components {
		template, err := resolveApplyTemplate(
			ctx,
			s.componentTemplateStore,
			spaceID,
			component.Provider,
			component.ComponentRef,
		)
		if err != nil {
			return nil, fmt.Errorf("component %q: %w", component.Name, err)
		}
		// 与 SaveCanvas 共用同一新建校验规则：deprecated 模板禁止新建实例。
		if !template.AllowsNewInstance() && !existingNames[component.Name] {
			return nil, fmt.Errorf(
				"component %q: template %s 已停止新建，请改用推荐替代方案: %s",
				component.Name, template.TemplateID, template.Description,
			)
		}
		resolved[component.Name] = template
	}
	for _, instance := range existing {
		if instance == nil {
			continue
		}
		template, err := s.componentTemplateStore.GetByTemplateID(ctx, instance.TemplateID)
		if err != nil {
			return nil, newApplyInfrastructureError("component %q bound template: %w", instance.Name, err)
		}
		if template == nil || !template.SupportsExistingInstance() {
			return nil, fmt.Errorf("component %q bound template %q is unavailable", instance.Name, instance.TemplateID)
		}
		layerSpaceID := ""
		if template.SpaceID != "" {
			layerSpaceID = spaceID
		}
		candidates, candidateErr := s.componentTemplateStore.ListTemplateCandidates(
			ctx,
			layerSpaceID,
			template.Provider,
			template.Name,
		)
		if candidateErr != nil {
			return nil, newApplyInfrastructureError(
				"component %q bound template candidates: %w",
				instance.Name,
				candidateErr,
			)
		}
		if len(candidates) != 1 {
			return nil, fmt.Errorf(
				"component %q bound template %s/%s is ambiguous (%d candidates)",
				instance.Name,
				template.Provider,
				template.Name,
				len(candidates),
			)
		}
		if candidates[0].TemplateID != instance.TemplateID {
			return nil, fmt.Errorf(
				"component %q bound template identity changed: current=%s candidate=%s",
				instance.Name,
				instance.TemplateID,
				candidates[0].TemplateID,
			)
		}
	}
	return resolved, nil
}

func (s *Service) resolveApplyDependencies(
	ctx context.Context,
	spaceID string,
	manifest *ApplyManifest,
	existing []*model.ComponentInstance,
) (map[string]model.JSON, error) {
	internalNames := make(map[string]string, len(manifest.Components))
	existingIDs := make(map[string]string, len(existing))
	for _, component := range manifest.Components {
		internalNames[strings.ToLower(component.Name)] = component.Name
	}
	for _, instance := range existing {
		if instance != nil {
			existingIDs[strings.ToLower(instance.Name)] = instance.ComponentID
		}
	}
	spaceScoped, _, err := s.componentInstanceStore.ListSpaceScoped(
		ctx,
		spaceID,
		&componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return nil, newApplyInfrastructureError("list space-scoped components: %w", err)
	}
	spaceScopedByName := make(map[string]*model.ComponentInstance, len(spaceScoped))
	for _, instance := range spaceScoped {
		if instance != nil {
			spaceScopedByName[strings.ToLower(instance.Name)] = instance
		}
	}

	result := make(map[string]model.JSON, len(manifest.Components))
	for _, component := range manifest.Components {
		seen := make(map[string]struct{}, len(component.Dependencies))
		deps := make([]model.ComponentDependency, 0, len(component.Dependencies))
		for _, dependency := range component.Dependencies {
			targetKey := strings.ToLower(strings.TrimSpace(dependency.ComponentRef))
			if targetKey == "" {
				return nil, fmt.Errorf("component %q has dependency without componentRef", component.Name)
			}
			if _, duplicate := seen[targetKey]; duplicate {
				return nil, fmt.Errorf("component %q has duplicate dependency %q", component.Name, dependency.ComponentRef)
			}
			seen[targetKey] = struct{}{}
			if targetName, ok := internalNames[targetKey]; ok {
				deps = append(deps, model.ComponentDependency{
					ComponentID:  existingIDs[targetKey],
					ComponentRef: targetName,
					IsRequired:   dependency.IsRequired,
				})
				continue
			}
			target := spaceScopedByName[targetKey]
			if target == nil {
				return nil, fmt.Errorf("component %q dependency %q was not found", component.Name, dependency.ComponentRef)
			}
			deps = append(deps, model.ComponentDependency{
				ComponentID:  target.ComponentID,
				ComponentRef: target.Name,
				IsRequired:   dependency.IsRequired,
			})
		}
		sort.SliceStable(deps, func(i, j int) bool {
			return strings.ToLower(deps[i].ComponentRef) < strings.ToLower(deps[j].ComponentRef)
		})
		encoded, marshalErr := json.Marshal(deps)
		if marshalErr != nil {
			return nil, marshalErr
		}
		result[component.Name] = model.JSON(encoded)
	}
	return result, nil
}

func (s *Service) listApplySharedTargets(ctx context.Context, spaceID string) (map[string]uint64, error) {
	instances, _, err := s.componentInstanceStore.ListSpaceScoped(
		ctx,
		spaceID,
		&componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return nil, newApplyInfrastructureError("list space-scoped components: %w", err)
	}
	result := make(map[string]uint64, len(instances))
	for _, instance := range instances {
		if instance != nil {
			result[instance.ComponentID] = instance.ID
		}
	}
	return result, nil
}

func (s *Service) validateApplyManifestComponents(
	ctx context.Context,
	spaceID string,
	manifest *ApplyManifest,
	existing []*model.ComponentInstance,
	templates map[string]*model.ComponentTemplate,
) error {
	envHasNumbering := manifest != nil && manifest.Metadata.Numbering != nil && manifest.Metadata.Numbering.Count > 0
	return s.validateApplyManifestComponentsWithNumbering(ctx, spaceID, manifest, existing, templates, envHasNumbering)
}

func (s *Service) validateApplyManifestComponentsWithNumbering(
	ctx context.Context,
	spaceID string,
	manifest *ApplyManifest,
	existing []*model.ComponentInstance,
	templates map[string]*model.ComponentTemplate,
	envHasNumbering bool,
) error {
	existingByName := make(map[string]*model.ComponentInstance, len(existing))
	existingByID := make(map[string]*model.ComponentInstance, len(existing))
	for _, instance := range existing {
		if instance != nil {
			existingByName[strings.ToLower(instance.Name)] = instance
			existingByID[instance.ComponentID] = instance
		}
	}
	specs := make([]*pb.CanvasComponentSpec, 0, len(manifest.Components))
	policiesByName := make(map[string]map[string]any, len(manifest.Components))
	templateCache := make(map[string]*model.ComponentTemplate, len(templates))
	templateTypes := make(map[string]string, len(templates))
	for index := range manifest.Components {
		component := &manifest.Components[index]
		template := templates[component.Name]
		templateCache[template.TemplateID] = template
		templateTypes[template.TemplateID] = template.ComponentType
		instance := existingByName[strings.ToLower(component.Name)]
		if err := validateManifestLayer(manifest.Version, component, template); err != nil {
			return err
		}
		if err := restoreMaskedSecrets(component, template, instance); err != nil {
			return err
		}
		if instance != nil {
			if instance.TemplateID != template.TemplateID {
				return fmt.Errorf(
					"component %q template identity conflict: current=%s manifest=%s",
					component.Name,
					instance.TemplateID,
					template.TemplateID,
				)
			}
			if instance.InstanceType != component.InstanceType {
				return fmt.Errorf(
					"component %q instanceType conflict: current=%s manifest=%s",
					component.Name,
					instance.InstanceType,
					component.InstanceType,
				)
			}
			desired, err := buildApplyDesiredConfig(*component)
			if err != nil {
				return err
			}
			merged, err := validateApplyCommittedConfig(instance, template, desired)
			if err != nil {
				return err
			}
			if err := applyMergedDesiredConfig(component, merged); err != nil {
				return fmt.Errorf("component %q merged input config: %w", component.Name, err)
			}
		}
		if err := validateApplyDraft(component, template, instance); err != nil {
			return err
		}
		if err := s.sealApplyPolicySecrets(component, template, instance); err != nil {
			return err
		}
		inputConfig, err := mapToProtoStruct(component.InputConfig)
		if err != nil {
			return fmt.Errorf("component %q inputConfig: %w", component.Name, err)
		}
		hooks, err := manifestHooksToProto(component.Name, component.Hooks)
		if err != nil {
			return err
		}
		spec := &pb.CanvasComponentSpec{
			TemplateId:   template.TemplateID,
			Name:         component.Name,
			ComponentRef: component.Name,
			DisplayName:  component.DisplayName,
			Description:  component.Description,
			Provider:     component.Provider,
			InstanceType: component.InstanceType,
			InputConfig:  inputConfig,
			Hooks:        hooks,
		}
		for _, dependency := range component.Dependencies {
			spec.Dependencies = append(spec.Dependencies, &pb.CanvasDependency{
				ComponentRef: dependency.ComponentRef,
				IsRequired:   dependency.IsRequired,
			})
		}
		if instance != nil {
			spec.ComponentId = instance.ComponentID
		}
		specs = append(specs, spec)
		policiesByName[component.Name] = component.Policies
	}
	normalizeCanvasHooks(specs)
	// JSON Schema 校验原始配置；插件校验、依赖图与引用校验使用展开配置集引用后的配置
	expandedSpecs, err := s.expandCanvasSpecs(ctx, spaceID, specs)
	if err != nil {
		if status.Code(err) == codes.Internal {
			return err
		}
		return fmt.Errorf("%s", status.Convert(err).Message())
	}
	validation := validateCanvasInputConfigs(specs, templateCache, existingByID)
	validation.Merge(s.validateCanvasApplications(ctx, expandedSpecs, templateCache, existingByID))
	validation.Merge(validateCanvasDAG(expandedSpecs, func(spec *pb.CanvasComponentSpec) map[string]any {
		return policiesByName[spec.GetName()]
	}))
	validation.Merge(validateManifestReferences(expandedSpecs, s.depValidator))
	validation.Merge(validateCanvasComponentRefs(specs))
	validation.Merge(validateCanvasHooks(specs, templateTypes, s.hookTemplateRegistry))
	validation.Merge(validateCanvasHookReferences(specs, s.depValidator))
	if err := validateCanvasEnvNumbering(expandedSpecs, envHasNumbering); err != nil {
		return fmt.Errorf("%s", status.Convert(err).Message())
	}
	if !validation.IsValid {
		messages := make([]string, 0, len(validation.Errors))
		for _, validationErr := range validation.Errors {
			messages = append(messages, validationErr.Error())
		}
		return fmt.Errorf("%s", strings.Join(messages, "; "))
	}
	for index, spec := range specs {
		manifest.Components[index].Hooks = manifestHooksFromRaw(componentHooksFromSpec(spec.GetHooks()))
	}
	return nil
}

func (s *Service) executeApplyPlan(
	ctx context.Context,
	plan *ApplyPlan,
	environment *model.Environment,
) error {
	if plan == nil || environment == nil {
		return status.Error(codes.Internal, "apply plan environment is missing")
	}
	executionEnvironment, err := cloneApplySnapshot(environment)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to snapshot execution environment: %s", redact.SafeErrorMessage(err))
	}
	operator := auth.GetOperator(ctx)
	now := time.Now()

	for _, item := range plan.Creates {
		sourceID, err := s.applyReferenceSourceID(ctx, plan.SpaceID, item)
		if err != nil {
			return applyExecutionError(item.Name, "CREATE reference source", err)
		}
		if item.Existing != nil {
			instance, cloneErr := cloneApplySnapshot(item.Existing)
			if cloneErr != nil {
				return applyExecutionError(item.Name, "CREATE snapshot", cloneErr)
			}
			instance.SourceComponentID = sourceID
			instance.DisplayName = item.Manifest.DisplayName
			instance.Description = item.Manifest.Description
			instance.DesiredConfig = append(model.JSON(nil), item.DesiredConfig...)
			instance.Dependencies = append(model.JSON(nil), item.Dependencies...)
			instance.HasPendingChanges = true
			instance.PendingChangeType = model.PendingChangeTypeAdd
			instance.LastEditedAt = &now
			instance.LastEditedBy = operator
			if err := s.componentInstanceStore.Update(ctx, instance); err != nil {
				return applyExecutionError(item.Name, "CREATE", err)
			}
			if err := s.syncApplySharedRefs(ctx, executionEnvironment.ID, item); err != nil {
				if compensationErr := s.componentInstanceStore.Update(ctx, item.Existing); compensationErr != nil {
					return applyExecutionError(
						item.Name,
						"CREATE shared refs compensation",
						fmt.Errorf("shared refs failed: %w; restore failed: %v", err, compensationErr),
					)
				}
				return applyExecutionError(item.Name, "CREATE shared refs", err)
			}
			continue
		}
		instance := &model.ComponentInstance{
			ComponentID:       item.ComponentID,
			SpaceID:           plan.SpaceID,
			EnvironmentID:     &executionEnvironment.ID,
			TemplateID:        item.Template.TemplateID,
			TemplateVersion:   item.Template.Version,
			Name:              item.Name,
			DisplayName:       item.Manifest.DisplayName,
			Description:       item.Manifest.Description,
			InstanceType:      item.Manifest.InstanceType,
			SourceComponentID: sourceID,
			Category:          item.Template.Category,
			Provider:          item.Template.Provider,
			ComponentType:     item.Template.ComponentType,
			DesiredConfig:     append(model.JSON(nil), item.DesiredConfig...),
			Dependencies:      append(model.JSON(nil), item.Dependencies...),
			HasPendingChanges: true,
			PendingChangeType: model.PendingChangeTypeAdd,
			LastEditedAt:      &now,
			LastEditedBy:      operator,
			Status:            model.StatusUndeployed,
			HealthStatus:      model.HealthStatusUnknown,
		}
		instance.CreatedBy = operator
		instance.UpdatedBy = operator
		if err := s.componentInstanceStore.Create(ctx, instance); err != nil {
			return applyExecutionError(item.Name, "CREATE", err)
		}
		if err := s.adjustSpaceComponentCountBySpaceID(ctx, plan.SpaceID, 1); err != nil {
			if compensationErr := s.componentInstanceStore.Delete(ctx, instance.ID); compensationErr != nil {
				return applyExecutionError(
					item.Name,
					"CREATE count compensation",
					fmt.Errorf("count update failed: %w; delete compensation failed: %v", err, compensationErr),
				)
			}
			return applyExecutionError(item.Name, "CREATE count", err)
		}
		if err := s.syncApplySharedRefs(ctx, executionEnvironment.ID, item); err != nil {
			deleteErr := s.componentInstanceStore.Delete(ctx, instance.ID)
			countErr := s.adjustSpaceComponentCountBySpaceID(ctx, plan.SpaceID, -1)
			if deleteErr != nil || countErr != nil {
				return applyExecutionError(
					item.Name,
					"CREATE shared refs compensation",
					fmt.Errorf("shared refs failed: %w; delete failed: %v; count rollback failed: %v", err, deleteErr, countErr),
				)
			}
			return applyExecutionError(item.Name, "CREATE shared refs", err)
		}
	}

	for _, item := range plan.Updates {
		instance, cloneErr := cloneApplySnapshot(item.Existing)
		if cloneErr != nil {
			return applyExecutionError(item.Name, "UPDATE snapshot", cloneErr)
		}
		if instance.IsReference() {
			sourceID, err := s.applyReferenceSourceID(ctx, plan.SpaceID, item)
			if err != nil {
				return applyExecutionError(item.Name, "UPDATE reference source", err)
			}
			instance.SourceComponentID = sourceID
		}
		instance.DisplayName = item.Manifest.DisplayName
		instance.Description = item.Manifest.Description
		instance.Dependencies = append(model.JSON(nil), item.Dependencies...)
		switch item.PendingTransition {
		case pendingTransitionCancelRemove:
			instance.ClearPendingChanges()
		case pendingTransitionToConfigUpdate:
			instance.DesiredConfig = append(model.JSON(nil), item.DesiredConfig...)
			instance.HasPendingChanges = true
			instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
			instance.LastEditedAt = &now
			instance.LastEditedBy = operator
		case pendingTransitionKeepConfigUpdate:
			instance.DesiredConfig = append(model.JSON(nil), item.DesiredConfig...)
			instance.HasPendingChanges = true
			instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
			instance.LastEditedAt = &now
			instance.LastEditedBy = operator
		}
		if err := s.componentInstanceStore.Update(ctx, instance); err != nil {
			return applyExecutionError(item.Name, "UPDATE", err)
		}
		if err := s.syncApplySharedRefs(ctx, executionEnvironment.ID, item); err != nil {
			if compensationErr := s.componentInstanceStore.Update(ctx, item.Existing); compensationErr != nil {
				return applyExecutionError(
					item.Name,
					"UPDATE shared refs compensation",
					fmt.Errorf("shared refs failed: %w; restore failed: %v", err, compensationErr),
				)
			}
			return applyExecutionError(item.Name, "UPDATE shared refs", err)
		}
	}

	for _, item := range plan.Deletes {
		if item.PendingTransition == pendingTransitionDeleteDraft {
			if err := s.componentInstanceStore.Delete(ctx, item.Existing.ID); err != nil {
				return applyExecutionError(item.Name, "DELETE draft", err)
			}
			if err := s.adjustSpaceComponentCountBySpaceID(ctx, plan.SpaceID, -1); err != nil {
				compensationErr := restoreApplyDeletedComponent(
					ctx,
					s.componentInstanceStore,
					item.Existing,
				)
				if compensationErr != nil {
					return applyExecutionError(
						item.Name,
						"DELETE count compensation",
						fmt.Errorf("count update failed: %w; restore compensation failed: %v", err, compensationErr),
					)
				}
				return applyExecutionError(item.Name, "DELETE count", err)
			}
			if err := s.syncApplySharedRefs(ctx, executionEnvironment.ID, item); err != nil {
				countErr := s.adjustSpaceComponentCountBySpaceID(ctx, plan.SpaceID, 1)
				restoreErr := restoreApplyDeletedComponent(ctx, s.componentInstanceStore, item.Existing)
				if countErr != nil || restoreErr != nil {
					return applyExecutionError(
						item.Name,
						"DELETE shared refs compensation",
						fmt.Errorf("shared refs failed: %w; count rollback failed: %v; restore failed: %v",
							err, countErr, restoreErr),
					)
				}
				return applyExecutionError(item.Name, "DELETE shared refs", err)
			}
			continue
		}
		if !item.Existing.IsPendingRemove() {
			if err := s.componentInstanceStore.MarkForRemoval(ctx, item.Existing.ID, operator); err != nil {
				return applyExecutionError(item.Name, "DELETE", err)
			}
		}
		if err := s.syncApplySharedRefs(ctx, executionEnvironment.ID, item); err != nil {
			if compensationErr := s.componentInstanceStore.Update(ctx, item.Existing); compensationErr != nil {
				return applyExecutionError(
					item.Name,
					"DELETE shared refs compensation",
					fmt.Errorf("shared refs failed: %w; restore failed: %v", err, compensationErr),
				)
			}
			return applyExecutionError(item.Name, "DELETE shared refs", err)
		}
	}
	pendingCount, err := s.componentInstanceStore.CountPendingChangesByEnvironment(ctx, executionEnvironment.ID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to recount pending changes: %s", redact.SafeErrorMessage(err))
	}
	nextStatus := ""
	if pendingCount > 0 && executionEnvironment.Status == model.StatusRunning {
		nextStatus = model.StatusOutOfSync
	} else if pendingCount == 0 && executionEnvironment.Status == model.StatusOutOfSync {
		nextStatus = model.StatusRunning
	}
	if nextStatus != "" {
		if err := s.envStore.UpdateStatus(ctx, executionEnvironment.ID, nextStatus); err != nil {
			return status.Errorf(codes.Internal, "failed to update environment status: %s", redact.SafeErrorMessage(err))
		}
	}
	return nil
}

func (s *Service) syncApplySharedRefs(
	ctx context.Context,
	environmentID uint64,
	item *plannedComponent,
) error {
	if item == nil {
		return nil
	}
	targetIDs := make(map[uint64]struct{}, len(item.SharedRefAdds)+len(item.SharedRefRemoves))
	for _, targetID := range item.SharedRefAdds {
		targetIDs[targetID] = struct{}{}
	}
	for _, targetID := range item.SharedRefRemoves {
		targetIDs[targetID] = struct{}{}
	}
	if len(targetIDs) == 0 {
		return nil
	}
	instances, _, err := s.componentInstanceStore.ListByEnvironment(
		ctx,
		environmentID,
		&componentStore.ListOptions{Page: 1, PageSize: 10000},
	)
	if err != nil {
		return fmt.Errorf("list persisted environment dependencies: %w", err)
	}
	referenced := make(map[string]struct{})
	for _, instance := range instances {
		if instance == nil || instance.IsPendingRemove() {
			continue
		}
		var dependencies []model.ComponentDependency
		if json.Unmarshal(instance.Dependencies, &dependencies) != nil {
			continue
		}
		for _, dependency := range dependencies {
			if dependency.ComponentID != "" {
				referenced[dependency.ComponentID] = struct{}{}
			}
		}
	}
	type rollbackOperation struct {
		targetID uint64
		add      bool
	}
	applied := make([]rollbackOperation, 0, len(targetIDs))
	rollback := func() error {
		var rollbackErrors []error
		for index := len(applied) - 1; index >= 0; index-- {
			operation := applied[index]
			var rollbackErr error
			if operation.add {
				rollbackErr = s.componentInstanceStore.AddSharedRef(ctx, operation.targetID, environmentID)
			} else {
				rollbackErr = s.componentInstanceStore.RemoveSharedRef(ctx, operation.targetID, environmentID)
			}
			if rollbackErr != nil {
				rollbackErrors = append(
					rollbackErrors,
					fmt.Errorf("target %d: %w", operation.targetID, rollbackErr),
				)
			}
		}
		return errors.Join(rollbackErrors...)
	}
	sortedTargetIDs := make([]uint64, 0, len(targetIDs))
	for targetID := range targetIDs {
		sortedTargetIDs = append(sortedTargetIDs, targetID)
	}
	sort.Slice(sortedTargetIDs, func(i, j int) bool { return sortedTargetIDs[i] < sortedTargetIDs[j] })
	envRef := strconv.FormatUint(environmentID, 10)
	for _, targetID := range sortedTargetIDs {
		target, getErr := s.componentInstanceStore.Get(ctx, targetID)
		if getErr != nil {
			return combineApplySharedRefFailure(getErr, rollback())
		}
		if target == nil {
			return combineApplySharedRefFailure(fmt.Errorf("shared target %d not found", targetID), rollback())
		}
		_, shouldReference := referenced[target.ComponentID]
		hadReference := false
		for _, existingRef := range target.SharedRefs {
			if existingRef == envRef {
				hadReference = true
				break
			}
		}
		if shouldReference {
			if addErr := s.componentInstanceStore.AddSharedRef(ctx, targetID, environmentID); addErr != nil {
				return combineApplySharedRefFailure(addErr, rollback())
			}
			if !hadReference {
				applied = append(applied, rollbackOperation{targetID: targetID, add: false})
			}
			continue
		}
		if !hadReference {
			continue
		}
		if removeErr := s.componentInstanceStore.RemoveSharedRef(ctx, targetID, environmentID); removeErr != nil {
			return combineApplySharedRefFailure(removeErr, rollback())
		}
		applied = append(applied, rollbackOperation{targetID: targetID, add: true})
	}
	return nil
}

func combineApplySharedRefFailure(operationErr, rollbackErr error) error {
	if rollbackErr == nil {
		return operationErr
	}
	return fmt.Errorf("operation failed: %w; rollback failed: %v", operationErr, rollbackErr)
}

func restoreApplyDeletedComponent(
	ctx context.Context,
	store componentStore.ComponentInstanceStore,
	instance *model.ComponentInstance,
) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := store.RestoreDeleted(ctx, instance); err != nil {
			lastErr = err
			continue
		}
		return nil
	}
	return lastErr
}

func resolveApplyDependencyIDs(data model.JSON, nameToID map[string]string) model.JSON {
	var dependencies []model.ComponentDependency
	_ = json.Unmarshal(data, &dependencies)
	for index := range dependencies {
		if id := nameToID[strings.ToLower(dependencies[index].ComponentRef)]; id != "" {
			dependencies[index].ComponentID = id
		}
	}
	encoded, _ := json.Marshal(dependencies)
	return model.JSON(encoded)
}

func applyExecutionError(name, action string, err error) error {
	return status.Errorf(
		codes.Internal,
		"apply %s failed for component %q: %s",
		action,
		name,
		redact.SafeErrorMessage(err),
	)
}

func applyPlanResponse(
	plan *ApplyPlan,
	environment *model.Environment,
	dryRun bool,
	deleteTaskID, taskID string,
) *pb.ApplyEnvironmentResponse {
	response := &pb.ApplyEnvironmentResponse{
		EnvironmentName: plan.EnvironmentName,
		DryRun:          dryRun,
		Diff:            &pb.ApplyEnvironmentDiff{},
		Summary:         &pb.ApplyEnvironmentSummary{},
		DeleteTaskId:    deleteTaskID,
		TaskId:          taskID,
	}
	if environment != nil {
		response.EnvironmentId = environment.EnvironmentID
		response.EnvironmentMetadataWillUpdate = plan.EnvironmentMetadataWillUpdate
	}
	response.Diff.Create = applyDiffItems(plan.Creates, dryRun)
	response.Diff.Update = applyDiffItems(plan.Updates, dryRun)
	response.Diff.Delete = applyDiffItems(plan.Deletes, dryRun)
	response.Diff.Unchanged = applyDiffItems(plan.Unchanged, dryRun)
	response.Summary.Create = int32(len(response.Diff.Create))
	response.Summary.Update = int32(len(response.Diff.Update))
	response.Summary.Delete = int32(len(response.Diff.Delete))
	response.Summary.Unchanged = int32(len(response.Diff.Unchanged))
	response.Summary.EnvironmentMetadataWillUpdate = response.EnvironmentMetadataWillUpdate
	return response
}

func applyDiffItems(items []*plannedComponent, dryRun bool) []*pb.ApplyEnvironmentDiffItem {
	result := make([]*pb.ApplyEnvironmentDiffItem, 0, len(items))
	for _, item := range items {
		pending := item.PendingBefore
		if !dryRun {
			switch item.Action {
			case applyActionCreate:
				pending = true
			case applyActionDelete:
				pending = item.PendingTransition != pendingTransitionDeleteDraft
			case applyActionUpdate:
				pending = item.PendingTransition == pendingTransitionToConfigUpdate ||
					item.PendingTransition == pendingTransitionKeepConfigUpdate
			}
		}
		result = append(result, &pb.ApplyEnvironmentDiffItem{
			Name:          item.Name,
			Pending:       pending,
			ChangedBlocks: append([]string(nil), item.ChangedBlocks...),
		})
	}
	return result
}
