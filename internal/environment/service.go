// Package environment provides environment management service.
package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/component"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	"github.com/Tencent/bk-env-governance/internal/envdag"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/store/spacebcsproject"
)

// namePattern validates environment names (lowercase letters, numbers, hyphens).
var namePattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,61}[a-z0-9]$")

// ServiceOption configures the Service.
type ServiceOption func(*Service)

// WithEnvStore sets the environment store.
func WithEnvStore(store envStore.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.envStore = store
	}
}

// WithTemplateStore sets the environment template store.
func WithTemplateStore(store envStore.EnvironmentTemplateStore) ServiceOption {
	return func(s *Service) {
		s.templateStore = store
	}
}

// WithSpaceStore sets the space store for validation.
func WithSpaceStore(store space.SpaceStore) ServiceOption {
	return func(s *Service) {
		s.spaceStore = store
	}
}

// WithComponentInstanceStore sets the component instance store.
func WithComponentInstanceStore(store componentStore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.componentInstanceStore = store
	}
}

// WithComponentTemplateStore sets the component template store.
func WithComponentTemplateStore(store componentStore.ComponentTemplateStore) ServiceOption {
	return func(s *Service) {
		s.componentTemplateStore = store
	}
}

// WithHookTemplateRegistry sets the lifecycle hook template registry.
func WithHookTemplateRegistry(registry *hooktemplate.Registry) ServiceOption {
	return func(s *Service) {
		s.hookTemplateRegistry = registry
	}
}

// WithDepValidator sets the dependency validator.
func WithDepValidator(validator *depgraph.Validator) ServiceOption {
	return func(s *Service) {
		s.depValidator = validator
	}
}

// WithDBClient sets the database client for transactions.
func WithDBClient(db *mysql.Client) ServiceOption {
	return func(s *Service) {
		if db != nil {
			s.db = db.DB()
		}
	}
}

// WithTaskClient sets the task service client for creating deployment tasks.
func WithTaskClient(client taskpb.TaskServiceClient) ServiceOption {
	return func(s *Service) {
		s.taskClient = client
	}
}

// WithAuditHelper sets the audit helper for recording audit logs.
func WithAuditHelper(h *audithelper.Helper) ServiceOption {
	return func(s *Service) {
		s.auditHelper = h
	}
}

// WithSpaceBcsProjectStore sets the 空间 BCS 项目关联存储。
func WithSpaceBcsProjectStore(store spacebcsproject.Store) ServiceOption {
	return func(s *Service) {
		s.spaceBcsProjectStore = store
	}
}

// Service provides environment business logic.
type Service struct {
	hookTemplateRegistry   *hooktemplate.Registry
	secretCipher           subresource.SecretCipher
	envStore               envStore.EnvironmentStore
	templateStore          envStore.EnvironmentTemplateStore
	spaceStore             space.SpaceStore
	componentInstanceStore componentStore.ComponentInstanceStore
	componentTemplateStore componentStore.ComponentTemplateStore
	depValidator           *depgraph.Validator
	db                     *gorm.DB
	taskClient             taskpb.TaskServiceClient
	auditHelper            *audithelper.Helper
	authorizer             auth.Authorizer
	spaceBcsProjectStore   spacebcsproject.Store
	subResourcePlanner     *subresource.Planner
	// appValidator 经插件校验动态应用配置的流程语义
	appValidator application.ConfigValidator
	// configSetSource 读取配置集，在校验与依赖推导前展开 configSetFile 引用；未注入时含引用的配置报错
	configSetSource configsetref.Source
	// numberingStore 环境编号配置、号段与事务分配存储
	numberingStore envStore.EnvironmentNumberingStore
}

// NewService creates a new environment service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{
		depValidator:         depgraph.NewValidator(), // Initialize default validator
		hookTemplateRegistry: hooktemplate.DefaultRegistry(),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// resolveSpaceBusinessID resolves a space ID to the business ID.
func (s *Service) resolveSpaceBusinessID(ctx context.Context, spaceID string) (string, error) {
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, spaceID)
	if err != nil {
		return "", status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return "", toGRPCError(ErrSpaceNotFound)
	}
	return spaceModel.SpaceID, nil
}

func (s *Service) adjustSpaceComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	if s.spaceStore == nil || spaceID == "" || delta == 0 {
		return nil
	}
	return s.spaceStore.IncrementComponentCountBySpaceID(ctx, spaceID, delta)
}

// toGRPCError converts service errors to gRPC status errors.
func toGRPCError(err error) error {
	if err == nil {
		return nil
	}

	switch err {
	case ErrEnvironmentNotFound, ErrSpaceNotFound, ErrTemplateNotFound:
		return status.Error(codes.NotFound, err.Error())
	case ErrEnvironmentExists:
		return status.Error(codes.AlreadyExists, err.Error())
	case ErrHasComponents,
		ErrCannotUpdateArchived,
		ErrCannotDeleteState,
		ErrCannotSaveCanvasLocked,
		ErrCannotDeployState,
		ErrCannotStopState,
		ErrCannotArchiveState,
		ErrCannotUnarchiveState,
		ErrCannotRebuildState:
		return status.Error(codes.FailedPrecondition, err.Error())
	case ErrNameRequired, ErrSpaceRequired, ErrInvalidName, ErrInvalidID:
		return status.Error(codes.InvalidArgument, err.Error())
	case ErrSpaceMismatch:
		return status.Error(codes.PermissionDenied, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// CreateEnvironment creates a new environment.
func (s *Service) CreateEnvironment(
	ctx context.Context,
	req *pb.CreateEnvironmentRequest,
) (*pb.CreateEnvironmentResponse, error) {
	return s.createEnvironment(ctx, req, nil)
}

func (s *Service) createEnvironment(
	ctx context.Context, req *pb.CreateEnvironmentRequest, origin *templateApply,
) (_ *pb.CreateEnvironmentResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, nil, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, nil, afterSnap)
		}
	}()

	// 1. 参数校验
	if req.Name == "" {
		return nil, toGRPCError(ErrNameRequired)
	}
	if !namePattern.MatchString(req.Name) {
		return nil, toGRPCError(ErrInvalidName)
	}
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}

	// 2. 获取 Space
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	// 使用 Space 的业务 ID
	spaceBusinessID := spaceModel.SpaceID

	// 3. 检查环境名称唯一性
	opts := makeSpaceLevelEnvironmentAuditOptions(
		spaceBusinessID,
		audithelper.ActionCreate,
		&model.Environment{Name: req.Name},
	)
	auditOpts = &opts

	exists, err := s.envStore.Exists(ctx, spaceBusinessID, req.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check environment existence: %v", err)
	}
	if exists {
		return nil, toGRPCError(ErrEnvironmentExists)
	}

	// 4. 解析 BCS 项目引用。校验放在落库之前，引用非法时环境不落库。
	bcsProjectCode, err := s.resolveBcsProjectCode(ctx, spaceBusinessID, req.GetBcsProject())
	if err != nil {
		return nil, err
	}

	// 4.1 校验环境编号申请声明（若声明了 numbering，校验空间开关与上限；此时不消耗号段）。
	requestedNumberCount, err := s.resolveRequestedNumberCount(ctx, spaceBusinessID, req.GetNumbering())
	if err != nil {
		return nil, err
	}

	// 5. 创建环境模型（使用 Space 的业务 ID）
	operator := auth.GetOperator(ctx)
	env := &model.Environment{
		EnvironmentID:        idgen.EnvironmentID(),
		SpaceID:              spaceBusinessID,
		Name:                 req.Name,
		DisplayName:          req.DisplayName,
		Description:          req.Description,
		Type:                 "blank",
		Status:               model.StatusUndeployed,
		Labels:               req.Labels,
		BcsProjectCode:       bcsProjectCode,
		RequestedNumberCount: requestedNumberCount,
	}
	if origin != nil {
		env.Type = "template"
		env.TemplateID = origin.template.TemplateID
		env.TemplateVersion = origin.template.Version
		env.Annotations = origin.annotations
	}
	env.CreatedBy = operator
	env.UpdatedBy = operator

	if req.Config != nil {
		env.Config = EnvironmentConfigFromProto(req.Config)
	}

	// Update audit opts with full env info
	updated := makeSpaceLevelEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionCreate, env)
	auditOpts = &updated

	// 6. 调用 Store.Create
	if err := s.envStore.Create(ctx, env); err != nil {
		if errors.Is(err, envStore.ErrDuplicateEnvironmentName) {
			return nil, toGRPCError(ErrEnvironmentExists)
		}
		return nil, status.Errorf(codes.Internal, "failed to create environment: %v", err)
	}

	// 7. 更新 Space 的环境计数（使用业务 ID）
	if s.spaceStore != nil {
		if err := s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, spaceModel.SpaceID, 1); err != nil && origin != nil {
			return nil, status.Errorf(codes.Internal, "failed to update environment count: %s", redact.SafeErrorMessage(err))
		}
	}

	afterSnap = environmentAuditMetadataSnapshot(env)
	pbEnv := EnvironmentToProto(env)
	pbEnv.Numbering = buildEnvironmentNumberingProto(env, nil)
	return &pb.CreateEnvironmentResponse{
		Environment: pbEnv,
	}, nil
}

