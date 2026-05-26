// Package credential provides package functionality.
package credential

import (
	"fmt"
	"regexp"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
)

// namePattern validates credential names.
// Must be lowercase letters, numbers, and hyphens; 2-63 characters; start/end with alphanumeric.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// ValidScopeTypes defines valid scope types.
var ValidScopeTypes = map[string]bool{
	"space":       true,
	"environment": true,
}

// ValidStatuses defines valid credential statuses.
var ValidStatuses = map[string]bool{
	"active":   true,
	"disabled": true,
	"expired":  true,
}

// ValidActions defines valid usage actions.
var ValidActions = map[string]bool{
	"read":   true,
	"inject": true,
	"verify": true,
}

// ValidResults defines valid usage results.
var ValidResults = map[string]bool{
	"success": true,
	"denied":  true,
	"failed":  true,
}

// ValidateCreateRequest validates a CreateCredentialRequest.
func ValidateCreateRequest(req *pb.CreateCredentialRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if err := ValidateName(req.Name); err != nil {
		return err
	}
	if req.DisplayName == "" {
		return fmt.Errorf("%w: display_name 不能为空", ErrValidationFailed)
	}
	if req.Type == "" {
		return fmt.Errorf("%w: type 不能为空", ErrValidationFailed)
	}
	if req.Data == nil || len(req.Data.Fields) == 0 {
		return fmt.Errorf("%w: data 不能为空", ErrValidationFailed)
	}
	if req.Scope == nil {
		return fmt.Errorf("%w: scope 不能为空", ErrValidationFailed)
	}
	if err := ValidateScope(req.Scope); err != nil {
		return err
	}
	return nil
}

// ValidateUpdateRequest validates an UpdateCredentialRequest.
func ValidateUpdateRequest(req *pb.UpdateCredentialRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.CredentialId == "" {
		return fmt.Errorf("%w: credential_id 不能为空", ErrValidationFailed)
	}
	if req.Scope != nil {
		if err := ValidateScope(req.Scope); err != nil {
			return err
		}
	}
	return nil
}

// ValidateName validates a credential name.
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: name 不能为空", ErrValidationFailed)
	}
	if len(name) < 2 || len(name) > 63 {
		return fmt.Errorf("%w: name 长度必须在 2-63 个字符之间", ErrInvalidNameFormat)
	}
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w: name 必须由小写字母、数字、中划线组成，以字母开头，以字母或数字结尾", ErrInvalidNameFormat)
	}
	return nil
}

// ValidateScope validates a credential scope.
func ValidateScope(scope *pb.CredentialScope) error {
	if scope == nil {
		return nil
	}
	if scope.Type != "" && !ValidScopeTypes[scope.Type] {
		return fmt.Errorf("%w: 无效的范围类型 '%s'", ErrInvalidScope, scope.Type)
	}
	if scope.Type == "environment" && len(scope.EnvironmentIds) == 0 {
		return fmt.Errorf("%w: 环境级范围必须指定 environment_ids", ErrInvalidScope)
	}
	return nil
}

// ValidateGetDataRequest validates a GetCredentialDataRequest.
func ValidateGetDataRequest(req *pb.GetCredentialDataRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.CredentialId == "" {
		return fmt.Errorf("%w: credential_id 不能为空", ErrValidationFailed)
	}
	if req.Purpose == "" {
		return fmt.Errorf("%w: purpose 不能为空（用于审计）", ErrValidationFailed)
	}
	return nil
}

// ValidateRotationConfig validates a rotation configuration.
func ValidateRotationConfig(config *pb.RotationConfig) error {
	if config == nil {
		return nil
	}
	if config.Enabled {
		if config.IntervalDays <= 0 || config.IntervalDays > 365 {
			return fmt.Errorf("%w: interval_days 必须在 1-365 天之间", ErrValidationFailed)
		}
		if config.NotifyBeforeDays < 0 || config.NotifyBeforeDays > 30 {
			return fmt.Errorf("%w: notify_before_days 必须在 0-30 天之间", ErrValidationFailed)
		}
	}
	return nil
}

// ValidateRecordUsageRequest validates a RecordUsageRequest.
func ValidateRecordUsageRequest(req *pb.RecordUsageRequest) error {
	if req.CredentialId == "" {
		return fmt.Errorf("%w: credential_id 不能为空", ErrValidationFailed)
	}
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	if req.UserId == "" {
		return fmt.Errorf("%w: user_id 不能为空", ErrValidationFailed)
	}
	if !ValidActions[req.Action] {
		return fmt.Errorf("%w: 无效的 action '%s'", ErrValidationFailed, req.Action)
	}
	if !ValidResults[req.Result] {
		return fmt.Errorf("%w: 无效的 result '%s'", ErrValidationFailed, req.Result)
	}
	return nil
}

// ValidateListUsageLogsRequest validates a ListUsageLogsRequest.
func ValidateListUsageLogsRequest(req *pb.ListUsageLogsRequest) error {
	if req.SpaceId == "" {
		return fmt.Errorf("%w: space_id 不能为空", ErrValidationFailed)
	}
	return nil
}
