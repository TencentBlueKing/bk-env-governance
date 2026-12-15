package component

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	defaultConsoleRateLimit       = 10
	defaultConsoleRateWindow      = time.Minute
	defaultConsoleCallTimeoutSecs = 15
)

// ConsoleOpener 经插件服务为组件实例申请一次性 WebConsole 会话。
type ConsoleOpener interface {
	OpenConsoleSession(ctx context.Context, req *plugin.ConsoleSessionRequest) (*plugin.ConsoleSessionResult, error)
}

// WithConsoleOpener 注入 WebConsole 会话申请客户端（默认使用 plugin.ClientConsole）。
func WithConsoleOpener(opener ConsoleOpener) ServiceOption {
	return func(s *Service) {
		s.consoleOpener = opener
	}
}

// WithConsoleRateLimit 覆盖每个 (user_id, component_id) 在时间窗口内的会话申请上限（仅用于调优或测试）。
func WithConsoleRateLimit(limit int, window time.Duration) ServiceOption {
	return func(s *Service) {
		if limit > 0 && window > 0 {
			s.consoleLimiter = newConsoleRateLimiter(limit, window)
		}
	}
}

type sandboxHostOutput struct {
	Name   string `json:"name"`
	IP     string `json:"ip"`
	Status string `json:"status"`
	Ready  bool   `json:"ready"`
}

// CreateConsoleSession 为托管沙箱实例申请短效 WebConsole 会话。
//
// 安全边界：
//  1. 强制真实登录用户态（拒绝匿名及 system 内部调用）；
//  2. 加载真实组件后按环境级 RBAC（ScopeTypeEnvironment + env.EnvironmentID）校验 component:operate
//     （空间级组件校验 space:update），防止同空间跨环境水平越权；
//  3. 仅放行 running 状态的 system/sandbox managed 组件，且实例名必须精确命中 OutputValues.hosts[] 且 ready=true；
//  4. 成功、失败与越权全部记入敏感审计日志，严禁落盘 consoleUrl 或 session_id。
func (s *Service) CreateConsoleSession(
	ctx context.Context,
	req *pb.CreateConsoleSessionRequest,
) (resp *pb.CreateConsoleSessionResponse, retErr error) {
	userID := strings.TrimSpace(auth.GetUserID(ctx))
	if userID == "" || userID == auth.SystemOperator {
		return nil, status.Error(codes.Unauthenticated, auth.ErrUnauthenticated.Error())
	}
	spaceID := strings.TrimSpace(req.GetSpaceId())
	if spaceID == "" {
		return nil, ErrSpaceRequired
	}
	componentID := strings.TrimSpace(req.GetComponentId())
	if componentID == "" {
		return nil, ErrInvalidID
	}

	instance, err := s.resolveInstanceInSpace(ctx, componentID, spaceID)
	if err != nil {
		return nil, err
	}

	envBusinessID, err := s.resolveConsoleEnvironmentID(ctx, instance)
	if err != nil {
		return nil, err
	}

	// 1. 精确资源级 RBAC：优先校验真实归属权限，避免未授权用户探测环境/实例状态。
	requestedInstance := strings.TrimSpace(req.GetInstanceName())
	if err := s.authorizeConsoleAccess(ctx, instance, envBusinessID); err != nil {
		s.recordConsoleAudit(ctx, instance, envBusinessID, requestedInstance, "", "", audithelper.ResultDenied, err)
		return nil, err
	}

	resolvedInstance := requestedInstance
	resolvedIP := ""
	bcsRequestID := ""
	defer func() {
		result := audithelper.ResultSuccess
		if retErr != nil {
			result = audithelper.ResultFailed
		}
		s.recordConsoleAudit(ctx, instance, envBusinessID, resolvedInstance, resolvedIP, bcsRequestID, result, retErr)
	}()

	// 2. 校验可选 environmentId 与组件真实归属环境一致。
	if reqEnvID := strings.TrimSpace(req.GetEnvironmentId()); reqEnvID != "" && reqEnvID != envBusinessID {
		return nil, ErrConsoleEnvironmentMismatch
	}

	// 3. 频控保护：按 (user_id, component_id) 限制单位时间内的申请频次。
	if s.consoleLimiter != nil && !s.consoleLimiter.allow(userID+":"+instance.ComponentID) {
		return nil, ErrConsoleRateLimited
	}

	// 4. 校验组件类型、托管模式与运行态。
	tpl, err := s.templateStore.GetByTemplateID(ctx, instance.TemplateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get component template: %w", err)
	}
	if tpl == nil {
		return nil, ErrTemplateNotFound
	}
	if tpl.Provider != "system" || tpl.ComponentType != "sandbox" || instance.InstanceType != model.InstanceTypeManaged {
		return nil, ErrConsoleNotSupported
	}
	if instance.Status != model.StatusRunning {
		return nil, fmt.Errorf("%w: 当前组件状态为 %s", ErrConsoleInstanceNotReady, instance.Status)
	}

	// 5. 实例白名单初筛：必须精确命中 OutputValues.hosts[] 且 ready=true。
	host, err := selectSandboxHost(instance.OutputValues, requestedInstance)
	if err != nil {
		return nil, err
	}
	resolvedInstance = host.Name
	resolvedIP = host.IP

	if s.consoleOpener == nil {
		return nil, ErrConsoleUnavailable
	}

	// 6. 同步调用 platform-plugin 零信任二次校验并向 BCS 申请短效会话。
	result, err := s.consoleOpener.OpenConsoleSession(ctx, &plugin.ConsoleSessionRequest{
		PluginService: tpl.PluginService(),
		Provider:      tpl.Provider,
		ComponentType: tpl.ComponentType,
		ComponentID:   instance.ComponentID,
		InstanceType:  instance.InstanceType,
		SpaceID:       instance.SpaceID,
		EnvironmentID: envBusinessID,
		Operator:      userID,
		InstanceName:  host.Name,
		Timeout:       defaultConsoleCallTimeoutSecs,
	})
	if err != nil {
		return nil, mapConsolePluginError(err)
	}
	bcsRequestID = result.BCSRequestID

	return &pb.CreateConsoleSessionResponse{
		ConsoleUrl:       result.ConsoleURL,
		ExpiresInSeconds: result.ExpiresInSeconds,
		InstanceName:     host.Name,
		InstanceIp:       host.IP,
	}, nil
}

