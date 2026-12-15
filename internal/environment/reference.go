package environment

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// referenceSourceField 是环境引用实例基础配置中绑定空间级公共组件的字段（值为空间级组件的实例名称）。
const referenceSourceField = "source_component"

// referenceSourceID 返回环境引用实例绑定的空间级公共组件 ID；非引用实例返回空串。
func (s *Service) referenceSourceID(
	ctx context.Context,
	spaceID, instanceType, componentType string,
	config map[string]any,
) (string, error) {
	if instanceType != model.InstanceTypeReference {
		return "", nil
	}
	source, err := s.resolveReferenceSource(ctx, spaceID, componentType, config)
	if err != nil {
		return "", err
	}
	return source.ComponentID, nil
}

// resolveReferenceSource 校验环境引用实例的 source_component：须为同空间、同组件类型、未待删除的空间级组件。
func (s *Service) resolveReferenceSource(
	ctx context.Context,
	spaceID, componentType string,
	config map[string]any,
) (*model.ComponentInstance, error) {
	name, _ := config[referenceSourceField].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: inputConfig.%s 必须填写同空间空间级组件的实例名称",
			ErrReferenceSourceInvalid, referenceSourceField)
	}
	found, _, err := s.componentInstanceStore.List(ctx, &componentStore.ListOptions{
		Page: 1, PageSize: 1,
		Filters: map[string]any{"space_id": spaceID, "environment_id": nil, "name": name},
	})
	if err != nil {
		return nil, fmt.Errorf("查询空间级组件 %q 失败: %w", name, err)
	}
	if len(found) == 0 || found[0] == nil {
		return nil, fmt.Errorf("%w: 空间内不存在空间级组件 %q", ErrReferenceSourceInvalid, name)
	}
	source := found[0]
	if source.ComponentType != componentType {
		return nil, fmt.Errorf("%w: 空间级组件 %q 的类型为 %s，不能作为 %s 组件的引用源",
			ErrReferenceSourceInvalid, name, source.ComponentType, componentType)
	}
	if source.IsPendingRemove() {
		return nil, fmt.Errorf("%w: 空间级组件 %q 正在删除", ErrReferenceSourceInvalid, name)
	}
	return source, nil
}

// resolveCanvasReferenceSources 为画布中的环境引用实例解析绑定的空间级组件 ID（key 为组件规格）。
// 已部署过的引用实例不允许改绑；未提交基础配置的更新沿用已绑定的组件。
func (s *Service) resolveCanvasReferenceSources(
	ctx context.Context,
	spaceID string,
	specs []*pb.CanvasComponentSpec,
	templateTypes map[string]string,
	existingByID map[string]*model.ComponentInstance,
) (map[*pb.CanvasComponentSpec]string, error) {
	sources := make(map[*pb.CanvasComponentSpec]string)
	for _, spec := range specs {
		existing := existingByID[spec.GetComponentId()]
		instanceType := spec.GetInstanceType()
		if instanceType == "" && existing != nil {
			instanceType = existing.InstanceType
		}
		if instanceType != model.InstanceTypeReference {
			continue
		}
		if spec.GetInputConfig() == nil && existing != nil {
			sources[spec] = existing.SourceComponentID
			continue
		}
		sourceID, err := s.referenceSourceID(
			ctx, spaceID, instanceType, templateTypes[spec.GetTemplateId()], spec.GetInputConfig().AsMap(),
		)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] %v", spec.GetName(), err)
		}
		if existing != nil && len(existing.InputConfig) > 0 && existing.SourceComponentID != sourceID {
			return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] %v: 已部署的环境引用实例不允许修改 %s",
				spec.GetName(), ErrReferenceSourceInvalid, referenceSourceField)
		}
		sources[spec] = sourceID
	}
	return sources, nil
}

// validateApplyReferenceSources 预检声明式导入中环境引用实例绑定的空间级组件。
func (s *Service) validateApplyReferenceSources(
	ctx context.Context,
	spaceID string,
	manifest *ApplyManifest,
	templates map[string]*model.ComponentTemplate,
) error {
	for index := range manifest.Components {
		component := &manifest.Components[index]
		template := templates[component.Name]
		if template == nil {
			continue
		}
		if _, err := s.referenceSourceID(
			ctx, spaceID, component.InstanceType, template.ComponentType, component.InputConfig,
		); err != nil {
			return fmt.Errorf("component %q: %w", component.Name, err)
		}
	}
	return nil
}

