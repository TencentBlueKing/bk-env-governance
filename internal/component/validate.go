package component

import (
	"context"
	"fmt"
	"regexp"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/naming"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// namePattern validates template names (lowercase letters, numbers, hyphens).
var namePattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,61}[a-z0-9]$")

// instanceNamePatternStr 同时用于校验与错误提示，保证两者不脱节。
const instanceNamePatternStr = naming.ComponentInstancePattern

// validateProtoDependencies 校验依赖列表入口字段：componentId 不能为空。
func validateProtoDependencies(deps []*pb.ComponentDependency) error {
	for _, d := range deps {
		if d == nil || d.ComponentId == "" {
			return ErrDependencyComponentIDRequired
		}
	}
	return nil
}

// validateInstanceFields 校验创建/导入实例时的必填标识字段与名称格式。
func validateInstanceFields(name, templateID, spaceID string) error {
	if name == "" {
		return ErrInstanceNameRequired
	}
	if naming.ValidateComponentInstanceName(name) != nil {
		return fmt.Errorf(
			"%w：%q 不符合 %s（须以字母开头，仅允许 ASCII 字母、数字和下划线，不允许连字符）",
			ErrInstanceNameInvalid, name, instanceNamePatternStr,
		)
	}
	if templateID == "" {
		return ErrTemplateIDRequired
	}
	if spaceID == "" {
		return ErrSpaceRequired
	}
	return nil
}

// requireSpace 校验 spaceID 非空、按业务 ID 加载空间并断言存在，返回空间模型。
func (s *Service) requireSpace(ctx context.Context, spaceID string) (*model.Space, error) {
	if spaceID == "" {
		return nil, ErrSpaceRequired
	}
	sp, err := s.spaceStore.GetBySpaceID(ctx, spaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get space: %w", err)
	}
	if sp == nil {
		return nil, ErrSpaceNotFound
	}
	return sp, nil
}

// resolveEnvironment 按环境业务 ID 加载环境并断言存在。
// envID 为空表示不限定环境，返回 (nil, nil)。
func (s *Service) resolveEnvironment(ctx context.Context, envID string) (*model.Environment, error) {
	if envID == "" {
		return nil, nil
	}
	env, err := s.envStore.GetByEnvironmentID(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("failed to get environment: %w", err)
	}
	if env == nil {
		return nil, ErrEnvironmentNotFound
	}
	return env, nil
}

// requireTemplate 按模板业务 ID 加载组件模板并断言存在。
func (s *Service) requireTemplate(ctx context.Context, templateID string) (*model.ComponentTemplate, error) {
	tpl, err := s.templateStore.GetByTemplateID(ctx, templateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get template: %w", err)
	}
	if tpl == nil {
		return nil, ErrTemplateNotFound
	}
	return tpl, nil
}

// requirePublishedTemplate 加载组件模板并断言其已发布。
func (s *Service) requirePublishedTemplate(ctx context.Context, templateID string) (*model.ComponentTemplate, error) {
	tpl, err := s.requireTemplate(ctx, templateID)
	if err != nil {
		return nil, err
	}
	if !tpl.IsPublished() {
		return nil, ErrTemplateNotPublished
	}
	return tpl, nil
}