func (s *Service) resolveConsoleEnvironmentID(ctx context.Context, instance *model.ComponentInstance) (string, error) {
	if instance.EnvironmentID == nil {
		return "", nil
	}
	if s.envStore == nil {
		return "", fmt.Errorf("environment store is not configured")
	}
	env, err := s.envStore.Get(ctx, *instance.EnvironmentID)
	if err != nil {
		return "", fmt.Errorf("failed to get environment: %w", err)
	}
	if env == nil {
		return "", ErrEnvironmentNotFound
	}
	return env.EnvironmentID, nil
}

func (s *Service) authorizeConsoleAccess(
	ctx context.Context,
	instance *model.ComponentInstance,
	envBusinessID string,
) error {
	if instance.EnvironmentID != nil {
		return auth.Authorize(
			ctx, s.authorizer, instance.SpaceID,
			auth.PermComponentOperate, model.ScopeTypeEnvironment, envBusinessID,
		)
	}
	return auth.Authorize(ctx, s.authorizer, instance.SpaceID, auth.PermSpaceUpdate, model.ScopeTypeSpace, "")
}

func selectSandboxHost(rawOutput model.JSON, requestedName string) (*sandboxHostOutput, error) {
	if len(rawOutput) == 0 {
		return nil, ErrConsoleInstanceNotReady
	}
	var parsed struct {
		Hosts []sandboxHostOutput `json:"hosts"`
	}
	if err := json.Unmarshal(rawOutput, &parsed); err != nil {
		return nil, fmt.Errorf("failed to parse sandbox output_values: %w", err)
	}
	if len(parsed.Hosts) == 0 {
		return nil, ErrConsoleInstanceNotReady
	}

	var matched *sandboxHostOutput
	if requestedName == "" {
		if len(parsed.Hosts) > 1 {
			return nil, ErrConsoleInstanceAmbiguous
		}
		matched = &parsed.Hosts[0]
	} else {
		for i := range parsed.Hosts {
			if parsed.Hosts[i].Name == requestedName {
				matched = &parsed.Hosts[i]
				break
			}
		}
		if matched == nil {
			return nil, ErrConsoleInstanceNotFound
		}
	}
	if strings.TrimSpace(matched.Name) == "" {
		return nil, ErrConsoleInstanceNotReady
	}
	if !matched.Ready {
		return nil, fmt.Errorf("%w: 实例 %s 当前状态为 %s", ErrConsoleInstanceNotReady, matched.Name, matched.Status)
	}
	return matched, nil
}

