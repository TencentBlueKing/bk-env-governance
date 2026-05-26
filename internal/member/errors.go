// Package member provides member management service.
package member

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// 成员服务错误码定义
var (
	// 参数与校验类
	ErrValidation         = errors.New("MBR-VAL-001") // 参数校验失败
	ErrInvalidRole        = errors.New("MBR-VAL-002") // 无效的角色代码
	ErrLastAdmin          = errors.New("MBR-VAL-003") // 无法移除空间唯一管理员
	ErrInvalidScope       = errors.New("MBR-VAL-004") // 无效的权限范围配置
	ErrLastAdminDowngrade = errors.New("MBR-VAL-005") // 无法降级空间唯一管理员
	ErrEnvScopeRequired   = errors.New("MBR-VAL-006") // 环境级角色必须指定环境范围
	ErrCannotRemoveOwner  = errors.New("MBR-VAL-007") // 无法移除空间创建者

	// 资源不存在类
	ErrMemberNotFound = errors.New("MBR-NF-001") // 成员不存在
	ErrRoleNotFound   = errors.New("MBR-NF-002") // 角色不存在

	// 冲突类
	ErrMemberExists = errors.New("MBR-CONF-001") // 成员已存在

	// 权限类
	ErrPermissionDenied      = errors.New("MBR-PERM-001") // 无权限管理成员
	ErrPermissionRemoveAdmin = errors.New("MBR-PERM-002") // 无权限移除管理员
	ErrPermissionModifyAdmin = errors.New("MBR-PERM-003") // 无权限修改管理员角色
	ErrPermissionCheckFailed = errors.New("MBR-PERM-004") // 权限校验失败

	// 配额类
	ErrMemberQuotaExceeded = errors.New("MBR-QUOTA-001") // 成员数量超出配额限制

	// 内部错误
	ErrInternal = errors.New("MBR-INT-001") // 成员服务内部错误
)

func toGRPCError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, ErrValidation),
		errors.Is(err, ErrInvalidRole),
		errors.Is(err, ErrLastAdmin),
		errors.Is(err, ErrInvalidScope),
		errors.Is(err, ErrLastAdminDowngrade),
		errors.Is(err, ErrEnvScopeRequired),
		errors.Is(err, ErrCannotRemoveOwner):
		return status.Error(codes.InvalidArgument, err.Error())

	case errors.Is(err, ErrMemberNotFound),
		errors.Is(err, ErrRoleNotFound):
		return status.Error(codes.NotFound, err.Error())

	case errors.Is(err, ErrMemberExists):
		return status.Error(codes.AlreadyExists, err.Error())

	case errors.Is(err, ErrPermissionDenied),
		errors.Is(err, ErrPermissionRemoveAdmin),
		errors.Is(err, ErrPermissionModifyAdmin),
		errors.Is(err, ErrPermissionCheckFailed):
		return status.Error(codes.PermissionDenied, err.Error())

	case errors.Is(err, ErrMemberQuotaExceeded):
		return status.Error(codes.ResourceExhausted, err.Error())

	case errors.Is(err, ErrInternal):
		return status.Error(codes.Internal, err.Error())

	default:
		return status.Error(codes.Internal, err.Error())
	}
}