// applyReferenceSourceID 返回声明式导入组件绑定的空间级组件 ID；非引用实例返回空串。
func (s *Service) applyReferenceSourceID(ctx context.Context, spaceID string, item *plannedComponent) (string, error) {
	if item.Manifest == nil || item.Template == nil {
		return "", nil
	}
	return s.referenceSourceID(
		ctx, spaceID, item.Manifest.InstanceType, item.Template.ComponentType, item.Manifest.InputConfig,
	)
}

// validateReferenceSourcesReady 校验待发布的环境引用实例所绑定的空间级组件已就绪：存在、部署成功过（有生效配置与输出）
// 且未待删除。源组件部署中或上次变更失败时不阻断，两者通过物理宿主级锁串行执行。
func (s *Service) validateReferenceSourcesReady(ctx context.Context, instances []*model.ComponentInstance) error {
	for _, inst := range instances {
		if inst == nil || !inst.IsReference() || inst.IsPendingRemove() {
			continue
		}
		source, err := s.componentInstanceStore.GetByComponentID(ctx, inst.SourceComponentID)
		if err != nil || source == nil {
			return status.Errorf(codes.FailedPrecondition, "%v：组件 [%s] 引用的空间级组件 %s 不存在",
				ErrSpaceDependencyNotReady, inst.Name, inst.SourceComponentID)
		}
		switch {
		case source.IsPendingRemove():
			return status.Errorf(codes.FailedPrecondition, "%v：组件 [%s] 引用的空间级组件 [%s] 正在删除",
				ErrSpaceDependencyNotReady, inst.Name, source.Name)
		case len(source.InputConfig) == 0 || len(source.OutputValues) == 0:
			return status.Errorf(codes.FailedPrecondition, "%v：组件 [%s] 引用的空间级组件 [%s] 尚未部署成功（当前状态：%s）",
				ErrSpaceDependencyNotReady, inst.Name, source.Name, source.Status)
		}
	}
	return nil
}

// shouldPrunePendingRemove 在 shouldPrunePendingRemoveInstance 的基础上，保留仍在物理宿主名下归属子资源记录的实例：
// 如环境引用实例在公共组件上创建过监听器，或预占端口后部署失败，须经删除任务回收，不能直接删除实例记录。
func (s *Service) shouldPrunePendingRemove(ctx context.Context, inst *model.ComponentInstance) bool {
	if !shouldPrunePendingRemoveInstance(inst) {
		return false
	}
	return !s.ownsSubResources(ctx, inst)
}

// ownsSubResources 判断实例在其物理宿主名下是否仍有归属的子资源记录；无法查询时按存在处理，避免遗留记录。
func (s *Service) ownsSubResources(ctx context.Context, inst *model.ComponentInstance) bool {
	if s.subResourcePlanner == nil || s.subResourcePlanner.Store == nil {
		return false
	}
	host := inst.ComponentID
	if inst.IsReference() && inst.SourceComponentID != "" {
		host = inst.SourceComponentID
	}
	rows, err := s.subResourcePlanner.Store.ListByParent(ctx, host)
	if err != nil {
		return true
	}
	for _, row := range rows {
		if row.Owner() == inst.ComponentID {
			return true
		}
	}
	return false
}

// mergeReferenceSourcesIntoRenderData 将环境引用实例所绑定空间级组件的基础配置与输出并入其引用上下文（预览用），
// 与任务执行时的合并规则一致：同名字段以源组件为准，源组件的策略与状态输出不合并。
func (s *Service) mergeReferenceSourcesIntoRenderData(
	ctx context.Context,
	instances []*model.ComponentInstance,
	data map[string]any,
) {
	for _, inst := range instances {
		if inst == nil || !inst.IsReference() {
			continue
		}
		entry, _ := data[inst.Name].(map[string]any)
		if entry == nil {
			continue
		}
		for k, v := range referenceSourceValues(ctx, s.componentInstanceStore, inst) {
			entry[k] = v
		}
	}
}

// referenceSourceValues 返回引用实例所绑定空间级组件的基础配置与输出（不含策略与状态）；源组件不存在时返回 nil。
func referenceSourceValues(
	ctx context.Context,
	store componentStore.ComponentInstanceStore,
	inst *model.ComponentInstance,
) map[string]any {
	source, err := store.GetByComponentID(ctx, inst.SourceComponentID)
	if err != nil || source == nil {
		return nil
	}
	values := map[string]any{}
	if config, err := subresource.DecodeConfig(source.InputConfig); err == nil {
		base, _ := subresource.SplitConfig(config)
		for k, v := range base {
			values[k] = v
		}
	}
	if outputs, err := subresource.DecodeConfig(source.OutputValues); err == nil {
		for k, v := range outputs {
			if k != subresource.ConfigKeyPolicies && k != "status" {
				values[k] = v
			}
		}
	}
	return values
}