func mapConsolePluginError(err error) error {
	var cpe *plugin.ConsolePluginError
	if !errors.As(err, &cpe) {
		return err
	}
	switch cpe.Code {
	case plugin.ErrorCodeValidation:
		return status.Error(codes.InvalidArgument, cpe.Message)
	case "RESOURCE_NOT_FOUND":
		return status.Error(codes.NotFound, cpe.Message)
	case "RESOURCE_NOT_OWNED":
		return status.Error(codes.PermissionDenied, "无权访问目标沙箱实例")
	case "PREREQUISITE_NOT_MET":
		return status.Error(codes.FailedPrecondition, cpe.Message)
	default:
		return status.Error(codes.Internal, cpe.Message)
	}
}

// recordConsoleAudit 记录 WebConsole 登录审计（严禁包含 consoleUrl 与 session_id）。
func (s *Service) recordConsoleAudit(
	ctx context.Context,
	instance *model.ComponentInstance,
	envBusinessID, instanceName, instanceIP, bcsRequestID, result string,
	err error,
) {
	if s.auditHelper == nil || instance == nil {
		return
	}
	meta := map[string]interface{}{}
	if instanceName != "" {
		meta["instance_name"] = instanceName
	}
	if instanceIP != "" {
		meta["instance_ip"] = instanceIP
	}
	if bcsRequestID != "" {
		meta["bcs_request_id"] = bcsRequestID
	}
	labels := map[string]string{
		audithelper.LabelEnvironmentID: envBusinessID,
		audithelper.LabelInstanceName:  instanceName,
	}
	opts := audithelper.RecordOptions{
		SpaceID:      instance.SpaceID,
		Category:     audithelper.CategoryComponent,
		Action:       audithelper.ActionConsoleLogin,
		ResourceType: audithelper.ResourceTypeComponent,
		ResourceID:   instance.ComponentID,
		ResourceName: instance.Name,
		IsSensitive:  true,
		Metadata:     meta,
		Labels:       labels,
	}
	switch result {
	case audithelper.ResultSuccess:
		s.auditHelper.RecordSuccess(ctx, opts, nil, nil)
	case audithelper.ResultDenied:
		s.auditHelper.RecordDenied(ctx, opts, err)
	default:
		s.auditHelper.RecordFailure(ctx, opts, err, nil, nil)
	}
}

// consoleRateLimiter 按 key 统计滑动时间窗口内的请求频次，防止短时间内刷爆 BCS 会话配额或探测实例。
type consoleRateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	now    func() time.Time
	counts map[string]int
	recent []consoleAdmission
}

type consoleAdmission struct {
	key string
	at  time.Time
}

func newConsoleRateLimiter(limit int, window time.Duration) *consoleRateLimiter {
	return &consoleRateLimiter{
		limit:  limit,
		window: window,
		now:    time.Now,
		counts: make(map[string]int),
	}
}

func (l *consoleRateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	cutoff := now.Add(-l.window)
	// 放行记录按时间入队；只弹出已过期的队首，无需逐个扫描所有用户或等待同一个键再次访问。
	for len(l.recent) > 0 && !l.recent[0].at.After(cutoff) {
		expired := l.recent[0].key
		l.recent[0] = consoleAdmission{}
		l.recent = l.recent[1:]
		l.counts[expired]--
		if l.counts[expired] == 0 {
			delete(l.counts, expired)
		}
	}
	if l.counts[key] >= l.limit {
		return false
	}
	l.counts[key]++
	l.recent = append(l.recent, consoleAdmission{key: key, at: now})
	return true
}