// GetEnvironment retrieves an environment.
// GetEnvironment returns a single environment by ID.
func (s *Service) GetEnvironment(
	ctx context.Context,
	req *pb.GetEnvironmentRequest,
) (*pb.GetEnvironmentResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 获取 Space 的业务 ID
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	// 按业务 ID 查询环境
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}

	// 验证环境属于请求的空间（使用业务 ID 比较）
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	// 当环境处于中间状态（deploying/stopping）时，主动检查 active tasks 状态并同步更新。
	// 这解决了 FastFlow 在某些步骤失败后 workflow 状态可能仍为 "running" 的问题，
	// 避免环境状态永久停留在部署中（尤其是用户刷新页面后前端轮询停止的情况）。
	if isDeployingStatus(env.Status) && s.taskClient != nil && len(env.ActiveTasks) > 0 {
		env, err = s.reconcileDeployingStatus(ctx, env)
		if err != nil {
			return nil, err
		}
		if env == nil {
			return nil, toGRPCError(ErrEnvironmentNotFound)
		}
	}

	pbEnv := EnvironmentToProto(env)
	if err := s.attachEnvironmentNumbering(ctx, env, pbEnv); err != nil {
		return nil, err
	}

	// 获取组件实例列表（用于实时统计 + 可选的组件快照）
	instances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list components: %v", err)
	}

	// 实时计算统计信息
	pbEnv.Statistics = computeStatisticsFromInstances(instances)

	// 按需填充组件快照
	if req.IncludeComponents {
		pbComponents := make([]*pb.EnvironmentComponent, len(instances))
		for i, inst := range instances {
			pbComponents[i] = componentInstanceToEnvironmentComponent(inst)
		}
		pbEnv.Components = pbComponents
	}

	return &pb.GetEnvironmentResponse{
		Environment: pbEnv,
	}, nil
}

// isDeployingStatus reports whether the environment is in a transitional deploying/stopping state
// that might benefit from active task status reconciliation.
func isDeployingStatus(envStatus string) bool {
	return envStatus == model.StatusDeploying || envStatus == model.StatusStopping
}

// UpdateEnvironment updates an environment.
// UpdateEnvironment updates mutable fields of an environment.
func (s *Service) UpdateEnvironment(
	ctx context.Context,
	req *pb.UpdateEnvironmentRequest,
) (_ *pb.UpdateEnvironmentResponse, retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap, afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, afterSnap)
		}
	}()

	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 获取 Space 的业务 ID
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	// 1. 获取现有环境
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}

	// 验证环境属于请求的空间（使用业务 ID 比较）
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	opts := makeEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionUpdate, env)
	auditOpts = &opts

	// 2. 检查状态约束：已归档环境不能更新
	if !env.CanUpdate() {
		beforeSnap = environmentAuditSnapshot(env)
		return nil, toGRPCError(ErrCannotUpdateArchived)
	}

	beforeModel := *env
	beforeSnap = environmentAuditSnapshot(&beforeModel)

	// 3. 更新非空字段
	if req.DisplayName != "" {
		env.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		env.Description = req.Description
	}
	if req.Labels != nil {
		env.Labels = req.Labels
	}
	if req.Annotations != nil {
		env.Annotations = req.Annotations
	}
	if req.Config != nil {
		env.Config = EnvironmentConfigFromProto(req.Config)
	}
	env.UpdatedBy = auth.GetOperator(ctx)

	// 4. 调用 Store.Update
	if err := s.envStore.Update(ctx, env); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update environment: %v", err)
	}

	afterSnap = environmentAuditSnapshot(env)
	return &pb.UpdateEnvironmentResponse{
		Environment: EnvironmentToProto(env),
	}, nil
}

// DeleteEnvironment deletes an environment.
func (s *Service) DeleteEnvironment(ctx context.Context, req *pb.DeleteEnvironmentRequest) (retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, nil)
		}
	}()

	if req.SpaceId == "" {
		return toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 获取 Space（需要数据库 ID 来更新计数）
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return toGRPCError(ErrSpaceNotFound)
	}

	spaceBusinessID := spaceModel.SpaceID

	// 1. 获取环境
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return toGRPCError(ErrEnvironmentNotFound)
	}

	// 验证环境属于请求的空间（使用业务 ID 比较）
	opts := makeSpaceLevelEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionDelete, env)
	auditOpts = &opts
	beforeSnap = environmentAuditSnapshot(env)

	if env.SpaceID != spaceBusinessID {
		return toGRPCError(ErrSpaceMismatch)
	}

	// 2. 获取组件数量（用于状态与依赖校验）
	var count int64
	if s.componentInstanceStore != nil {
		var countErr error
		count, countErr = s.componentInstanceStore.CountByEnvironment(ctx, env.ID)
		if countErr != nil {
			return status.Errorf(codes.Internal, "failed to count components: %v", countErr)
		}
	}

	// 3. 检查状态约束 (force=false)：状态须满足 CanDelete()；若有组件实例则单独返回 ErrHasComponents
	if !req.Force {
		if !env.CanDelete() {
			return toGRPCError(ErrCannotDeleteState)
		}
		if count > 0 {
			return toGRPCError(ErrHasComponents)
		}
	}

	// 4. 调用 Store.Delete
	if err := s.envStore.Delete(ctx, env.ID); err != nil {
		return status.Errorf(codes.Internal, "failed to delete environment: %v", err)
	}

	releaseReason := "delete_environment"
	if req.Force {
		releaseReason = "force_delete_environment"
	}
	s.releaseEnvironmentNumbering(ctx, env.SpaceID, env.EnvironmentID, auth.GetOperator(ctx), releaseReason)

	// 5. 更新 Space 的环境计数（使用业务 ID）
	if s.spaceStore != nil {
		_ = s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, req.SpaceId, -1)
	}

	return nil
}

// ListEnvironments lists environments in a space.
// ListEnvironments lists environments in a space.
func (s *Service) ListEnvironments(
	ctx context.Context,
	req *pb.ListEnvironmentsRequest,
) (*pb.ListEnvironmentsResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}

	// 获取 Space 的业务 ID
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	// 构建 ListOptions
	opts := &envStore.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 应用过滤条件
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Type != "" {
		opts.Filters["type"] = req.Type
	}
	if req.Keyword != "" {
		opts.Filters["name"] = req.Keyword
	}

	// 排序
	if req.SortBy != "" {
		direction := "desc"
		if req.SortOrder == "asc" {
			direction = "asc"
		}
		opts.OrderBy = req.SortBy + " " + direction
	}

	// 调用 Store.ListBySpace（使用业务 ID）
	envs, total, err := s.envStore.ListBySpace(ctx, spaceBusinessID, opts)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list environments: %v", err)
	}

	// 转换为 Proto，并按组件实例实时覆盖 statistics（与 GetEnvironment 一致）。
	protoEnvs := make([]*pb.Environment, len(envs))
	for i, env := range envs {
		pbEnv := EnvironmentToProto(env)
		if s.componentInstanceStore != nil {
			instances, _, listErr := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
				Page:     1,
				PageSize: 10000,
			})
			if listErr != nil {
				return nil, status.Errorf(codes.Internal, "failed to list components: %v", listErr)
			}
			pbEnv.Statistics = computeStatisticsFromInstances(instances)
		}
		protoEnvs[i] = pbEnv
	}

	if err := s.attachEnvironmentNumberingBatch(ctx, envs, protoEnvs); err != nil {
		return nil, err
	}

	return &pb.ListEnvironmentsResponse{
		Environments: protoEnvs,
		Total:        int32(total),
		Page:         int32(opts.Page),
		PageSize:     int32(opts.PageSize),
	}, nil
}

