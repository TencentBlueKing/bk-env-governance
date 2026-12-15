// Package component provides component management service.
package component

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
)

const errCodeInternal = "CMP-INT-001"

// Service layer errors for Component Service.
var (
	// Validation errors (CMP-VAL-xxx)
	ErrTemplateNameRequired          = errors.New("CMP-VAL-001: 模板名称不能为空")
	ErrInvalidCategory               = errors.New("CMP-VAL-002: 无效的组件分类")
	ErrProviderRequired              = errors.New("CMP-VAL-003: 组件提供者不能为空")
	ErrVersionRequired               = errors.New("CMP-VAL-004: 版本号不能为空")
	ErrInstanceNameRequired          = errors.New("CMP-VAL-005: 实例名称不能为空")
	ErrTemplateIDRequired            = errors.New("CMP-VAL-006: 模板ID不能为空")
	ErrSpaceRequired                 = errors.New("CMP-VAL-007: 空间ID不能为空")
	ErrInvalidID                     = errors.New("CMP-VAL-008: ID格式非法")
	ErrInstanceNameInvalid           = errors.New("CMP-VAL-010: 实例名称格式非法")
	ErrDependencyComponentIDRequired = errors.New("CMP-VAL-011: 依赖的组件ID不能为空")
	ErrInputConfigInvalid            = errors.New("CMP-VAL-012: 输入配置校验失败")
	ErrInputSchemaInvalid            = errors.New("CMP-VAL-013: InputSchema 解析失败")
	ErrCustomAttributesInvalid       = errors.New("CMP-VAL-014: 自定义属性校验失败")
	ErrActionNameRequired            = errors.New("CMP-VAL-015: 动作名称不能为空")
	ErrActionNotDeclared             = errors.New("CMP-VAL-016: 组件模板未声明该动作")
	ErrActionParamsNotSupported      = errors.New("CMP-VAL-017: 该动作不接受输入参数")
	ErrSpaceScopedConfigReference    = errors.New("CMP-VAL-018: 空间级组件的配置与策略禁止引用环境内组件")
	ErrActionParamsInvalid           = errors.New("CMP-VAL-019: 动作输入参数校验失败")
	ErrConsoleEnvironmentMismatch    = errors.New("CMP-VAL-020: 组件不属于指定环境")
	ErrConsoleInstanceAmbiguous      = errors.New("CMP-VAL-021: 多实例沙箱必须指定目标实例名称")

	// Not found errors (CMP-NF-xxx)
	ErrTemplateNotFound        = errors.New("CMP-NF-001: 组件模板不存在")
	ErrInstanceNotFound        = errors.New("CMP-NF-002: 组件实例不存在")
	ErrSpaceNotFound           = errors.New("CMP-NF-003: 空间不存在")
	ErrEnvironmentNotFound     = errors.New("CMP-NF-004: 环境不存在")
	ErrConsoleInstanceNotFound = errors.New("CMP-NF-005: 目标实例不属于当前沙箱组件")

	// Conflict errors (CMP-CONF-xxx)
	ErrTemplateHasInstances  = errors.New("CMP-CONF-001: 模板存在实例，无法删除")
	ErrInstanceHasDeps       = errors.New("CMP-CONF-002: 组件被依赖，无法删除")
	ErrTemplateNameExists    = errors.New("CMP-CONF-003: 模板名称已存在")
	ErrHasActiveReferences   = errors.New("CMP-CONF-004: 存在未解除的环境级依赖引用，无法删除")
	ErrHasDerivedInstances   = errors.New("CMP-CONF-005: 存在派生实例，无法删除")
	ErrNotSpaceScoped        = errors.New("CMP-CONF-006: 目标组件不是空间级组件")
	ErrInstanceNameExists    = errors.New("CMP-CONF-007: 实例名称在该环境内已存在")
	ErrSpaceScopedNameExists = errors.New("CMP-CONF-008: 空间级组件名称已存在")
	// ErrSpaceScopedDeleteRequiresDedicatedAPI DeleteInstance 不处理空间级组件，避免绕过引用检查与销毁闭环
	ErrSpaceScopedDeleteRequiresDedicatedAPI = errors.New(
		"CMP-CONF-009: 空间级组件须通过 DeleteSpaceScopedComponent 删除（CLI: bkenv delete component --space-scoped）")

	// Precondition errors (CMP-PRE-xxx)
	ErrTemplateNotPublished    = errors.New("CMP-PRE-001: 模板未发布，无法创建实例")
	ErrActionNotApplicable     = errors.New("CMP-PRE-002: 组件当前状态不允许执行该动作")
	ErrComponentBusy           = errors.New("CMP-PRE-003: 组件正在部署，请等待任务结束后再删除")
	ErrConsoleNotSupported     = errors.New("CMP-PRE-004: 仅托管沙箱组件支持 WebConsole 直连登录")
	ErrConsoleInstanceNotReady = errors.New("CMP-PRE-005: 沙箱实例尚未就绪，暂不可登录")
	ErrConsoleUnavailable      = errors.New("CMP-PRE-006: 平台未启用沙箱 WebConsole 直连能力")
	ErrConsoleRateLimited      = errors.New("CMP-LIM-001: 申请 WebConsole 会话过于频繁，请稍后重试")

	// Internal errors (CMP-INT-xxx)
	ErrInternalError = errors.New(errCodeInternal + ": 组件服务内部错误")
)

