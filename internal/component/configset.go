package component

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// WithConfigSetSource 注入配置集读取方，用于在依赖图与应用配置校验前展开 configSetFile 引用。
func WithConfigSetSource(src configsetref.Source) ServiceOption {
	return func(s *Service) {
		s.configSetSource = src
	}
}

// expandConfigSetRefs 校验实例草稿中的引用语法，并返回按最新配置集版本展开的实例副本（仅用于校验，
// 草稿仍保存原始引用）。空间级组件同样只解析所在空间的配置集。
func (s *Service) expandConfigSetRefs(
	ctx context.Context, inst *model.ComponentInstance,
) (*model.ComponentInstance, error) {
	config, err := subresource.DecodeConfig(inst.GetEffectiveConfig())
	if err != nil {
		return inst, nil
	}
	if err := configsetref.Validate(config); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] %v", inst.Name, err)
	}
	if !configsetref.InstanceHasRefs(inst) {
		return inst, nil
	}
	expanded, err := configsetref.NewInstanceExpander(s.configSetSource).ExpandInstance(ctx, inst)
	if err != nil {
		if configsetref.IsError(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Errorf(codes.Internal, "展开配置集引用失败: %v", err)
	}
	return expanded.Instance, nil
}

// expandEnvironmentInstances 展开环境内其他实例的引用，供依赖图构建。
func (s *Service) expandEnvironmentInstances(
	ctx context.Context, instances []*model.ComponentInstance,
) ([]*model.ComponentInstance, error) {
	out, _, err := configsetref.ExpandInstances(ctx, s.configSetSource, instances)
	if err != nil {
		if configsetref.IsError(err) {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		return nil, status.Errorf(codes.Internal, "展开配置集引用失败: %v", err)
	}
	return out, nil
}

// validateSpaceScopedConfigSetConfig 空间级组件展开配置集引用后同样不能引用其他组件。
func (s *Service) validateSpaceScopedConfigSetConfig(ctx context.Context, instance *model.ComponentInstance) error {
	if !instance.IsSpaceScoped() {
		return nil
	}
	expanded, err := s.expandConfigSetRefs(ctx, instance)
	if err != nil {
		return err
	}
	return validateSpaceScopedConfig(expanded)
}