// ==================== 以下为其他方法的 stub 实现 ====================

// ArchiveEnvironment archives an environment.
// Only stopped environments can be archived.
func (s *Service) ArchiveEnvironment(ctx context.Context, req *pb.ArchiveEnvironmentRequest) (retErr error) {
	var auditOpts *audithelper.RecordOptions
	var beforeSnap, afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, nil)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, afterSnap)
		}
	}()

	// 1. 参数校验
	if req.SpaceId == "" {
		return toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 2. 获取 Space 的业务 ID
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return err
	}

	// 3. 获取环境
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return toGRPCError(ErrEnvironmentNotFound)
	}

	// 验证环境属于请求的空间
	if env.SpaceID != spaceBusinessID {
		return toGRPCError(ErrSpaceMismatch)
	}

	opts := makeEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionArchive, env)
	auditOpts = &opts
	beforeSnap = environmentAuditSnapshot(env)

	// 4. 检查状态约束：只有 stopped 状态才能归档
	if !env.CanArchive() {
		return toGRPCError(ErrCannotArchiveState)
	}

	// 5. 更新状态为 archived 并记录归档信息
	now := time.Now()
	userID := auth.GetOperator(ctx)
	archived := *env
	env = &archived
	env.Status = model.StatusArchived
	env.ArchivedAt = &now
	env.ArchivedBy = userID

	updated, err := s.envStore.UpdateArchiveStatus(ctx, env, model.StatusStopped)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to archive environment: %v", err)
	}
	if !updated {
		return toGRPCError(ErrCannotArchiveState)
	}

	afterSnap = environmentAuditSnapshot(env)
	return nil
}

// CloneEnvironment clones an existing environment.
func (s *Service) CloneEnvironment(
	ctx context.Context,
	req *pb.CloneEnvironmentRequest,
) (*pb.CreateEnvironmentResponse, error) {
	return &pb.CreateEnvironmentResponse{}, nil
}

// PreviewDeploy returns a preview of pending changes that will be deployed.
func (s *Service) PreviewDeploy(ctx context.Context, req *pb.PreviewDeployRequest) (*pb.PreviewDeployResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// Verify space and environment exist
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	// Get pending changes from database
	pendingInstances, err := s.componentInstanceStore.ListPendingChangesByEnvironment(ctx, env.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list pending changes: %v", err)
	}

	// 展开配置集引用：草稿取最新版本（本次发布将使用的版本），生效配置按 configset_refs。
	// 配置差异仍对比原始配置，配置集文件的版本变化单独列出。
	expandedPending, pendingRefs, err := s.expandInstances(ctx, pendingInstances)
	if err != nil {
		return nil, err
	}
	envHasNumbering := env.RequestedNumberCount != nil && *env.RequestedNumberCount > 0
	if err := validateInstancesEnvNumbering(expandedPending, envHasNumbering); err != nil {
		return nil, err
	}
	hasEffectiveChanges := false
	for _, inst := range pendingInstances {
		if inst != nil && (inst.PendingChangeType == model.PendingChangeTypeAdd ||
			inst.PendingChangeType == model.PendingChangeTypeConfigUpdate) {
			hasEffectiveChanges = true
			break
		}
	}
	previewNumbering, err := s.previewEnvironmentNumbering(ctx, env, hasEffectiveChanges)
	if err != nil {
		return nil, err
	}

	var renderData map[string]any
	if s.subResourcePlanner != nil {
		allInstances, _, listErr := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
			Page: 1, PageSize: 10000,
		})
		if listErr != nil {
			return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", listErr)
		}
		if allInstances, _, err = s.expandInstances(ctx, allInstances); err != nil {
			return nil, err
		}
		renderData = persistedRenderData(allInstances)
		s.mergeReferenceSourcesIntoRenderData(ctx, allInstances, renderData)
	}

	// Build change preview list
	changes := make([]*pb.ComponentChangePreview, 0, len(pendingInstances))
	for i, inst := range pendingInstances {
		change := &pb.ComponentChangePreview{
			ComponentId: inst.ComponentID,
			Name:        inst.Name,
			DisplayName: inst.DisplayName,
			Category:    inst.Category,
		}

		// Compute config diff for config updates
		if inst.PendingChangeType == model.PendingChangeTypeConfigUpdate {
			change.Diff = computeConfigDiff(inst.InputConfig, inst.DesiredConfig)
		}
		change.ComponentType = inst.ComponentType
		change.PendingChangeType = string(inst.PendingChangeType)
		change.ConfigSetChanges = configSetChangesPreview(inst, pendingRefs[inst.ComponentID])
		s.previewSubResourcePlan(ctx, expandedPending[i], renderData, change)

		changes = append(changes, change)
	}

	order, err := s.previewDeployOrder(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	return &pb.PreviewDeployResponse{
		Changes:     changes,
		DeployOrder: order,
		Numbering:   previewNumbering,
	}, nil
}