// ErrorCode extracts the error code from an error.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	// Extract code from error message (format: "XXX-XXX-XXX: message")
	msg := err.Error()
	if len(msg) >= 11 && msg[3] == '-' && msg[7] == '-' {
		return msg[:11]
	}
	return errCodeInternal
}

// toGRPCError converts service errors to gRPC status errors.
// 幂等：若 err 已是 gRPC status error（含被 %w 包装的），原样返回，避免二次包装丢失原有 code。
// 使用 errors.Is，支持 fmt.Errorf("%w", ErrXxx) 包装后仍映射到正确 code。
//
// TODO: 错误转换已统一在 handler 层调用，service 层不再调用 toGRPCError；
// 基础设施错误（"failed to ..."）已改为返回原始 error，由 handler 兜底映射 codes.Internal。
// service 层仍残留两类直接构造的 status.Error/Errorf，待后续 PR 收敛为领域错误 + 扩展下方映射：
//  1. 临时业务码校验（InvalidArgument）：CMP-VAL-009/002/011、CMP-REG-005、external_info、
//     instance_types 序列化失败，以及 task client 未配置、"已部署不支持编辑" 等 —— 需新增
//     对应 ErrXxx sentinel 才能保持 code + message 不变。
//  2. convertValidationErrors：DEP-*/REF-* 校验错误，需引入对应 sentinel 后再迁移。
//
// 注：service_hook.go 亦有同类残留 status.Error/Errorf，一并在上述 PR 中处理。
func toGRPCError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}

	var code codes.Code
	switch {
	case errorMatchesAny(err, ErrTemplateNotFound, ErrInstanceNotFound, ErrSpaceNotFound,
		ErrEnvironmentNotFound, ErrConsoleInstanceNotFound):
		code = codes.NotFound
	case errorMatchesAny(err, ErrTemplateNameExists, ErrInstanceNameExists, ErrSpaceScopedNameExists):
		code = codes.AlreadyExists
	case errorMatchesAny(err, ErrConsoleRateLimited):
		code = codes.ResourceExhausted
	case errorMatchesAny(err, ErrTemplateHasInstances, ErrInstanceHasDeps, ErrTemplateNotPublished,
		ErrHasActiveReferences, ErrHasDerivedInstances, ErrNotSpaceScoped, ErrActionNotApplicable,
		ErrSpaceScopedDeleteRequiresDedicatedAPI, ErrComponentBusy,
		ErrConsoleNotSupported, ErrConsoleInstanceNotReady, ErrConsoleUnavailable):
		code = codes.FailedPrecondition
	case errorMatchesAny(err, ErrTemplateNameRequired, ErrProviderRequired, ErrVersionRequired,
		ErrInstanceNameRequired, ErrInstanceNameInvalid, ErrTemplateIDRequired,
		ErrSpaceRequired, ErrInvalidID, ErrInvalidCategory, ErrDependencyComponentIDRequired,
		ErrInputConfigInvalid, ErrInputSchemaInvalid, ErrCustomAttributesInvalid,
		ErrActionNameRequired, ErrActionNotDeclared, ErrActionParamsNotSupported,
		ErrSpaceScopedConfigReference, ErrActionParamsInvalid,
		ErrConsoleEnvironmentMismatch, ErrConsoleInstanceAmbiguous):
		code = codes.InvalidArgument
	default:
		code = codes.Internal
	}
	return status.Error(code, err.Error())
}

// errorMatchesAny reports whether err matches any of the target sentinel errors via errors.Is.
func errorMatchesAny(err error, targets ...error) bool {
	for _, t := range targets {
		if errors.Is(err, t) {
			return true
		}
	}
	return false
}

// convertValidationErrors 将依赖校验错误转换为 gRPC 错误
func convertValidationErrors(errors []*depgraph.ValidationError) error {
	if len(errors) == 0 {
		return nil
	}

	// 返回第一个错误
	err := errors[0]
	switch err.Code {
	case depgraph.ErrCodeCyclicDependency:
		return status.Errorf(codes.FailedPrecondition, "DEP-CYC-001: %s", err.Message)
	case depgraph.ErrCodeRequiredDepNotFound:
		return status.Errorf(codes.NotFound, "DEP-REQ-001: %s", err.Message)
	case depgraph.ErrCodeHasDependents:
		return status.Errorf(codes.FailedPrecondition, "DEP-DEL-001: %s", err.Message)
	case depgraph.ErrCodeRefSyntaxError:
		return status.Errorf(codes.InvalidArgument, "REF-SYN-001: %s", err.Message)
	case depgraph.ErrCodeRefNodeNotFound:
		return status.Errorf(codes.InvalidArgument, "REF-MIS-001: %s", err.Message)
	default:
		return status.Errorf(codes.Internal, "%s: %s", err.Code, err.Message)
	}
}
