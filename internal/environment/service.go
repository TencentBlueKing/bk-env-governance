// Package environment provides environment management service.
package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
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

// WithDepValidator sets the dependency validator.
func WithDepValidator(validator *depgraph.Validator) ServiceOption {
	return func(s *Service) {
		s.depValidator = validator
	}
}

// WithDBClient sets the database client for transactions.
func WithDBClient(db *mysql.Client) ServiceOption {
	return func(s *Service) {
		s.db = db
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

// Service provides environment business logic.
type Service struct {
	envStore               envStore.EnvironmentStore
	templateStore          envStore.EnvironmentTemplateStore
	spaceStore             space.SpaceStore
	componentInstanceStore componentStore.ComponentInstanceStore
	componentTemplateStore componentStore.ComponentTemplateStore
	depValidator           *depgraph.Validator
	db                     *mysql.Client
	taskClient             taskpb.TaskServiceClient
	auditHelper            *audithelper.Helper
}

// NewService creates a new environment service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{
		depValidator: depgraph.NewValidator(), // Initialize default validator
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// generateEnvID generates a unique environment ID.
// Format: env-{8 random base36 chars}, e.g., env-p3q8n5yz
func generateEnvID() string {
	return idgen.EnvironmentID()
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
// CreateEnvironment creates a new environment.
func (s *Service) CreateEnvironment(
	ctx context.Context,
	req *pb.CreateEnvironmentRequest,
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

	// 4. 创建环境模型（使用 Space 的业务 ID）
	operator := auth.GetOperator(ctx)
	env := &model.Environment{
		EnvironmentID: generateEnvID(),
		SpaceID:       spaceBusinessID,
		Name:          req.Name,
		DisplayName:   req.DisplayName,
		Description:   req.Description,
		Type:          "blank",
		Status:        model.StatusUndeployed,
		Labels:        req.Labels,
	}
	env.CreatedBy = operator
	env.UpdatedBy = operator

	if req.Config != nil {
		env.Config = EnvironmentConfigFromProto(req.Config)
	}

	// Update audit opts with full env info
	updated := makeSpaceLevelEnvironmentAuditOptions(spaceBusinessID, audithelper.ActionCreate, env)
	auditOpts = &updated

	// 5. 调用 Store.Create
	if err := s.envStore.Create(ctx, env); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create environment: %v", err)
	}

	// 6. 更新 Space 的环境计数（使用业务 ID）
	if s.spaceStore != nil {
		_ = s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, spaceModel.SpaceID, 1)
	}

	afterSnap = environmentAuditSnapshot(env)
	return &pb.CreateEnvironmentResponse{
		Environment: EnvironmentToProto(env),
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
		if updated := s.reconcileDeployingStatus(ctx, env); updated {
			_ = s.envStore.Update(ctx, env)
		}
	}

	pbEnv := EnvironmentToProto(env)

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

// reconcileDeployingStatus checks active task statuses via task client and updates env.Status
// to reflect the actual terminal state (failed/running/undeployed) when all tasks have completed.
// Returns true if env.Status was modified and should be persisted.
func (s *Service) reconcileDeployingStatus(ctx context.Context, env *model.Environment) bool {
	if s.taskClient == nil || len(env.ActiveTasks) == 0 {
		return false
	}

	type taskResult struct {
		taskType string
		status   string // fastflow status: "success", "failed", "running", etc.
	}

	results := make([]taskResult, 0, len(env.ActiveTasks))
	for _, at := range env.ActiveTasks {
		resp, err := s.taskClient.GetTask(ctx, &taskpb.GetTaskRequest{TaskId: at.TaskID})
		if err != nil || resp.GetTask() == nil {
			// 无法查询任务状态，保守起见不修改环境状态
			return false
		}
		results = append(results, taskResult{
			taskType: at.TaskType,
			status:   resp.GetTask().GetStatus(),
		})
	}

	// 只有所有 active tasks 都处于终态才做状态推导（状态大小写不敏感，兼容 FastFlow 返回值）
	isTerminal := func(status string) bool {
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "success", "failed", "finished", "rolledback", "canceled", "cancelled":
			return true
		default:
			return false
		}
	}
	isNotStarted := func(status string) bool {
		switch strings.ToLower(strings.TrimSpace(status)) {
		case "", "init":
			return true
		default:
			return false
		}
	}

	// Backward-compatibility recovery for legacy environment rows created before ActiveTasks
	// was narrowed to "currently running tasks only". Older rows may still contain
	// [delete/rebuild_delete, sync(init)] together; once delete has already failed, that stale
	// queued sync task should not block the environment from converging to failed.
	hasBlockingDeleteFailure := false
	remainingTasksNotStarted := true
	for _, r := range results {
		status := strings.ToLower(strings.TrimSpace(r.status))
		if (r.taskType == model.TaskTypeDelete || r.taskType == model.TaskTypeRebuildDelete) &&
			(status == "failed" || status == "canceled" || status == "cancelled") {
			hasBlockingDeleteFailure = true
			continue
		}
		if !isTerminal(status) && !isNotStarted(status) {
			remainingTasksNotStarted = false
			break
		}
	}
	if hasBlockingDeleteFailure && remainingTasksNotStarted {
		env.Status = model.StatusFailed
		env.ActiveTasks = nil
		return true
	}

	for _, r := range results {
		if !isTerminal(r.status) {
			return false
		}
	}

	// 所有任务已终止，推导最终环境状态
	hasFailed := false
	for _, r := range results {
		s := strings.ToLower(strings.TrimSpace(r.status))
		if s == "failed" || s == "canceled" || s == "cancelled" {
			hasFailed = true
			break
		}
	}

	if hasFailed {
		env.Status = model.StatusFailed
		env.ActiveTasks = nil
		return true
	}

	// 所有任务成功，根据原始环境状态决定最终状态
	if env.Status == model.StatusStopping {
		env.Status = model.StatusUndeployed
	} else {
		env.Status = model.StatusRunning
	}
	env.ActiveTasks = nil
	return true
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

	// 转换为 Proto
	protoEnvs := make([]*pb.Environment, len(envs))
	for i, env := range envs {
		protoEnvs[i] = EnvironmentToProto(env)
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
	env.Status = model.StatusArchived
	env.ArchivedAt = &now
	env.ArchivedBy = userID

	if err := s.envStore.Update(ctx, env); err != nil {
		return status.Errorf(codes.Internal, "failed to archive environment: %v", err)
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

// CreateEnvironmentFromTemplate creates an environment from a template.
func (s *Service) CreateEnvironmentFromTemplate(
	ctx context.Context,
	req *pb.CreateEnvironmentFromTemplateRequest,
) (*pb.CreateEnvironmentResponse, error) {
	return &pb.CreateEnvironmentResponse{}, nil
}

// DeleteTemplate deletes an environment template.
func (s *Service) DeleteTemplate(ctx context.Context, req *pb.DeleteTemplateRequest) error {
	return nil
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

	// Build change preview list
	changes := make([]*pb.ComponentChangePreview, 0, len(pendingInstances))
	for _, inst := range pendingInstances {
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

		changes = append(changes, change)
	}

	return &pb.PreviewDeployResponse{
		Changes: changes,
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
// DeployEnvironment deploys the environment by creating task(s) via the task service.
func (s *Service) DeployEnvironment(
	ctx context.Context,
	req *pb.DeployEnvironmentRequest,
) (_ *pb.DeployEnvironmentResponse, retErr error) {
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
		if !shouldPrunePendingRemoveInstance(inst) {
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

	// If no instances, just update status and return (nothing to deploy)
	if len(allInstances) == 0 {
		now := time.Now()
		env.Status = model.StatusRunning
		env.LastDeployedAt = &now
		env.DeployCount++
		if err := s.envStore.Update(ctx, env); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update environment: %v", err)
		}
		afterSnap = environmentAuditSnapshot(env)
		return &pb.DeployEnvironmentResponse{
			Environment: EnvironmentToProto(env),
		}, nil
	}

	// 3. Group instances: delete vs. DAG (add + config_update + unchanged)
	groups := groupInstancesForDeploy(allInstances)

	// Task variables shared across both tasks
	baseTaskVars := map[string]interface{}{
		"environment_id": env.EnvironmentID,
		"space_id":       env.SpaceID,
	}
	// Inject space's BkBizID for plugins that need CMDB business ID (e.g., BCS cluster)
	if space, _ := s.spaceStore.GetBySpaceID(ctx, env.SpaceID); space != nil && space.BkBizID != nil {
		baseTaskVars["bk_biz_id"] = fmt.Sprintf("%d", *space.BkBizID)
	}

	var deleteTaskID string
	var dagTaskID string
	var activeTasks model.ActiveTaskSlice

	// 4. Create DAG task for all non-delete instances (including unchanged).
	// When delete is also needed, create DAG first so delete task can carry the follow-up sync task ID.
	if len(groups.dagInstances) > 0 {
		dagSteps := buildDAGTaskSteps(groups.dagInstances)
		taskName := fmt.Sprintf("deploy-%s-dag", env.EnvironmentID)

		dagTaskID, err = createTaskViaClient(ctx, s.taskClient,
			taskName,
			fmt.Sprintf("Deploy %d component(s) in environment %s", len(groups.dagInstances), env.Name),
			"component_instance",
			dagSteps,
			baseTaskVars,
		)
		if err != nil {
			auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, "", deleteTaskID)
			return nil, status.Errorf(codes.Internal, "failed to create DAG task: %v", err)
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
		deleteTaskVars := make(map[string]interface{}, len(baseTaskVars)+1)
		for k, v := range baseTaskVars {
			deleteTaskVars[k] = v
		}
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
			return nil, status.Errorf(codes.Internal, "failed to create delete task: %v", err)
		}
		activeTasks = append(activeTasks, model.ActiveTask{
			TaskID:   deleteTaskID,
			TaskType: model.TaskTypeDelete,
		})
	}

	// Update labels with final task IDs
	auditOpts.Labels = environmentAuditLabels(env.EnvironmentID, dagTaskID, deleteTaskID)

	// 6. 先落库环境状态，再启动任务，避免快速结束的 delete workflow 读到旧的 ActiveTasks/status。
	now := time.Now()
	env.Status = model.StatusDeploying
	env.ActiveTasks = activeTasks
	env.LastDeployedAt = &now
	env.DeployCount++

	startTaskID := deleteTaskID
	if startTaskID == "" {
		startTaskID = dagTaskID
	}
	if err := s.persistEnvironmentStateAndStartTask(ctx, env, startTaskID, func(target *model.Environment) {
		target.Status = model.StatusFailed
		target.ActiveTasks = nil
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to prepare and start deployment task: %v", err)
	}

	// 7. Return response
	afterSnap = environmentAuditSnapshot(env)
	return &pb.DeployEnvironmentResponse{
		TaskId:       dagTaskID,
		DeleteTaskId: deleteTaskID,
		Environment:  EnvironmentToProto(env),
	}, nil
}

// shouldPrunePendingRemoveInstance reports whether a pending-remove instance should be
// directly deleted from DB before creating deploy tasks.
func shouldPrunePendingRemoveInstance(inst *model.ComponentInstance) bool {
	if inst == nil || !inst.IsPendingRemove() {
		return false
	}

	// Imported instances are external resources; deploy delete should not call plugin.
	if strings.EqualFold(inst.InstanceType, model.InstanceTypeImported) {
		return true
	}

	// InputConfig is written only after a successful deploy; OutputValues is written only after
	// a successful plugin execution. Both being empty means no external resource was ever
	// created, so there is nothing to delete regardless of the current status (undeployed,
	// failed, etc.).
	return len(inst.InputConfig) == 0 && len(inst.OutputValues) == 0
}

func cloneEnvironmentState(env *model.Environment) model.Environment {
	cloned := *env
	if len(env.ActiveTasks) > 0 {
		cloned.ActiveTasks = append(model.ActiveTaskSlice(nil), env.ActiveTasks...)
	}
	return cloned
}

func restoreEnvironmentState(env *model.Environment, snapshot model.Environment) {
	*env = snapshot
	if len(snapshot.ActiveTasks) > 0 {
		env.ActiveTasks = append(model.ActiveTaskSlice(nil), snapshot.ActiveTasks...)
	}
}

func (s *Service) persistEnvironmentStateAndStartTask(
	ctx context.Context,
	env *model.Environment,
	taskID string,
	onStartFailure func(*model.Environment),
) error {
	if env == nil {
		return fmt.Errorf("environment is nil")
	}

	if err := s.envStore.Update(ctx, env); err != nil {
		return err
	}

	if taskID == "" {
		return nil
	}

	if err := startTaskViaClient(ctx, s.taskClient, taskID); err != nil {
		if onStartFailure != nil {
			onStartFailure(env)
		}
		if updateErr := s.envStore.Update(ctx, env); updateErr != nil {
			return fmt.Errorf(
				"failed to start task %s: %w (update environment after start failure failed: %v)",
				taskID,
				err,
				updateErr,
			)
		}
		return err
	}

	return nil
}

// DeprecateTemplate marks an environment template as deprecated.
func (s *Service) DeprecateTemplate(
	ctx context.Context,
	req *pb.DeprecateTemplateRequest,
) error {
	return nil
}

// DestroyEnvironment destroys an environment and its runtime resources.
func (s *Service) DestroyEnvironment(
	ctx context.Context,
	req *pb.DestroyEnvironmentRequest,
) (*pb.DestroyEnvironmentResponse, error) {
	return &pb.DestroyEnvironmentResponse{}, nil
}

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

// GetTemplate returns a single environment template.
func (s *Service) GetTemplate(
	ctx context.Context,
	req *pb.GetTemplateRequest,
) (*pb.GetTemplateResponse, error) {
	return &pb.GetTemplateResponse{}, nil
}

// ListEnvironmentComponents lists components in an environment.
func (s *Service) ListEnvironmentComponents(
	ctx context.Context,
	req *pb.ListEnvironmentComponentsRequest,
) (*pb.ListEnvironmentComponentsResponse, error) {
	return &pb.ListEnvironmentComponentsResponse{}, nil
}

// ListTemplates lists available environment templates.
func (s *Service) ListTemplates(
	ctx context.Context,
	req *pb.ListTemplatesRequest,
) (*pb.ListTemplatesResponse, error) {
	return &pb.ListTemplatesResponse{}, nil
}

// PublishTemplate publishes an environment template.
func (s *Service) PublishTemplate(ctx context.Context, req *pb.PublishTemplateRequest) error {
	return nil
}

// RegisterTemplate registers a new environment template.
func (s *Service) RegisterTemplate(
	ctx context.Context,
	req *pb.RegisterTemplateRequest,
) (*pb.RegisterTemplateResponse, error) {
	return &pb.RegisterTemplateResponse{}, nil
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
	if !env.CanRebuild() {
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
		if shouldPrunePendingRemoveInstance(inst) {
			continue
		}
		instancesToDelete = append(instancesToDelete, inst)
	}
	deleteSteps := buildDeleteTaskSteps(instancesToDelete, allInstances)
	dagSteps := buildDAGTaskSteps(allInstances)

	baseTaskVars := map[string]interface{}{
		"environment_id": env.EnvironmentID,
		"space_id":       env.SpaceID,
	}
	if space, _ := s.spaceStore.GetBySpaceID(ctx, env.SpaceID); space != nil && space.BkBizID != nil {
		baseTaskVars["bk_biz_id"] = fmt.Sprintf("%d", *space.BkBizID)
	}

	// 7. Create sync task first so rebuild_delete can carry the follow-up sync task ID.
	syncTaskName := fmt.Sprintf("rebuild-%s-dag", env.EnvironmentID)
	syncTaskID, err := createTaskViaClient(ctx, s.taskClient,
		syncTaskName,
		fmt.Sprintf("Rebuild environment %s: deploy %d component(s)", env.Name, len(allInstances)),
		"component_instance",
		dagSteps,
		baseTaskVars,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create rebuild sync task: %v", err)
	}

	// 8. Create rebuild_delete task
	deleteTaskName := fmt.Sprintf("rebuild-%s-delete", env.EnvironmentID)
	deleteTaskVars := make(map[string]interface{}, len(baseTaskVars)+1)
	for k, v := range baseTaskVars {
		deleteTaskVars[k] = v
	}
	deleteTaskVars["next_sync_task_id"] = syncTaskID
	deleteTaskID, err := createTaskViaClient(ctx, s.taskClient,
		deleteTaskName,
		fmt.Sprintf("Rebuild environment %s: delete %d component(s)", env.Name, len(instancesToDelete)),
		"component_instance",
		deleteSteps,
		deleteTaskVars,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create rebuild delete task: %v", err)
	}

	// 9. 先更新环境任务元数据，再启动 delete task，避免回调抢跑读到旧状态。
	now := time.Now()
	env.Status = model.StatusDeploying
	env.ActiveTasks = model.ActiveTaskSlice{
		{TaskID: deleteTaskID, TaskType: model.TaskTypeRebuildDelete},
	}
	env.LastDeployedAt = &now
	env.DeployCount++

	if err := s.persistEnvironmentStateAndStartTask(ctx, env, deleteTaskID, func(target *model.Environment) {
		target.Status = model.StatusFailed
		target.ActiveTasks = nil
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to prepare and start rebuild delete task: %v", err)
	}

	return &pb.RestartEnvironmentResponse{
		TaskId:      deleteTaskID,
		Environment: EnvironmentToProto(env),
	}, nil
}

// SaveEnvironmentAsTemplate saves an environment as a reusable template.
func (s *Service) SaveEnvironmentAsTemplate(
	ctx context.Context,
	req *pb.SaveEnvironmentAsTemplateRequest,
) (*pb.SaveEnvironmentAsTemplateResponse, error) {
	return &pb.SaveEnvironmentAsTemplateResponse{}, nil
}

// SetTemplateEnabled enables or disables an environment template.
func (s *Service) SetTemplateEnabled(
	ctx context.Context,
	req *pb.SetTemplateEnabledRequest,
) error {
	return nil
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
	if !env.CanStop() {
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
		env.Status = model.StatusUndeployed
		if err := s.envStore.Update(ctx, env); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update environment: %v", err)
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
		if shouldPrunePendingRemoveInstance(inst) {
			continue
		}
		instancesToDelete = append(instancesToDelete, inst)
	}
	deleteSteps := buildDeleteTaskSteps(instancesToDelete, allInstances)
	taskVars := map[string]interface{}{
		"environment_id": env.EnvironmentID,
		"space_id":       env.SpaceID,
	}
	if space, _ := s.spaceStore.GetBySpaceID(ctx, env.SpaceID); space != nil && space.BkBizID != nil {
		taskVars["bk_biz_id"] = fmt.Sprintf("%d", *space.BkBizID)
	}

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
	previousState := cloneEnvironmentState(env)
	env.Status = model.StatusStopping
	env.ActiveTasks = model.ActiveTaskSlice{
		{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
	}
	if err := s.persistEnvironmentStateAndStartTask(ctx, env, deleteTaskID, func(target *model.Environment) {
		restoreEnvironmentState(target, previousState)
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to prepare and start delete task: %v", err)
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
	env.Status = model.StatusStopped
	env.ArchivedAt = nil
	env.ArchivedBy = ""

	if err := s.envStore.Update(ctx, env); err != nil {
		return status.Errorf(codes.Internal, "failed to unarchive environment: %v", err)
	}

	return nil
}

// UpdateTemplate updates an environment template.
func (s *Service) UpdateTemplate(
	ctx context.Context,
	req *pb.UpdateTemplateRequest,
) (*pb.UpdateTemplateResponse, error) {
	return &pb.UpdateTemplateResponse{}, nil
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

	manifest := buildManifestFromEnvironment(env, instances)
	yamlText, err := MarshalManifest(manifest)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to marshal manifest: %v", err)
	}
	return &pb.ExportEnvironmentResponse{YamlContent: yamlText}, nil
}

// ImportEnvironment creates a new environment from a YAML manifest.
// ImportEnvironment creates a new environment from a YAML manifest.
func (s *Service) ImportEnvironment(
	ctx context.Context,
	req *pb.ImportEnvironmentRequest,
) (*pb.ImportEnvironmentResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is nil")
	}
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if strings.TrimSpace(req.YamlContent) == "" {
		return nil, status.Error(codes.InvalidArgument, "yaml_content is required")
	}
	if s.componentTemplateStore == nil {
		return nil, status.Error(codes.FailedPrecondition, "component template store is not configured")
	}

	manifest, err := ParseManifest(req.YamlContent)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "manifest: %v", err)
	}

	if req.Name != "" {
		manifest.Environment.Name = req.Name
	}
	if req.DisplayName != "" {
		manifest.Environment.DisplayName = req.DisplayName
	}

	if manifest.Environment.DisplayName == "" {
		manifest.Environment.DisplayName = manifest.Environment.Name
	}

	if !namePattern.MatchString(manifest.Environment.Name) {
		return nil, toGRPCError(ErrInvalidName)
	}

	templateByRef, err := resolveTemplates(ctx, s.componentTemplateStore, manifest.Components)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "template resolution: %v", err)
	}

	spaceBusinessID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	exists, err := s.envStore.Exists(ctx, spaceBusinessID, manifest.Environment.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check environment existence: %v", err)
	}
	if exists {
		return nil, toGRPCError(ErrEnvironmentExists)
	}

	createReq := manifestToCreateRequest(req.SpaceId, &manifest.Environment)
	createResp, err := s.CreateEnvironment(ctx, createReq)
	if err != nil {
		return nil, err
	}

	envModel, err := s.envStore.GetByEnvironmentID(ctx, createResp.Environment.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to load created environment: %v", err)
	}
	if envModel == nil {
		return nil, status.Errorf(codes.Internal, "created environment not found")
	}

	if len(manifest.Environment.Annotations) > 0 {
		_, uerr := s.UpdateEnvironment(ctx, &pb.UpdateEnvironmentRequest{
			SpaceId:       req.SpaceId,
			EnvironmentId: createResp.Environment.EnvironmentId,
			Annotations:   manifest.Environment.Annotations,
		})
		if uerr != nil {
			s.rollbackImportedEnvironment(ctx, envModel)
			return nil, uerr
		}
	}

	canvasSpecs, err := buildSaveCanvasRequest(manifest, templateByRef)
	if err != nil {
		s.rollbackImportedEnvironment(ctx, envModel)
		return nil, status.Errorf(codes.InvalidArgument, "build canvas: %v", err)
	}

	saveResp, err := s.SaveCanvas(ctx, &pb.SaveCanvasRequest{
		SpaceId:       req.SpaceId,
		EnvironmentId: createResp.Environment.EnvironmentId,
		Components:    canvasSpecs,
	})
	if err != nil {
		s.rollbackImportedEnvironment(ctx, envModel)
		return nil, err
	}

	if !saveCanvasFullySucceeded(saveResp, len(canvasSpecs)) {
		s.rollbackImportedEnvironment(ctx, envModel)
		return nil, status.Errorf(codes.Internal, "SaveCanvas did not complete successfully for all components")
	}

	finalEnv, err := s.envStore.GetByEnvironmentID(ctx, createResp.Environment.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to reload environment: %v", err)
	}
	if finalEnv == nil {
		return nil, status.Errorf(codes.Internal, "environment missing after import")
	}

	return &pb.ImportEnvironmentResponse{
		Environment: EnvironmentToProto(finalEnv),
	}, nil
}

func saveCanvasFullySucceeded(resp *pb.SaveCanvasResponse, expectedCreates int) bool {
	if resp == nil {
		return false
	}
	for _, r := range resp.Results {
		if r != nil && !r.Success {
			return false
		}
	}
	if expectedCreates > 0 {
		if resp.Summary == nil || resp.Summary.CreatedCount != int32(expectedCreates) {
			return false
		}
	}
	return true
}

// rollbackImportedEnvironment deletes component instances and the environment created during a failed import.
func (s *Service) rollbackImportedEnvironment(ctx context.Context, env *model.Environment) {
	if env == nil {
		return
	}
	if s.componentInstanceStore != nil {
		insts, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentStore.ListOptions{
			Page:     1,
			PageSize: 10000,
		})
		if err == nil {
			deletedCount := 0
			for _, inst := range insts {
				if derr := s.componentInstanceStore.Delete(ctx, inst.ID); derr == nil {
					deletedCount++
				}
			}
			if deletedCount > 0 && s.spaceStore != nil {
				_ = s.adjustSpaceComponentCountBySpaceID(ctx, env.SpaceID, -deletedCount)
			}
		}
	}
	if s.envStore != nil {
		if err := s.envStore.Delete(ctx, env.ID); err == nil && s.spaceStore != nil {
			_ = s.spaceStore.IncrementEnvironmentCountBySpaceID(ctx, env.SpaceID, -1)
		}
	}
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

	// 4. Compute enhanced diff with detailed change information
	enhancedDiff := computeEnhancedCanvasDiff(existing, req.Components)
	diff := enhancedDiff.CanvasDiff

	// 5. Validate templates and build type map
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
			if template.Status != model.StatusPublished {
				return nil, status.Errorf(codes.FailedPrecondition, "template %s is not published", spec.TemplateId)
			}
			templateTypes[spec.TemplateId] = template.ComponentType
			templateCache[spec.TemplateId] = template
		}
	}

	// 6. Build and validate dependency graph
	graph := buildCanvasGraph(req.Components, templateTypes)
	dagResult := validateCanvasDAG(graph, s.depValidator)

	// 6.2 Validate variable references in desired_config
	refResult := validateCanvasReferences(req.Components, s.depValidator)
	dagResult.Merge(refResult)

	// 6.3 Validate component_ref uniqueness
	refUniqueResult := validateCanvasComponentRefs(req.Components)
	dagResult.Merge(refUniqueResult)

	// 6.4 Build existing component indexes
	refToID := make(map[string]string)
	existingByID := make(map[string]*model.ComponentInstance, len(existing))
	for _, inst := range existing {
		existingByID[inst.ComponentID] = inst
		if name := canvasNamespaceFromInstance(inst); name != "" {
			refToID[name] = inst.ComponentID
		}
	}

	// 6.5 Validate input configs against template schemas (concurrent)
	configResult := validateCanvasInputConfigs(req.Components, templateCache, existingByID)
	dagResult.Merge(configResult)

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

	// 8. Execute changes as drafts (without transaction for now)
	resultBuilder := NewCanvasSaveResultBuilder()
	newComponentIDs := make(map[string]string) // tempRef -> newComponentID
	now := time.Now()

	// 8.1 Create new components as pending add (draft)
	for _, spec := range diff.Creates {
		componentID := generateComponentID()
		namespace := canvasNamespaceFromSpec(spec)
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
			ComponentID:     componentID,
			SpaceID:         spaceBusinessID,
			EnvironmentID:   &env.ID,
			TemplateID:      spec.TemplateId,
			TemplateVersion: "latest",
			Name:            spec.Name,
			DisplayName:     spec.DisplayName,
			Description:     spec.Description,
			InstanceType:    resolveInstanceType(spec.InstanceType),
			Category:        "",
			Provider:        spec.Provider,
			ComponentType:   templateTypes[spec.TemplateId],
			// Draft: write to desired_config, not input_config
			InputConfig:       nil, // No deployed config yet
			DesiredConfig:     desiredConfig,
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
		if instance.GetCreateCommitted() {
			template := templateCache[spec.TemplateId]
			schema, err := componentconfig.ResolveInputSchema(template, spec.InstanceType, true)
			if err != nil {
				return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] update_schema 解析失败: %v", instance.Name, err)
			}
			if schema == nil {
				if hasConfigChanged(instance.GetEffectiveConfig(), desiredConfig) {
					return nil, status.Errorf(codes.FailedPrecondition, "组件 [%s] 当前实例已成功部署，不支持编辑配置或者修改依赖", instance.Name)
				}
			} else if spec.InputConfig != nil {
				merged, err := componentconfig.MergeSchemaFields(instance.GetEffectiveConfig(), spec.InputConfig.AsMap(), schema)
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

		// Draft: write config to desired_config, not input_config
		if configErr == nil {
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
		}

		if depsBytes, err := specToModelDeps(spec, refToID); err == nil {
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
			resultBuilder.AddDelete(inst.ComponentID, canvasNamespaceFromInstance(inst), inst.Name, true, "")
			continue
		}

		// Mark for removal instead of deleting
		if err := s.componentInstanceStore.MarkForRemoval(ctx, inst.ID, userID); err != nil {
			resultBuilder.AddDelete(inst.ComponentID, canvasNamespaceFromInstance(inst), inst.Name, false, err.Error())
			continue
		}
		resultBuilder.AddDelete(inst.ComponentID, canvasNamespaceFromInstance(inst), inst.Name, true, "")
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

		componentID := newComponentIDs[canvasNamespaceFromSpec(spec)]
		depsBytes, err := specToModelDeps(spec, refToID)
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
			if hasConfigChanged(instance.GetEffectiveConfig(), desiredConfig) {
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

// generateComponentID generates a unique component ID.
// Format: cmp-{8 random base36 chars}, e.g., cmp-j4w6r1cd
func generateComponentID() string {
	return idgen.ComponentID()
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