// DeployEnvironment deploys the environment by creating task(s) via the task service.
// It creates up to two tasks:
//  1. A delete task for all component instances marked for removal (parallel execution).
//  2. A DAG task for all other instances (add, config_update, unchanged) respecting dependencies.
//
// The delete task is started immediately; the DAG task is created but not started
// (to be triggered after the delete task completes).
// Both task IDs are stored in env.ActiveTaskIDs for tracking.
func (s *Service) DeployEnvironment(
	ctx context.Context,
	req *pb.DeployEnvironmentRequest,
) (_ *pb.DeployEnvironmentResponse, retErr error) {
	if len(req.GetOrderedSteps()) > 0 {
		return s.deployOrdered(ctx, req)
	}
	var auditOpts *audithelper.RecordOptions
	var beforeSnap, afterSnap any

	defer func() {
		if auditOpts == nil {
			return
		}
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, *auditOpts, retErr, beforeSnap, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, *auditOpts, beforeSnap, afterSnap)
		}
	}()

	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 1. Verify space and environment exist
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	opts := makeEnvironmentAuditOptions(env.SpaceID, audithelper.ActionDeploy, env)
	auditOpts = &opts
	beforeSnap = environmentAuditSnapshot(env)

	if isDeployingStatus(env.Status) || len(env.ActiveTasks) > 0 {
		return nil, toGRPCError(ErrCannotDeployState)
	}

	// 2. Get ALL component instances in the environment (not just pending)
	allInstances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", err)
	}

	// 2b. 清理无效的待删除实例：
	// InputConfig 和 OutputValues 均为空，说明资源未实际部署到外部系统，无需下发 delete 任务。
	filteredInstances := make([]*model.ComponentInstance, 0, len(allInstances))
	for _, inst := range allInstances {
		if !s.shouldPrunePendingRemove(ctx, inst) {
			filteredInstances = append(filteredInstances, inst)
			continue
		}
		if err := s.componentInstanceStore.Delete(ctx, inst.ID); err != nil {
			return nil, status.Errorf(
				codes.Internal,
				"failed to prune stale pending-remove component %s: %v",
				inst.ComponentID,
				err,
			)
		}
		if err := s.adjustSpaceComponentCountBySpaceID(ctx, env.SpaceID, -1); err != nil {
			return nil, status.Errorf(
				codes.Internal,
				"failed to update space component count after pruning %s: %v",
				inst.ComponentID,
				err,
			)
		}
	}
	allInstances = filteredInstances

	// 2c. Validate readiness of all space-scoped dependencies before deploying.
	// Environment publish must not be silently blocked by a stale/unready shared dependency.
	if err := s.validateSpaceScopedDependenciesReady(ctx, allInstances); err != nil {
		return nil, err
	}
	if err := s.validateReferenceSourcesReady(ctx, allInstances); err != nil {
		return nil, err
	}

	// If no instances, just update status and return (nothing to deploy)
	if len(allInstances) == 0 {
		if err := s.acquireEnvironmentTask(ctx, env, model.StatusRunning, model.ActiveTask{
			CountDeployment: true,
		}); err != nil {
			return nil, err
		}
		afterSnap = environmentAuditSnapshot(env)
		return &pb.DeployEnvironmentResponse{
			Environment: EnvironmentToProto(env),
		}, nil
	}

	// 3. Group instances: delete vs. DAG (add + config_update + unchanged)
	groups := groupInstancesForDeploy(allInstances)
	expandedDAG, _, err := s.expandInstances(ctx, groups.dagInstances)
	if err != nil {
		return nil, err
	}
	envHasNumbering := env.RequestedNumberCount != nil && *env.RequestedNumberCount > 0
	if err := validateInstancesEnvNumbering(expandedDAG, envHasNumbering); err != nil {
		return nil, err
	}
	if err := envdag.FromInstances(expandedDAG).Validate(); err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}

	// 3b. 首次有效发布（包含新增或配置更新）前，在独立事务内分配环境编号。
	// 已绑定环境直接复用原编号；若后续创建任务或部署失败，保留已提交绑定供重试复用，直到环境删除时释放。
	allocatedBinding, err := s.ensureEnvironmentNumberingAllocated(ctx, env, groups, auth.GetOperator(ctx))
	if err != nil {
		return nil, err
	}

	// Task variables shared across both tasks
	baseTaskVars := s.environmentTaskVars(ctx, env)

	var deleteTaskID string
	var dagTaskID string
	var activeTasks model.ActiveTaskSlice

	// 4. Create DAG task for all non-delete instances (including unchanged).
	// When delete is also needed, create DAG first so delete task can carry the follow-up sync task ID.
	if len(groups.dagInstances) > 0 {
		dagSteps := buildDAGTaskSteps(groups.dagInstances)
		taskName := fmt.Sprintf("deploy-%s-dag", env.EnvironmentID)
		dagTaskVars := withEnvironmentTaskMeta(baseTaskVars, model.TaskTypeSync, model.StatusDeploying)

		dagTaskID, err = createTaskViaClient(ctx, s.taskClient,
			taskName,
			fmt.Sprintf("Deploy %d component(s) in environment %s", len(groups.dagInstances), env.Name),
			"component_instance",
			dagSteps,
			dagTaskVars,
		)
		if err != nil {
			auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, "", deleteTaskID)
			return nil, status.Errorf(
				codes.Internal,
				"failed to create DAG task: %s",
				redact.SafeErrorMessage(err),
			)
		}
		if len(groups.deleteInstances) == 0 {
			activeTasks = append(activeTasks, model.ActiveTask{
				TaskID:   dagTaskID,
				TaskType: model.TaskTypeSync,
			})
		}
	}

	// 5. Create delete task (if there are instances to delete). Only the started delete task
	// is marked active; follow-up sync is encoded in task vars and activated by the callback.
	if len(groups.deleteInstances) > 0 {
		deleteSteps := buildDeleteTaskSteps(groups.deleteInstances, allInstances)
		taskName := fmt.Sprintf("deploy-%s-delete", env.EnvironmentID)
		deleteTaskVars := withEnvironmentTaskMeta(baseTaskVars, model.TaskTypeDelete, model.StatusDeploying)
		if dagTaskID != "" {
			deleteTaskVars["next_sync_task_id"] = dagTaskID
		}

		deleteTaskID, err = createTaskViaClient(ctx, s.taskClient,
			taskName,
			fmt.Sprintf("Delete %d component(s) from environment %s", len(groups.deleteInstances), env.Name),
			"component_instance",
			deleteSteps,
			deleteTaskVars,
		)
		if err != nil {
			auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, dagTaskID, "")
			s.discardInitEnvironmentTask(ctx, dagTaskID)
			applog.FromContext(ctx).Error(
				"failed to create delete task after sync task",
				zap.String("environment_id", env.EnvironmentID),
				zap.String("sync_task_id", dagTaskID),
				zap.String("error", redact.SafeErrorMessage(err)),
			)
			return nil, status.Errorf(
				codes.Internal,
				"failed to create delete task (syncTaskId=%s): %s",
				dagTaskID,
				redact.SafeErrorMessage(err),
			)
		}
		activeTasks = append(activeTasks, model.ActiveTask{
			TaskID:   deleteTaskID,
			TaskType: model.TaskTypeDelete,
		})
	}

	// Update labels with final task IDs
	auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, dagTaskID, deleteTaskID)

	// 6. 先落库环境状态，再启动任务，避免快速结束的 delete workflow 读到旧的 ActiveTasks/status。
	if len(activeTasks) != 1 {
		return nil, status.Error(codes.Internal, "没有可启动的部署任务")
	}
	startTask := activeTasks[0]
	startTask.CountDeployment = true
	startTask.FallbackStatus = model.StatusFailed
	if err := s.acquireEnvironmentTask(ctx, env, model.StatusDeploying, startTask); err != nil {
		if deleteTaskID != "" && status.Code(err) == codes.FailedPrecondition {
			s.discardInitEnvironmentTask(ctx, dagTaskID)
		}
		return nil, err
	}
	if err := s.startEnvironmentTask(ctx, env, startTask.TaskID, model.StatusFailed); err != nil {
		auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, dagTaskID, deleteTaskID)
		if deleteTaskID != "" && status.Code(err) == codes.Internal {
			s.discardInitEnvironmentTask(ctx, dagTaskID)
		}
		applog.FromContext(ctx).Error(
			"failed to start deployment task after task creation",
			zap.String("environment_id", env.EnvironmentID),
			zap.String("sync_task_id", dagTaskID),
			zap.String("delete_task_id", deleteTaskID),
			zap.String("error", redact.SafeErrorMessage(err)),
		)
		return nil, status.Errorf(
			status.Code(err),
			"failed to prepare and start deployment task (syncTaskId=%s): %s",
			dagTaskID,
			status.Convert(err).Message(),
		)
	}

	// 7. Return response
	afterSnap = environmentAuditSnapshot(env)
	pbEnv := EnvironmentToProto(env)
	pbEnv.Numbering = buildEnvironmentNumberingProto(env, allocatedBinding)
	return &pb.DeployEnvironmentResponse{
		TaskId:       dagTaskID,
		DeleteTaskId: deleteTaskID,
		Environment:  pbEnv,
	}, nil
}

// shouldPrunePendingRemoveInstance reports whether a pending-remove instance should be
// directly deleted from DB before creating deploy tasks.
func shouldPrunePendingRemoveInstance(inst *model.ComponentInstance) bool {
	if inst == nil || !inst.IsPendingRemove() {
		return false
	}

	// Imported instances are external resources; deploy delete should not call plugin.
	// However, if the instance has beforeDelete or afterDelete hooks, it must go through
	// the full task chain (with a noop host-delete step) so the hooks can execute.
	if strings.EqualFold(inst.InstanceType, model.InstanceTypeImported) {
		for _, h := range inst.GetInputHooks() {
			if h.HookEvent == model.HookEventBeforeDelete || h.HookEvent == model.HookEventAfterDelete {
				return false
			}
		}
		return true
	}

	// InputConfig is written only after a successful deploy; OutputValues is written only after
	// a successful plugin execution. Both being empty means no external resource was ever
	// created, so there is nothing to delete regardless of the current status (undeployed,
	// failed, etc.).
	return len(inst.InputConfig) == 0 && len(inst.OutputValues) == 0
}

// DeprecateTemplate marks an environment template as deprecated.
func (s *Service) DeprecateTemplate(
	ctx context.Context,
	req *pb.DeprecateTemplateRequest,
) error {
	return nil
}

// DestroyEnvironment is implemented in destroy.go.

// GetEnvironmentStatistics returns aggregate statistics for environments.
func (s *Service) GetEnvironmentStatistics(
	ctx context.Context,
	req *pb.GetEnvironmentStatisticsRequest,
) (*pb.GetEnvironmentStatisticsResponse, error) {
	return &pb.GetEnvironmentStatisticsResponse{}, nil
}

// GetEnvironmentTopology returns the component topology of an environment.
func (s *Service) GetEnvironmentTopology(
	ctx context.Context,
	req *pb.GetEnvironmentTopologyRequest,
) (*pb.GetEnvironmentTopologyResponse, error) {
	return &pb.GetEnvironmentTopologyResponse{}, nil
}

// ListEnvironmentComponents lists components in an environment.
func (s *Service) ListEnvironmentComponents(
	ctx context.Context,
	req *pb.ListEnvironmentComponentsRequest,
) (*pb.ListEnvironmentComponentsResponse, error) {
	return &pb.ListEnvironmentComponentsResponse{}, nil
}

// PublishTemplate publishes an environment template.
func (s *Service) PublishTemplate(ctx context.Context, req *pb.PublishTemplateRequest) error {
	return nil
}

