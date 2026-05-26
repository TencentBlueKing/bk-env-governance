// Package variable provides package functionality.
package variable

import (
	"fmt"
	"regexp"
	"strings"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// keyPattern validates variable key names.
// Must start with letter or underscore, followed by letters, numbers, or underscores.
var keyPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// ValidScopes defines valid scope values.
var ValidScopes = map[string]bool{
	model.ScopeTypeSpace:       true,
	model.ScopeTypeEnvironment: true,
	model.ScopeTypeComponent:   true,
}

// ValidTypes defines valid variable types.
var ValidTypes = map[string]bool{
	model.VariableTypePlain:     true,
	model.VariableTypeSecret:    true,
	model.VariableTypeFile:      true,
	model.VariableTypeJSON:      true,
	model.VariableTypeReference: true,
}

// ValidateCreateRequest validates a CreateVariableRequest.
func ValidateCreateRequest(req *pb.CreateVariableRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.Scope == "" {
		return fmt.Errorf("%w: scope 不能为空", ErrValidationFailed)
	}
	if !ValidScopes[req.Scope] {
		return fmt.Errorf("%w: 无效的作用域类型 '%s'", ErrValidationFailed, req.Scope)
	}
	// scope_id is required for environment and component scope
	if (req.Scope == model.ScopeTypeEnvironment || req.Scope == model.ScopeTypeComponent) && req.ScopeId == "" {
		return fmt.Errorf("%w: 环境级和组件级变量必须指定 scope_id", ErrValidationFailed)
	}
	if err := ValidateKey(req.Key); err != nil {
		return err
	}
	if req.Type == "" {
		return fmt.Errorf("%w: type 不能为空", ErrValidationFailed)
	}
	if !ValidTypes[req.Type] {
		return fmt.Errorf("%w: 无效的变量类型 '%s'", ErrValidationFailed, req.Type)
	}
	return nil
}

// ValidateUpdateRequest validates an UpdateVariableRequest.
func ValidateUpdateRequest(req *pb.UpdateVariableRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.VariableId == "" {
		return fmt.Errorf("%w: variable_id 不能为空", ErrValidationFailed)
	}
	return nil
}

// ValidateKey validates a variable key name.
func ValidateKey(key string) error {
	if key == "" {
		return fmt.Errorf("%w: key 不能为空", ErrValidationFailed)
	}
	if len(key) > 256 {
		return fmt.Errorf("%w: key 长度不能超过 256 个字符", ErrInvalidKeyFormat)
	}
	if !keyPattern.MatchString(key) {
		return fmt.Errorf(
			"%w: key 必须以字母或下划线开头，只能包含字母、数字和下划线",
			ErrInvalidKeyFormat,
		)
	}
	return nil
}

// ValidateVariableValue validates a variable value against validation rules.
func ValidateVariableValue(value string, validation *pb.VariableValidation) []string {
	var errs []string

	if validation == nil {
		return errs
	}

	// Check required
	if validation.Required && value == "" {
		errs = append(errs, "变量值不能为空")
	}

	// Check min length
	if validation.MinLength > 0 && len(value) < int(validation.MinLength) {
		errs = append(errs, fmt.Sprintf("变量值长度不能小于 %d", validation.MinLength))
	}

	// Check max length
	if validation.MaxLength > 0 && len(value) > int(validation.MaxLength) {
		errs = append(errs, fmt.Sprintf("变量值长度不能大于 %d", validation.MaxLength))
	}

	// Check pattern
	if validation.Pattern != "" {
		re, err := regexp.Compile(validation.Pattern)
		if err != nil {
			errs = append(errs, fmt.Sprintf("无效的正则模式: %s", validation.Pattern))
		} else if !re.MatchString(value) {
			errs = append(errs, fmt.Sprintf("变量值不匹配模式: %s", validation.Pattern))
		}
	}

	// Check enum values
	if len(validation.EnumValues) > 0 {
		found := false
		for _, enumVal := range validation.EnumValues {
			if value == enumVal {
				found = true
				break
			}
		}
		if !found {
			errs = append(errs, fmt.Sprintf("变量值必须是以下之一: %s", strings.Join(validation.EnumValues, ", ")))
		}
	}

	return errs
}

// ValidateResolveRequest validates a ResolveVariablesRequest.
func ValidateResolveRequest(req *pb.ResolveVariablesRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	return nil
}

// ValidateRenderRequest validates a RenderTemplateRequest.
func ValidateRenderRequest(req *pb.RenderTemplateRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.Template == "" {
		return fmt.Errorf("%w: template 不能为空", ErrValidationFailed)
	}
	return nil
}

// ValidateExportRequest validates an ExportVariablesRequest.
func ValidateExportRequest(req *pb.ExportVariablesRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.Format != "" && req.Format != "json" && req.Format != "yaml" && req.Format != "env" {
		return fmt.Errorf("%w: 不支持的导出格式 '%s'", ErrValidationFailed, req.Format)
	}
	return nil
}

// ValidateImportRequest validates an ImportVariablesRequest.
func ValidateImportRequest(req *pb.ImportVariablesRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.Scope == "" {
		return fmt.Errorf("%w: scope 不能为空", ErrValidationFailed)
	}
	if !ValidScopes[req.Scope] {
		return fmt.Errorf("%w: 无效的作用域类型 '%s'", ErrValidationFailed, req.Scope)
	}
	if req.Content == "" {
		return fmt.Errorf("%w: content 不能为空", ErrValidationFailed)
	}
	if req.Format != "" && req.Format != "json" && req.Format != "yaml" && req.Format != "env" {
		return fmt.Errorf("%w: 不支持的导入格式 '%s'", ErrValidationFailed, req.Format)
	}
	if req.ConflictStrategy != "" &&
		req.ConflictStrategy != "skip" &&
		req.ConflictStrategy != "overwrite" &&
		req.ConflictStrategy != "error" {
		return fmt.Errorf("%w: 无效的冲突策略 '%s'", ErrValidationFailed, req.ConflictStrategy)
	}
	return nil
}

// ValidateGetHistoryRequest validates a GetVariableHistoryRequest.
func ValidateGetHistoryRequest(req *pb.GetVariableHistoryRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.VariableId == "" {
		return fmt.Errorf("%w: variable_id 不能为空", ErrValidationFailed)
	}
	return nil
}

// ValidateRollbackRequest validates a RollbackVariableRequest.
func ValidateRollbackRequest(req *pb.RollbackVariableRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.VariableId == "" {
		return fmt.Errorf("%w: variable_id 不能为空", ErrValidationFailed)
	}
	if req.TargetVersion <= 0 {
		return fmt.Errorf("%w: target_version 必须大于 0", ErrValidationFailed)
	}
	return nil
}

// ValidateGetSecretRequest validates a GetSecretValueRequest.
func ValidateGetSecretRequest(req *pb.GetSecretValueRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.VariableId == "" {
		return fmt.Errorf("%w: variable_id 不能为空", ErrValidationFailed)
	}
	if req.Purpose == "" {
		return fmt.Errorf("%w: purpose 不能为空（用于审计）", ErrValidationFailed)
	}
	return nil
}
