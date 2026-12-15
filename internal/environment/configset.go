package environment

import (
	"context"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// WithConfigSetSource 注入配置集读取方，用于在校验、依赖推导与发布预览前展开 configSetFile 引用。
func WithConfigSetSource(src configsetref.Source) ServiceOption {
	return func(s *Service) {
		s.configSetSource = src
	}
}

// configSetExpansionError 把展开失败映射为 gRPC 错误：用户配置错误为 InvalidArgument，其余为 Internal。
func configSetExpansionError(err error) error {
	if configsetref.IsError(err) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Errorf(codes.Internal, "展开配置集引用失败: %v", err)
}

// expandCanvasSpecs 校验画布（或声明式导入）提交的引用并在内存中展开最新版本，返回与 specs 一一对应的副本；
// 没有引用的 spec 原样返回。草稿保存仍使用原始 specs（保留引用表达式）。
func (s *Service) expandCanvasSpecs(
	ctx context.Context, spaceID string, specs []*pb.CanvasComponentSpec,
) ([]*pb.CanvasComponentSpec, error) {
	out := slices.Clone(specs)
	exp := configsetref.NewExpander(s.configSetSource, spaceID, nil)
	for i, spec := range specs {
		if spec == nil || spec.GetInputConfig() == nil {
			continue
		}
		config := spec.GetInputConfig().AsMap()
		if err := configsetref.Validate(config); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] %v", spec.GetName(), err)
		}
		if !configsetref.HasRefs(config) {
			continue
		}
		expanded, _, err := exp.ExpandConfig(ctx, config)
		if err != nil {
			if configsetref.IsError(err) {
				return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] %v", spec.GetName(), err)
			}
			return nil, configSetExpansionError(err)
		}
		st, err := structpb.NewStruct(expanded)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "组件 [%s] 展开配置转换失败: %v", spec.GetName(), err)
		}
		clone := cloneCanvasSpec(spec)
		clone.InputConfig = st
		out[i] = clone
	}
	return out, nil
}

func cloneCanvasSpec(spec *pb.CanvasComponentSpec) *pb.CanvasComponentSpec {
	return &pb.CanvasComponentSpec{
		ComponentId:      spec.GetComponentId(),
		TemplateId:       spec.GetTemplateId(),
		Name:             spec.GetName(),
		ComponentRef:     spec.GetComponentRef(),
		DisplayName:      spec.GetDisplayName(),
		Description:      spec.GetDescription(),
		InputConfig:      spec.GetInputConfig(),
		Dependencies:     spec.GetDependencies(),
		Provider:         spec.GetProvider(),
		InstanceType:     spec.GetInstanceType(),
		Hooks:            spec.GetHooks(),
		CustomAttributes: spec.GetCustomAttributes(),
	}
}

// expandInstances 以配置集最新版本展开草稿配置、按 configset_refs 展开生效配置，供依赖图构建与预览使用。
func (s *Service) expandInstances(
	ctx context.Context, instances []*model.ComponentInstance,
) ([]*model.ComponentInstance, map[string]model.ConfigSetRefs, error) {
	out, refs, err := configsetref.ExpandInstances(ctx, s.configSetSource, instances)
	if err != nil {
		return nil, nil, configSetExpansionError(err)
	}
	return out, refs, nil
}

// configSetChangesPreview 对比组件已记录的 configset_refs 与本次发布将使用的配置集文件版本，列出正文有变化的文件。
func configSetChangesPreview(inst *model.ComponentInstance, next model.ConfigSetRefs) []*pb.ConfigSetFileVersionChange {
	if inst == nil || inst.IsPendingRemove() {
		return nil
	}
	changes := configsetref.CompareRefs(inst.ConfigSetRefs, next)
	out := make([]*pb.ConfigSetFileVersionChange, 0, len(changes))
	for _, c := range changes {
		out = append(out, &pb.ConfigSetFileVersionChange{
			ConfigSet: c.ConfigSet, File: c.File, FromVersion: int32(c.FromVersion), ToVersion: int32(c.ToVersion),
		})
	}
	return out
}

// rejectGlobalTemplateConfigSetRefs 全局环境模板不属于任何空间，禁止包含配置集引用。
func rejectGlobalTemplateConfigSetRefs(spaceID string, components []*pb.TemplateComponent) error {
	if spaceID != "" {
		return nil
	}
	for _, c := range components {
		for _, st := range []*structpb.Struct{c.GetDefaultValues(), c.GetValueOverrides()} {
			if st != nil && configsetref.Contains(st.AsMap()) {
				return status.Errorf(codes.InvalidArgument,
					"全局环境模板组件 [%s] 不能包含 %s 引用：配置集归属空间", c.GetRefName(), configsetref.FuncName)
			}
		}
	}
	return nil
}