// RestartEnvironment rebuilds an environment by first deleting all runtime resources
// and then re-deploying all components.
// It creates two tasks: a rebuild_delete task (started immediately) and a sync task
// (triggered by callback after delete completes).
// RestartEnvironment rebuilds an environment from scratch.
func (s *Service) RestartEnvironment(
	ctx context.Context,
	req *pb.RestartEnvironmentRequest,
) (*pb.RestartEnvironmentResponse, error) {
	// 1. Validate request
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 2. Verify space and environment exist
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	// 3. Check state constraint
	if !env.CanRebuild() || len(env.ActiveTasks) > 0 {
		return nil, toGRPCError(ErrCannotRebuildState)
	}

	// 4. Get all component instances in the environment
	allInstances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", err)
	}

	if len(allInstances) == 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "no component instances to rebuild")
	}

	// 5. Mark all instances for removal (so delete task cleans runtime resources)
	userID := auth.GetOperator(ctx)
	for _, inst := range allInstances {
		if inst.IsPendingRemove() {
			continue
		}
		if err := s.componentInstanceStore.MarkForRemoval(ctx, inst.ID, userID); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to mark component %s for removal: %v", inst.ComponentID, err)
		}
	}

	// 6. Build task steps
	// Filter out instances that have no deployed resources to avoid sending delete with empty config.
	var instancesToDelete []*model.ComponentInstance
	for _, inst := range allInstances {
		if s.shouldPrunePendingRemove(ctx, inst) {
			continue
		}
		instancesToDelete = append(instancesToDelete, inst)
	}
	deleteSteps := buildDeleteTaskSteps(instancesToDelete, allInstances)
	dagSteps := buildDAGTaskSteps(allInstances)

	baseTaskVars := s.environmentTaskVars(ctx, env)

	// 7. Create sync task first so rebuild_delete can carry the follow-up sync task ID.
	syncTaskName := fmt.Sprintf("rebuild-%s-dag", env.EnvironmentID)
	syncTaskVars := withEnvironmentTaskMeta(baseTaskVars, model.TaskTypeSync, model.StatusDeploying)
	syncTaskID, err := createTaskViaClient(ctx, s.taskClient,
		syncTaskName,
		fmt.Sprintf("Rebuild environment %s: deploy %d component(s)", env.Name, len(allInstances)),
		"component_instance",
		dagSteps,
		syncTaskVars,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create rebuild sync task: %v", err)
	}

	// 8. Create rebuild_delete task
	deleteTaskName := fmt.Sprintf("rebuild-%s-delete", env.EnvironmentID)
	deleteTaskVars := withEnvironmentTaskMeta(baseTaskVars, model.TaskTypeRebuildDelete, model.StatusDeploying)
	deleteTaskVars["next_sync_task_id"] = syncTaskID
	deleteTaskID, err := createTaskViaClient(ctx, s.taskClient,
		deleteTaskName,
		fmt.Sprintf("Rebuild environment %s: delete %d component(s)", env.Name, len(instancesToDelete)),
		"component_instance",
		deleteSteps,
		deleteTaskVars,
	)
	if err != nil {
		s.discardInitEnvironmentTask(ctx, syncTaskID)
		return nil, status.Errorf(codes.Internal, "failed to create rebuild delete task: %v", err)
	}

	// 9. 先更新环境任务元数据，再启动 delete task，避免回调抢跑读到旧状态。
	if err := s.acquireEnvironmentTask(ctx, env, model.StatusDeploying, model.ActiveTask{
		TaskID: deleteTaskID, TaskType: model.TaskTypeRebuildDelete,
		CountDeployment: true, FallbackStatus: model.StatusFailed,
	}); err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			s.discardInitEnvironmentTask(ctx, syncTaskID)
		}
		return nil, err
	}
	if err := s.startEnvironmentTask(ctx, env, deleteTaskID, model.StatusFailed); err != nil {
		if status.Code(err) == codes.Internal {
			s.discardInitEnvironmentTask(ctx, syncTaskID)
		}
		return nil, err
	}

	return &pb.RestartEnvironmentResponse{
		TaskId:      deleteTaskID,
		Environment: EnvironmentToProto(env),
	}, nil
}

// StopEnvironment stops a running environment by marking all component instances for removal
// and creating a delete task to remove them.
// StopEnvironment stops a running environment by removing runtime resources.
func (s *Service) StopEnvironment(
	ctx context.Context,
	req *pb.StopEnvironmentRequest,
) (*pb.StopEnvironmentResponse, error) {
	// 1. Validate request
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 2. Verify space and environment exist
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	// 3. Check state constraint
	if !env.CanStop() || len(env.ActiveTasks) > 0 {
		return nil, toGRPCError(ErrCannotStopState)
	}

	// 4. Get all component instances in the environment
	allInstances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", err)
	}

	// 5. If no instances, just update status to undeployed and return
	if len(allInstances) == 0 {
		if err := s.acquireEnvironmentTask(ctx, env, model.StatusUndeployed, model.ActiveTask{}); err != nil {
			return nil, err
		}
		return &pb.StopEnvironmentResponse{
			Environment: EnvironmentToProto(env),
		}, nil
	}

	// 6. Mark all instances for removal
	userID := auth.GetOperator(ctx)
	for _, inst := range allInstances {
		if inst.IsPendingRemove() {
			continue
		}
		if err := s.componentInstanceStore.MarkForRemoval(ctx, inst.ID, userID); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to mark component %s for removal: %v", inst.ComponentID, err)
		}
	}

	// 7. Build delete task steps
	// Filter out instances that have no deployed resources to avoid sending delete with empty config.
	var instancesToDelete []*model.ComponentInstance
	for _, inst := range allInstances {
		if s.shouldPrunePendingRemove(ctx, inst) {
			continue
		}
		instancesToDelete = append(instancesToDelete, inst)
	}
	deleteSteps := buildDeleteTaskSteps(instancesToDelete, allInstances)
	taskVars := withEnvironmentTaskMeta(
		s.environmentTaskVars(ctx, env),
		model.TaskTypeDelete,
		model.StatusStopping,
	)

	taskName := fmt.Sprintf("stop-%s-delete", env.EnvironmentID)
	deleteTaskID, err := createTaskViaClient(ctx, s.taskClient,
		taskName,
		fmt.Sprintf("Stop environment %s: delete %d component(s)", env.Name, len(instancesToDelete)),
		"component_instance",
		deleteSteps,
		taskVars,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create delete task: %v", err)
	}

	// 8. 先更新环境任务元数据，再启动 delete task，避免 stop 回调读到旧状态。
	previousStatus := env.Status
	if err := s.acquireEnvironmentTask(ctx, env, model.StatusStopping, model.ActiveTask{
		TaskID: deleteTaskID, TaskType: model.TaskTypeDelete,
	}); err != nil {
		return nil, err
	}
	if err := s.startEnvironmentTask(ctx, env, deleteTaskID, previousStatus); err != nil {
		return nil, err
	}

	return &pb.StopEnvironmentResponse{
		TaskId:      deleteTaskID,
		Environment: EnvironmentToProto(env),
	}, nil
}

// SyncEnvironmentStatus synchronizes environment status from task execution state.
func (s *Service) SyncEnvironmentStatus(
	ctx context.Context,
	req *pb.SyncEnvironmentStatusRequest,
) (*pb.SyncEnvironmentStatusResponse, error) {
	return &pb.SyncEnvironmentStatusResponse{}, nil
}

// UnarchiveEnvironment restores an archived environment.
// Only archived environments can be unarchived.
func (s *Service) UnarchiveEnvironment(ctx context.Context, req *pb.UnarchiveEnvironmentRequest) error {
	// 1. 参数校验
	if req.SpaceId == "" {
		return toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 2. 获取 Space 的业务 ID
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return err
	}

	// 3. 获取环境
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return toGRPCError(ErrEnvironmentNotFound)
	}

	// 验证环境属于请求的空间
	if env.SpaceID != spaceBusinessID {
		return toGRPCError(ErrSpaceMismatch)
	}

	// 4. 检查状态约束：只有 archived 状态才能恢复
	if !env.IsArchived() {
		return toGRPCError(ErrCannotUnarchiveState)
	}

	// 5. 更新状态为 stopped 并清除归档信息
	restored := *env
	env = &restored
	env.Status = model.StatusStopped
	env.ArchivedAt = nil
	env.ArchivedBy = ""

	updated, err := s.envStore.UpdateArchiveStatus(ctx, env, model.StatusArchived)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to unarchive environment: %v", err)
	}
	if !updated {
		return toGRPCError(ErrCannotUnarchiveState)
	}

	return nil
}

// ExportEnvironment exports an environment as declarative YAML manifest.
// ExportEnvironment exports an environment as declarative YAML manifest.
func (s *Service) ExportEnvironment(
	ctx context.Context,
	req *pb.ExportEnvironmentRequest,
) (*pb.ExportEnvironmentResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is nil")
	}
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}
	version, err := resolveManifestVersion(req.GetManifestVersion())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	instances, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list component instances: %v", err)
	}

	templateByID := make(map[string]*model.ComponentTemplate)
	for _, instance := range instances {
		if instance == nil || instance.IsPendingRemove() {
			continue
		}
		if _, exists := templateByID[instance.TemplateID]; exists {
			continue
		}
		template, templateErr := s.componentTemplateStore.GetByTemplateID(ctx, instance.TemplateID)
		if templateErr != nil {
			return nil, status.Errorf(codes.Internal, "failed to resolve component template: %v", templateErr)
		}
		if template == nil {
			return nil, status.Errorf(codes.FailedPrecondition, "component template %s not found", instance.TemplateID)
		}
		templateByID[instance.TemplateID] = template
	}
	manifest, err := buildApplyExportManifest(env, instances, templateByID, version)
	if errors.Is(err, errManifestLayerUndeclared) {
		return nil, status.Errorf(codes.FailedPrecondition, "%v; export with manifestVersion=%s instead",
			err, manifestVersion1)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to build manifest: %v", err)
	}
	yamlText, err := MarshalApplyManifest(manifest)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to marshal manifest: %v", err)
	}
	return &pb.ExportEnvironmentResponse{YamlContent: yamlText}, nil
}

// ListLifecycleHookTemplates returns registered hook templates for a component type and optional hook event.
func (s *Service) ListLifecycleHookTemplates(
	ctx context.Context,
	req *pb.ListLifecycleHookTemplatesRequest,
) (*pb.ListLifecycleHookTemplatesResponse, error) {
	if req.GetSpaceId() == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if strings.TrimSpace(req.GetComponentType()) == "" {
		return nil, status.Errorf(codes.InvalidArgument, "componentType is required")
	}
	if _, err := s.resolveSpaceBusinessID(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	templates := s.hookTemplateRegistry.ListForComponent(req.GetComponentType(), req.GetHookEvent())
	out := make([]*pb.LifecycleHookTemplateItem, 0, len(templates))
	for _, tpl := range templates {
		inSt, err := mapToProtoStruct(hookTemplateInputToIface(tpl.InputSchema))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "hook template %s input_schema: %v", tpl.Name, err)
		}
		defSt, err := mapToProtoStruct(hookTemplateInputToIface(tpl.DefaultBindings))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "hook template %s default_bindings: %v", tpl.Name, err)
		}
		out = append(out, &pb.LifecycleHookTemplateItem{
			Name:                tpl.Name,
			DisplayName:         tpl.DisplayName,
			ComponentType:       tpl.ComponentType,
			SupportedEvents:     append([]string(nil), tpl.SupportedEvents...),
			Implementation:      tpl.Implementation,
			InputSchema:         inSt,
			DefaultBindings:     defSt,
			AllowUserEditFields: append([]string(nil), tpl.AllowUserEditFields...),
			Version:             tpl.Version,
		})
	}
	return &pb.ListLifecycleHookTemplatesResponse{Templates: out}, nil
}

func hookTemplateInputToIface(m map[string]any) map[string]interface{} {
	if len(m) == 0 {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// ==================== 画布保存 ====================

// SaveCanvas saves canvas changes as drafts (pending changes).
// This method computes the diff between submitted components and existing ones,
// validates the dependency graph, and saves changes to desired_config instead of input_config.
// Changes will only be applied to input_config when DeployEnvironment is called.
func (s *Service) SaveCanvas(ctx context.Context, req *pb.SaveCanvasRequest) (*pb.SaveCanvasResponse, error) {
	// 1. Validate request
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.EnvironmentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 2. Verify space and environment exist
	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceBusinessID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	// 3. Check status constraint: cannot edit canvas when deploying, stopping, or archived
	if !env.CanSaveCanvas() {
		return nil, toGRPCError(ErrCannotSaveCanvasLocked)
	}

	normalizeCanvasHooks(req.Components)

	// Get user ID from context (fallback to "system" if not available)
	userID := auth.GetOperator(ctx)

	// 3. Get existing components (exclude pending remove components from canvas view)
	existing, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000, // Get all components
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list components: %v", err)
	}

	backfillCanvasSpecComponentIDs(existing, req.Components)

	// 4. Compute enhanced diff with detailed change information
	enhancedDiff := computeEnhancedCanvasDiff(existing, req.Components)
	diff := enhancedDiff.CanvasDiff

	refToID := make(map[string]string)
	existingByID := make(map[string]*model.ComponentInstance, len(existing))
	for _, inst := range existing {
		existingByID[inst.ComponentID] = inst
		if name := canvasNameFromInstance(inst); name != "" {
			refToID[name] = inst.ComponentID
		}
	}

	// 5. 校验模板，已停止新建的模板仅放行存量实例。
	templateTypes := make(map[string]string)
	templateCache := make(map[string]*model.ComponentTemplate)
	for _, spec := range req.Components {
		if spec.TemplateId == "" {
			continue
		}
		if _, ok := templateTypes[spec.TemplateId]; !ok {
			template, err := s.componentTemplateStore.GetByTemplateID(ctx, spec.TemplateId)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "failed to get template: %v", err)
			}
			if template == nil {
				return nil, status.Errorf(codes.NotFound, "template %s not found", spec.TemplateId)
			}
			// 其他非 published/deprecated 状态不可用；deprecated 由下方新建校验决定是否放行存量实例。
			if template.Status != model.StatusPublished && template.Status != model.StatusDeprecated {
				return nil, status.Errorf(codes.FailedPrecondition, "template %s is unavailable", spec.TemplateId)
			}
			templateTypes[spec.TemplateId] = template.ComponentType
			templateCache[spec.TemplateId] = template
		}
		template := templateCache[spec.TemplateId]
		if !template.AllowsNewInstance() && existingByID[spec.ComponentId] == nil {
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"template %s 已停止新建，请改用推荐替代方案: %s",
				spec.TemplateId, template.Description,
			)
		}
	}

	// 6.0 展开配置集引用：JSON Schema 校验原始配置（引用表达式是字符串），依赖图、引用校验与插件校验使用展开后的配置；
	// 草稿保存原始引用。
	expandedSpecs, err := s.expandCanvasSpecs(ctx, spaceBusinessID, req.Components)
	if err != nil {
		return nil, err
	}

	// 6.1 组件级依赖图（显式依赖与配置引用合并）不得成环
	dagResult := validateCanvasDAG(expandedSpecs, existingPolicies(existingByID))

	// 6.2 Validate variable references in desired_config
	refResult := validateCanvasReferences(expandedSpecs, s.depValidator)
	dagResult.Merge(refResult)

	// 6.3 Validate component_ref uniqueness
	refUniqueResult := validateCanvasComponentRefs(req.Components)
	dagResult.Merge(refUniqueResult)

	// 6.5 Validate input configs against template schemas (concurrent)
	configResult := validateCanvasInputConfigs(req.Components, templateCache, existingByID)
	dagResult.Merge(configResult)
	dagResult.Merge(s.validateCanvasApplications(ctx, expandedSpecs, templateCache, existingByID))

	hookResult := validateCanvasHooks(req.Components, templateTypes, s.hookTemplateRegistry)
	dagResult.Merge(hookResult)

	// 6.6 Validate variable references in hook inputConfig values.
	// Hooks can reference upstream deps and (for non-beforeCreate events) the host component itself.
	hookRefResult := validateCanvasHookReferences(req.Components, s.depValidator)
	dagResult.Merge(hookRefResult)

	// 6.7 校验展开配置集后的组件参数与 Hook 中的 .__env 引用
	envHasNumbering := env.RequestedNumberCount != nil && *env.RequestedNumberCount > 0
	if err := validateCanvasEnvNumbering(expandedSpecs, envHasNumbering); err != nil {
		return nil, err
	}

	if !dagResult.IsValid {
		errMsgs := make([]string, 0, len(dagResult.Errors))
		for _, e := range dagResult.Errors {
			errMsgs = append(errMsgs, e.Error())
		}
		return nil, status.Errorf(codes.InvalidArgument, "canvas validation failed: %s", strings.Join(errMsgs, "; "))
	}

	if err := validateCommittedCanvasUpdates(diff.Updates, existingByID, templateCache); err != nil {
		return nil, err
	}

	// 7. 预校验并缓存所有 Creates 和 Updates 的自定义属性；任一非法则整个 RPC 失败。
	// 使用指针为 key 避免重复转换，且 nil spec.CustomAttributes 不写入 map（表示字段缺失）。
	customAttrsCache := make(map[*pb.CanvasComponentSpec]model.JSON)
	for _, spec := range slices.Concat(diff.Creates, diff.Updates) {
		if spec.CustomAttributes == nil {
			continue
		}
		attrs, err := component.CustomAttributesFromProto(spec.CustomAttributes)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 自定义属性校验失败: %v", spec.Name, err)
		}
		customAttrsCache[spec] = attrs
	}

	// 7.1 解析环境引用实例绑定的空间级组件；已部署的引用实例不允许改绑。
	referenceSources, err := s.resolveCanvasReferenceSources(
		ctx, spaceBusinessID, slices.Concat(diff.Creates, diff.Updates), templateTypes, existingByID,
	)
	if err != nil {
		return nil, err
	}

	// 8. Execute changes as drafts (without transaction for now)
	resultBuilder := NewCanvasSaveResultBuilder()
	newComponentIDs := make(map[string]string) // tempRef -> newComponentID
	now := time.Now()

	// 8.1 Create new components as pending add (draft)
	for _, spec := range diff.Creates {
		componentID := idgen.ComponentID()
		namespace := canvasNameFromSpec(spec)
		newComponentIDs[namespace] = componentID

		desiredConfig, _ := specToInputConfig(spec)

		// Update refToID with new component ID for dependency resolution
		if namespace != "" {
			refToID[namespace] = componentID
		}
		if spec.ComponentRef != "" {
			refToID[spec.ComponentRef] = componentID
		}

		instance := &model.ComponentInstance{
			ComponentID:       componentID,
			SpaceID:           spaceBusinessID,
			EnvironmentID:     &env.ID,
			TemplateID:        spec.TemplateId,
			TemplateVersion:   "latest",
			Name:              spec.Name,
			DisplayName:       spec.DisplayName,
			Description:       spec.Description,
			InstanceType:      resolveInstanceType(spec.InstanceType),
			SourceComponentID: referenceSources[spec],
			Category:          "",
			Provider:          spec.Provider,
			ComponentType:     templateTypes[spec.TemplateId],
			// Draft: write to desired_config, not input_config
			InputConfig:       nil, // No deployed config yet
			DesiredConfig:     desiredConfig,
			CustomAttributes:  customAttrsCache[spec], // nil when spec omits the field
			HasPendingChanges: true,
			PendingChangeType: model.PendingChangeTypeAdd,
			LastEditedAt:      &now,
			LastEditedBy:      userID,
			Status:            model.StatusUndeployed,
			HealthStatus:      model.HealthStatusUnknown,
		}
		instance.CreatedBy = userID
		instance.UpdatedBy = userID

		// Get template info for category; provider/instance_type from spec take precedence
		if template, ok := templateCache[spec.TemplateId]; ok && template != nil {
			instance.Category = template.Category
			instance.TemplateVersion = template.Version
			// Only fallback to template provider if spec didn't specify one
			if instance.Provider == "" {
				instance.Provider = template.Provider
			}
		}

		if err := s.componentInstanceStore.Create(ctx, instance); err != nil {
			resultBuilder.AddCreate(componentID, namespace, spec.Name, false, err.Error())
			continue
		}
		if err := s.adjustSpaceComponentCountBySpaceID(ctx, spaceBusinessID, 1); err != nil {
			resultBuilder.AddCreate(componentID, namespace, spec.Name, false, err.Error())
			continue
		}
		resultBuilder.AddCreate(componentID, namespace, spec.Name, true, "")
	}

	// 8.2 Update existing components as pending config_update (draft)
	for _, spec := range diff.Updates {
		instance, err := s.componentInstanceStore.GetByComponentID(ctx, spec.ComponentId)
		if err != nil || instance == nil {
			resultBuilder.AddUpdate(spec.ComponentId, spec.Name, false, "component not found")
			continue
		}
		restoringPendingRemove := instance.IsPendingRemove()
		if restoringPendingRemove {
			instance.ClearPendingChanges()
		}

		desiredConfig, configErr := specToInputConfig(spec)
		if configErr != nil {
			resultBuilder.AddUpdate(spec.ComponentId, spec.Name, false, configErr.Error())
			continue
		}
		if desiredConfig, configErr = carryOverPolicies(desiredConfig, instance.GetEffectiveConfig()); configErr != nil {
			resultBuilder.AddUpdate(spec.ComponentId, spec.Name, false, configErr.Error())
			continue
		}
		if instance.GetCreateCommitted() {
			template := templateCache[spec.TemplateId]
			schema, err := componentconfig.ResolveInputSchema(template, spec.InstanceType, true)
			if err != nil {
				return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] update_schema 解析失败: %v", instance.Name, err)
			}
			if schema == nil {
				changed, err := componentconfig.HasResourceConfigChanged(instance.GetEffectiveConfig(), desiredConfig)
				if err != nil {
					return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 输入配置解析失败: %v", instance.Name, err)
				}
				if changed {
					return nil, status.Errorf(codes.FailedPrecondition, "组件 [%s] 当前实例已成功部署，不支持编辑配置或者修改依赖", instance.Name)
				}
			} else {
				desiredConfigMap, err := componentconfig.DecodeObject(desiredConfig)
				if err != nil {
					return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 输入配置解析失败: %v", instance.Name, err)
				}
				merged, err := componentconfig.MergeSchemaFieldsReplacingLifecycleHooks(
					instance.GetEffectiveConfig(), desiredConfigMap, schema,
				)
				if err != nil {
					return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 输入配置解析失败: %v", instance.Name, err)
				}
				desiredConfig = merged
			}
			if spec.Provider != "" && spec.Provider != instance.Provider {
				return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 该组件资源已创建成功且在运行中，不允许修改供应商", instance.Name)
			}
			resolvedInstanceType := resolveInstanceType(spec.InstanceType)
			if spec.InstanceType != "" && resolvedInstanceType != instance.InstanceType {
				return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 该组件资源已创建成功且在运行中，不允许修改实例类型", instance.Name)
			}
		}

		// Update basic fields (these are applied immediately)
		instance.Name = spec.Name
		instance.DisplayName = spec.DisplayName
		instance.Description = spec.Description
		// Update provider and instance_type from spec (user selection takes precedence)
		if spec.Provider != "" {
			instance.Provider = spec.Provider
		}
		if spec.InstanceType != "" {
			instance.InstanceType = resolveInstanceType(spec.InstanceType)
		}
		if sourceID, ok := referenceSources[spec]; ok {
			instance.SourceComponentID = sourceID
		}

		// Draft: write config to desired_config, not input_config
		if hasConfigChanged(instance.DesiredConfig, desiredConfig) {
			instance.SpecVersion++
		}
		instance.DesiredConfig = desiredConfig
		// Check if config actually changed compared to input_config
		if hasConfigChanged(instance.InputConfig, desiredConfig) {
			instance.HasPendingChanges = true
			if len(instance.InputConfig) > 0 {
				instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
			} else {
				instance.PendingChangeType = model.PendingChangeTypeAdd
			}
			instance.LastEditedAt = &now
			instance.LastEditedBy = userID
		} else if restoringPendingRemove {
			instance.DesiredConfig = nil
			instance.LastEditedAt = &now
			instance.LastEditedBy = userID
		}

		// 8.2a 写入自定义属性：spec 携带字段（含空对象）则覆写；省略（nil）则不赋值，
		// 避免把 nil 写入 db.Save 全行写时将列打为 NULL。
		if spec.CustomAttributes != nil {
			instance.CustomAttributes = customAttrsCache[spec]
		}

		if depsBytes, err := marshalCanvasDependencies(spec, instance.Dependencies, refToID); err == nil {
			instance.Dependencies = depsBytes
		}

		if err := s.componentInstanceStore.Update(ctx, instance); err != nil {
			resultBuilder.AddUpdate(spec.ComponentId, spec.Name, false, err.Error())
			continue
		}
		resultBuilder.AddUpdate(spec.ComponentId, spec.Name, true, "")
	}

	// 8.3 Mark removed components for deletion (pending remove) instead of actually deleting
	for _, inst := range diff.Deletes {
		// Skip if already marked for removal
		if inst.IsPendingRemove() {
			resultBuilder.AddDelete(inst.ComponentID, canvasNameFromInstance(inst), inst.Name, true, "")
			continue
		}

		// Mark for removal instead of deleting
		if err := s.componentInstanceStore.MarkForRemoval(ctx, inst.ID, userID); err != nil {
			resultBuilder.AddDelete(inst.ComponentID, canvasNameFromInstance(inst), inst.Name, false, err.Error())
			continue
		}
		resultBuilder.AddDelete(inst.ComponentID, canvasNameFromInstance(inst), inst.Name, true, "")
	}

	// 8.3.1 Components previously marked for removal but now resubmitted unchanged
	// should cancel the delete draft and return to deployed state.
	for _, inst := range diff.Unchanged {
		if !inst.IsPendingRemove() {
			continue
		}

		inst.ClearPendingChanges()
		inst.LastEditedAt = &now
		inst.LastEditedBy = userID

		if err := s.componentInstanceStore.Update(ctx, inst); err != nil {
			resultBuilder.AddUpdate(inst.ComponentID, inst.Name, false, err.Error())
			continue
		}
		resultBuilder.AddUpdate(inst.ComponentID, inst.Name, true, "")
	}

	// 8.4 Update dependencies for new components (now that all IDs are known)
	for _, spec := range diff.Creates {
		if len(spec.Dependencies) == 0 {
			continue
		}

		componentID := newComponentIDs[canvasNameFromSpec(spec)]
		depsBytes, err := marshalCanvasDependencies(spec, nil, refToID)
		if err != nil {
			continue
		}

		// Get the instance we just created and update its dependencies
		instance, err := s.componentInstanceStore.GetByComponentID(ctx, componentID)
		if err != nil || instance == nil {
			continue
		}
		if err := s.componentInstanceStore.UpdateDependencies(ctx, instance.ID, depsBytes); err != nil {
			continue
		}
	}

	// 9. Get updated component list
	updatedComponents, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list updated components: %v", err)
	}

	// 10. Count pending changes
	pendingCount, _ := s.componentInstanceStore.CountPendingChangesByEnvironment(ctx, env.ID)

	// 11. Update environment status to out_of_sync if there are pending changes and currently running
	if pendingCount > 0 && env.Status == model.StatusRunning {
		env.Status = model.StatusOutOfSync
		_ = s.envStore.UpdateStatus(ctx, env.ID, model.StatusOutOfSync)
	}

	// 12. Convert to response
	envComponents := make([]*pb.EnvironmentComponent, len(updatedComponents))
	for i, inst := range updatedComponents {
		envComponents[i] = componentInstanceToEnvironmentComponent(inst)
	}

	// Log detailed change information for audit/debugging (internal use only)
	if len(enhancedDiff.ChangeDetails) > 0 {
		logCanvasChanges(ctx, env.EnvironmentID, userID, enhancedDiff.ChangeDetails)
	}

	return &pb.SaveCanvasResponse{
		Components:          envComponents,
		Results:             resultBuilder.Build(),
		Summary:             diff.Summary(),
		HasPendingChanges:   pendingCount > 0,
		PendingChangesCount: int32(pendingCount),
	}, nil
}

func validateCommittedCanvasUpdates(
	updates []*pb.CanvasComponentSpec,
	existingByID map[string]*model.ComponentInstance,
	templateCache map[string]*model.ComponentTemplate,
) error {
	for _, spec := range updates {
		instance := existingByID[spec.ComponentId]
		if instance == nil || !instance.GetCreateCommitted() {
			continue
		}

		desiredConfig, err := specToInputConfig(spec)
		if err != nil {
			return err
		}
		template := templateCache[spec.TemplateId]
		schema, err := componentconfig.ResolveInputSchema(template, spec.InstanceType, true)
		if err != nil {
			return status.Errorf(codes.InvalidArgument, "组件 [%s] update_schema 解析失败: %v", instance.Name, err)
		}
		if schema == nil {
			changed, err := componentconfig.HasResourceConfigChanged(instance.GetEffectiveConfig(), desiredConfig)
			if err != nil {
				return status.Errorf(codes.InvalidArgument, "组件 [%s] 输入配置解析失败: %v", instance.Name, err)
			}
			if changed {
				return status.Errorf(codes.FailedPrecondition, "组件 [%s] 当前实例已成功部署，不支持编辑配置或者修改依赖", instance.Name)
			}
		}
		if spec.Provider != "" && spec.Provider != instance.Provider {
			return status.Errorf(codes.InvalidArgument, "组件 [%s] 该组件资源已创建成功且在运行中，不允许修改供应商", instance.Name)
		}
		resolvedInstanceType := resolveInstanceType(spec.InstanceType)
		if spec.InstanceType != "" && resolvedInstanceType != instance.InstanceType {
			return status.Errorf(codes.InvalidArgument, "组件 [%s] 该组件资源已创建成功且在运行中，不允许修改实例类型", instance.Name)
		}
	}

	return nil
}

// resolveInstanceType returns the instance_type to use for a component.
// Defaults to "managed" if the provided value is empty.
func resolveInstanceType(instanceType string) string {
	if instanceType == "" {
		return "managed"
	}
	return instanceType
}

// componentInstanceToEnvironmentComponent converts a model.ComponentInstance to pb.EnvironmentComponent.
// Includes draft status fields for pending changes tracking.
func componentInstanceToEnvironmentComponent(inst *model.ComponentInstance) *pb.EnvironmentComponent {
	if inst == nil {
		return nil
	}
	comp := &pb.EnvironmentComponent{
		ComponentId:       inst.ComponentID,
		Name:              inst.Name,
		Category:          inst.Category,
		Status:            inst.Status,
		HealthStatus:      inst.HealthStatus,
		DisplayName:       inst.DisplayName,
		TemplateId:        inst.TemplateID,
		Provider:          inst.Provider,
		ComponentType:     inst.ComponentType,
		Description:       inst.Description,
		HasPendingChanges: inst.HasPendingChanges,
		PendingChangeType: inst.PendingChangeType,
		LastEditedBy:      inst.LastEditedBy,
	}
	if inst.LastEditedAt != nil {
		comp.LastEditedAt = timestamppb.New(*inst.LastEditedAt)
	}
	return comp
}

// logCanvasChanges logs detailed canvas change information for audit and debugging purposes.
// This is for internal use only and not exposed via API.
func logCanvasChanges(ctx context.Context, environmentID, userID string, changes []*ComponentChangeDetail) {
	if len(changes) == 0 {
		return
	}

	// Build a structured log entry
	logEntry := map[string]interface{}{
		"environment_id": environmentID,
		"user_id":        userID,
		"timestamp":      time.Now().Format(time.RFC3339),
		"changes":        make([]map[string]interface{}, 0, len(changes)),
	}

	for _, change := range changes {
		changeEntry := map[string]interface{}{
			"component_id":  change.ComponentID,
			"component_ref": change.ComponentRef,
			"name":          change.Name,
			"operation":     change.Operation.String(),
			"field_changes": len(change.FieldChanges),
			"dep_changes":   len(change.DependencyChanges),
		}

		// Add field change details
		if len(change.FieldChanges) > 0 {
			fieldDetails := make([]map[string]interface{}, 0, len(change.FieldChanges))
			for _, fc := range change.FieldChanges {
				fieldDetails = append(fieldDetails, map[string]interface{}{
					"field":       fc.FieldPath,
					"change_type": fc.ChangeType,
					"old_value":   truncateString(fc.OldValue, 100),
					"new_value":   truncateString(fc.NewValue, 100),
				})
			}
			changeEntry["field_details"] = fieldDetails
		}

		// Add dependency change details
		if len(change.DependencyChanges) > 0 {
			depDetails := make([]map[string]interface{}, 0, len(change.DependencyChanges))
			for _, dc := range change.DependencyChanges {
				depDetails = append(depDetails, map[string]interface{}{
					"dependency":   dc.DependencyRef,
					"change_type":  dc.ChangeType,
					"old_required": dc.OldRequired,
					"new_required": dc.NewRequired,
				})
			}
			changeEntry["dep_details"] = depDetails
		}

		logEntry["changes"] = append(logEntry["changes"].([]map[string]interface{}), changeEntry)
	}

	// Log as JSON for structured logging
	if logJSON, err := json.Marshal(logEntry); err == nil {
		log.Printf("[CANVAS_CHANGE_AUDIT] %s", string(logJSON))
	}
}

// truncateString truncates a string to maxLen characters for logging.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
