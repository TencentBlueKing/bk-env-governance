// Package space provides space management service.
package space

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/samber/lo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/iamsync"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/store/spacebcsproject"
)

// spaceTypeTeam represents team space type.
const spaceTypeTeam = "team"

// ServiceError represents service layer errors.
var (
	ErrSpaceNotFound        = errors.New("space not found")
	ErrSpaceAlreadyExists   = errors.New("space already exists")
	ErrInvalidSpaceName     = errors.New("invalid space name format")
	ErrSpaceHasDependencies = errors.New("space has dependencies")
	ErrSpaceDisabled        = errors.New("space is disabled")
)

// namePattern validates space names (lowercase letters, numbers, hyphens).
var namePattern = regexp.MustCompile("^[a-z][a-z0-9-]{1,61}[a-z0-9]$")

// toGRPCError converts service errors to gRPC status errors.
func toGRPCError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, ErrSpaceNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, ErrSpaceAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, ErrInvalidSpaceName):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrSpaceHasDependencies):
		return status.Error(codes.Aborted, err.Error()) // maps to HTTP 409 Conflict
	case errors.Is(err, ErrSpaceDisabled):
		return status.Error(codes.FailedPrecondition, err.Error()) // maps to HTTP 412
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// ServiceOption configures the Service.
type ServiceOption func(*Service)

// WithStore sets the space store for the service.
func WithStore(store space.SpaceStore) ServiceOption {
	return func(s *Service) {
		s.store = store
	}
}

// WithEnvironmentStore sets the environment store for the service.
func WithEnvironmentStore(store environmentstore.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.envStore = store
	}
}

// WithAuthorizer sets the authorizer for permission checks.
func WithAuthorizer(a auth.Authorizer) ServiceOption {
	return func(s *Service) {
		s.authorizer = a
	}
}

// WithGlobalAdminChecker sets the global admin checker.
func WithGlobalAdminChecker(c auth.GlobalAdminChecker) ServiceOption {
	return func(s *Service) {
		s.globalAdminChecker = c
	}
}

// WithComponentInstanceStore sets the component instance store for live count checks.
func WithComponentInstanceStore(store componentstore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.componentStore = store
	}
}

// WithAuditHelper sets the audit helper for recording audit logs.
func WithAuditHelper(h *audithelper.Helper) ServiceOption {
	return func(s *Service) {
		s.auditHelper = h
	}
}

// WithIAMSyncer 注入空间 IAM 同步。创建内建项目时必须已注入，未注入会 panic。
func WithIAMSyncer(syncer *iamsync.Syncer) ServiceOption {
	return func(s *Service) {
		s.iamSyncer = syncer
	}
}

// WithMemberStore sets the member store for member management.
func WithMemberStore(store memberstore.MemberStore) ServiceOption {
	return func(s *Service) {
		s.memberStore = store
	}
}

// WithBusinessClient sets the bk-cmdb business client used for business role checks.
func WithBusinessClient(client BusinessInfoProvider) ServiceOption {
	return func(s *Service) {
		s.businessClient = client
	}
}

// WithBusinessAuthBypass configures whether business-role checks are bypassed.
func WithBusinessAuthBypass(enabled bool) ServiceOption {
	return func(s *Service) {
		s.businessAuthBypass = enabled
	}
}

// WithBCSClient sets the BCS 容器项目客户端。
func WithBCSClient(client bcs.Client) ServiceOption {
	return func(s *Service) {
		s.bcsClient = client
	}
}

// WithBkccClient sets the 蓝鲸 CC 业务搜索客户端。
func WithBkccClient(client bkcc.Client) ServiceOption {
	return func(s *Service) {
		s.bkccClient = client
	}
}

// WithSpaceBcsProjectStore sets the 空间 BCS 项目关联存储。
func WithSpaceBcsProjectStore(store spacebcsproject.Store) ServiceOption {
	return func(s *Service) {
		s.spaceBcsProjectStore = store
	}
}

// WithEnvironmentNumberingStore 设置空间环境编号分配与号段存储。
func WithEnvironmentNumberingStore(store environmentstore.EnvironmentNumberingStore) ServiceOption {
	return func(s *Service) {
		s.numberingStore = store
	}
}

// Service provides space business logic.
type Service struct {
	store                space.SpaceStore
	envStore             environmentstore.EnvironmentStore
	numberingStore       environmentstore.EnvironmentNumberingStore
	componentStore       componentstore.ComponentInstanceStore
	memberStore          memberstore.MemberStore
	businessClient       BusinessInfoProvider
	businessAuthBypass   bool
	authorizer           auth.Authorizer
	globalAdminChecker   auth.GlobalAdminChecker
	auditHelper          *audithelper.Helper
	iamSyncer            *iamsync.Syncer
	bcsClient            bcs.Client
	bkccClient           bkcc.Client
	spaceBcsProjectStore spacebcsproject.Store
}

// NewService creates a new space service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// getUserSpaceIDSet returns a set of space IDs the current user has membership in.
// Returns nil (no restriction) if memberStore is not configured.
func (s *Service) getUserSpaceIDSet(ctx context.Context) (map[string]bool, error) {
	if s.memberStore == nil {
		return nil, nil
	}

	userID := auth.GetUserID(ctx)
	if userID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing user identity")
	}
	if s.isGlobalAdmin(userID) {
		return nil, nil
	}

	members, _, err := s.memberStore.ListByUser(ctx, userID, &memberstore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list user memberships: %v", err)
	}

	idSet := make(map[string]bool, len(members))
	for _, m := range members {
		idSet[m.SpaceID] = true
	}
	return idSet, nil
}

func (s *Service) isGlobalAdmin(userID string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	if s.globalAdminChecker != nil && s.globalAdminChecker.IsGlobalAdmin(userID) {
		return true
	}
	checker, ok := s.authorizer.(auth.GlobalAdminChecker)
	return ok && checker.IsGlobalAdmin(userID)
}

// CreateSpace creates a new space and initializes its owner membership.
func (s *Service) CreateSpace(
	ctx context.Context,
	req *pb.CreateSpaceRequest,
) (_ *pb.CreateSpaceResponse, retErr error) {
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

	operator := auth.GetOperator(ctx)

	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	if !namePattern.MatchString(req.Name) {
		return nil, toGRPCError(
			fmt.Errorf(
				"%w: name must match pattern %s",
				ErrInvalidSpaceName,
				namePattern.String(),
			),
		)
	}

	req.Owner = operator
	if req.Owner == "" {
		return nil, status.Error(codes.InvalidArgument, "owner is required")
	}

	if len(req.Description) > 1024 {
		return nil, status.Error(codes.InvalidArgument, "description exceeds maximum length of 1024 characters")
	}

	if req.BkBizId <= 0 {
		return nil, status.Error(codes.InvalidArgument, "bk_biz_id is required and must be greater than 0")
	}

	if req.Quota != nil {
		if req.Quota.MaxEnvironments <= 0 {
			return nil, status.Error(codes.InvalidArgument, "max_environments must be greater than 0")
		}
		if req.Quota.MaxComponents <= 0 {
			return nil, status.Error(codes.InvalidArgument, "max_components must be greater than 0")
		}
		if req.Quota.MaxMembers <= 0 {
			return nil, status.Error(codes.InvalidArgument, "max_members must be greater than 0")
		}
	}

	managers := lo.Uniq(lo.Filter(req.GetManagers(), func(username string, _ int) bool {
		return strings.TrimSpace(username) != ""
	}))
	if len(managers) == 0 {
		return nil, status.Error(codes.InvalidArgument, "缺少管理员")
	}

	// Initialize audit after basic validation, using name as resource identifier
	opts := makeSpaceAuditOptions("", audithelper.ActionCreate, "", req.Name)
	auditOpts = &opts

	exists, err := s.store.Exists(ctx, req.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check space existence: %v", err)
	}
	if exists {
		return nil, toGRPCError(fmt.Errorf("%w: space with name '%s' already exists", ErrSpaceAlreadyExists, req.Name))
	}

	if err := s.authorizeBusinessAccess(ctx, req.BkBizId, req.Labels); err != nil {
		return nil, err
	}

	spaceModel := &model.Space{
		SpaceID:     idgen.SpaceID(),
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: req.Description,
		Status:      model.StatusActive,
		Owner:       req.Owner,
		Quota: model.SpaceQuota{
			MaxEnvironments: 10,
			MaxComponents:   100,
			MaxMembers:      50,
		},
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0,
			ComponentCount:   0,
			MemberCount:      len(managers),
		},
		Labels: req.Labels,
	}
	spaceModel.CreatedBy = operator
	spaceModel.UpdatedBy = operator

	bizID := int(req.BkBizId)
	spaceModel.BkBizID = &bizID

	if req.Quota != nil {
		spaceModel.Quota.MaxEnvironments = int(req.Quota.MaxEnvironments)
		spaceModel.Quota.MaxComponents = int(req.Quota.MaxComponents)
		spaceModel.Quota.MaxMembers = int(req.Quota.MaxMembers)
	}

	// Update audit opts with generated space ID
	updated := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionCreate, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &updated

	// 不指定 BCS 项目时，bcsProject 为 nil
	bcsProject, err := s.provisionBcsProject(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := s.store.Create(ctx, spaceModel); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create space: %v", err)
	}

	if err := s.bindBcsProject(ctx, operator, spaceModel.SpaceID, bcsProject); err != nil {
		return nil, err
	}

	afterSnap = spaceAuditSnapshot(spaceModel)

	if err := s.createSpaceAdminMembers(ctx, spaceModel.SpaceID, operator, managers); err != nil {
		return nil, err
	}

	if bcsProject != nil && bcsProject.origin == model.SpaceBcsProjectOriginCreated {
		s.iamSyncer.EnsureSpaceIAM(ctx, spaceModel)
	}

	detail := convertModelToSpaceDetail(spaceModel)
	if bcsProject != nil {
		detail.BcsProjectCodes = []string{bcsProject.projectCode}
	}

	return &pb.CreateSpaceResponse{
		Space: detail,
	}, nil
}

func (s *Service) createSpaceAdminMembers(ctx context.Context, spaceID, operator string, managers []string) error {
	records := make([]*model.Member, 0, len(managers))
	for _, username := range managers {
		record := &model.Member{
			SpaceID:  spaceID,
			UserID:   username,
			UserName: username,
			RoleCode: member.RoleSpaceAdmin,
			Scope: model.MemberScope{
				Type:           model.ScopeTypeSpace,
				EnvironmentIDs: nil,
			},
			Status:    model.StatusActive,
			InvitedBy: operator,
		}
		record.CreatedBy = operator
		record.UpdatedBy = operator
		records = append(records, record)
	}
	if err := s.memberStore.BatchCreate(ctx, records); err != nil {
		return status.Errorf(codes.Internal, "failed to create space admin members: %v", err)
	}
	return nil
}

// GetSpace retrieves a space by ID.
func (s *Service) GetSpace(ctx context.Context, req *pb.GetSpaceRequest) (*pb.GetSpaceResponse, error) {
	var spaceModel *model.Space
	var err error

	// Try to get by business ID first
	if req.SpaceId != "" {
		spaceModel, err = s.store.GetBySpaceID(ctx, req.SpaceId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
		}
	}

	// If not found by ID, try by name
	if spaceModel == nil && req.SpaceName != "" {
		spaceModel, err = s.store.GetByName(ctx, req.SpaceName)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get space by name: %v", err)
		}
	}

	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	space, err := s.spaceDetail(ctx, spaceModel)
	if err != nil {
		return nil, err
	}

	return &pb.GetSpaceResponse{
		Space: space,
	}, nil
}

// UpdateSpace updates an existing space.
func (s *Service) UpdateSpace(
	ctx context.Context,
	req *pb.UpdateSpaceRequest,
) (_ *pb.UpdateSpaceResponse, retErr error) {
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

	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		opts := makeSpaceAuditOptions(req.SpaceId, audithelper.ActionUpdate, req.SpaceId, "")
		auditOpts = &opts
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		opts := makeSpaceAuditOptions(req.SpaceId, audithelper.ActionUpdate, req.SpaceId, "")
		auditOpts = &opts
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	opts := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionUpdate, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &opts

	beforeModel := *spaceModel
	beforeSnap = spaceAuditSnapshot(&beforeModel)

	if req.DisplayName != "" {
		spaceModel.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		spaceModel.Description = req.Description
	}
	if req.Owner != "" {
		spaceModel.Owner = req.Owner
	}
	if req.Labels != nil {
		spaceModel.Labels = req.Labels
	}
	spaceModel.UpdatedBy = auth.GetOperator(ctx)
	if req.BkBizId > 0 {
		// 当绑定的业务ID发生变更时，需要校验用户是否有权限绑定新业务
		if spaceModel.BkBizID == nil || *spaceModel.BkBizID != int(req.BkBizId) {
			if err := s.authorizeBusinessAccess(ctx, req.BkBizId, spaceModel.Labels); err != nil {
				return nil, err
			}
		}
		bizID := int(req.BkBizId)
		spaceModel.BkBizID = &bizID
	}

	if err := s.store.Update(ctx, spaceModel); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update space: %v", err)
	}

	if req.GetBcsProject() != nil {
		if err := s.updateSpaceBcsProject(ctx, spaceModel.UpdatedBy, spaceModel, req.GetBcsProject()); err != nil {
			return nil, err
		}
	}

	afterSnap = spaceAuditSnapshot(spaceModel)
	detail, err := s.spaceDetail(ctx, spaceModel)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateSpaceResponse{
		Space: detail,
	}, nil
}

// authorizeBusinessAccess checks whether the current user has the required business role
// to bind the specified bk_biz_id to a space. It is used by both CreateSpace and UpdateSpace.
func (s *Service) authorizeBusinessAccess(ctx context.Context, bkBizId int32, labels map[string]string) error {
	if s.businessAuthBypass {
		return nil
	}
	if s.businessClient == nil {
		return nil
	}

	username := strings.TrimSpace(auth.GetUsername(ctx))
	if username == "" {
		return status.Error(codes.Unauthenticated, "missing username for business authorization")
	}

	bizInfo, err := s.businessClient.GetBusiness(ctx, int64(bkBizId))
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get business info: %v", err)
	}
	if bizInfo == nil {
		return status.Errorf(codes.NotFound, "business %d not found", bkBizId)
	}

	spaceType := resolveSpaceType(labels)
	if isAuthorizedBusinessCreator(spaceType, username, bizInfo) {
		return nil
	}

	return status.Error(codes.PermissionDenied, buildBusinessPermissionDeniedMessage(spaceType))
}

func resolveSpaceType(labels map[string]string) string {
	spaceType := strings.ToLower(strings.TrimSpace(labels["type"]))
	switch spaceType {
	case spaceTypeTeam:
		return spaceTypeTeam
	default:
		return "personal"
	}
}

func isAuthorizedBusinessCreator(spaceType, username string, bizInfo *BusinessInfo) bool {
	if containsBusinessRoleUser(bizInfo.BkBizMaintainer, username) {
		return true
	}
	if spaceType == spaceTypeTeam {
		return false
	}
	return containsBusinessRoleUser(bizInfo.BkBizProductor, username) ||
		containsBusinessRoleUser(bizInfo.BkBizDeveloper, username) ||
		containsBusinessRoleUser(bizInfo.BkBizTester, username)
}

func containsBusinessRoleUser(roleUsers, username string) bool {
	for _, item := range strings.Split(roleUsers, ",") {
		if strings.TrimSpace(item) == username {
			return true
		}
	}
	return false
}

func buildBusinessPermissionDeniedMessage(spaceType string) string {
	if spaceType == spaceTypeTeam {
		return "团队空间仅允许业务运维人员创建"
	}
	return "个人空间仅允许业务运维、产品、开发、测试人员创建"
}

// DeleteSpace deletes a space.
// This method bypasses AuthWrapper and performs its own authorization:
// only the space owner or users with space:delete permission can delete.
func (s *Service) DeleteSpace(ctx context.Context, req *pb.DeleteSpaceRequest) (retErr error) {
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

	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		opts := makeSpaceAuditOptions(req.SpaceId, audithelper.ActionDelete, req.SpaceId, "")
		auditOpts = &opts
		return status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		opts := makeSpaceAuditOptions(req.SpaceId, audithelper.ActionDelete, req.SpaceId, "")
		auditOpts = &opts
		return toGRPCError(ErrSpaceNotFound)
	}

	opts := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionDelete, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &opts
	beforeSnap = spaceAuditSnapshot(spaceModel)

	operatorID := auth.GetUserID(ctx)
	isOwner := operatorID != "" && operatorID == spaceModel.Owner
	if !isOwner {
		if err := auth.Authorize(ctx, s.authorizer, req.SpaceId, auth.PermSpaceDelete, "space", ""); err != nil {
			return status.Error(codes.PermissionDenied, "PERMISSION_DENIED")
		}
	}

	if !req.Force {
		// Use live component count if componentStore is available (avoids stale cache)
		componentCount := spaceModel.Statistics.ComponentCount
		if s.componentStore != nil {
			if liveCount, err := s.componentStore.CountBySpace(ctx, req.SpaceId); err == nil {
				componentCount = int(liveCount)
			}
		}

		var deps []string
		if spaceModel.Statistics.EnvironmentCount > 0 {
			deps = append(deps, fmt.Sprintf("%d 个环境", spaceModel.Statistics.EnvironmentCount))
		}
		if componentCount > 0 {
			deps = append(deps, fmt.Sprintf("%d 个组件", componentCount))
		}
		if spaceModel.Statistics.MemberCount > 1 {
			deps = append(deps, fmt.Sprintf("%d 个成员", spaceModel.Statistics.MemberCount))
		}
		if len(deps) > 0 {
			return toGRPCError(fmt.Errorf("%w: 空间下仍存在 %s，请先清理后再删除",
				ErrSpaceHasDependencies,
				strings.Join(deps, "、")))
		}
	}

	// Delete space
	if err := s.store.DeleteBySpaceID(ctx, req.SpaceId); err != nil {
		return status.Errorf(codes.Internal, "failed to delete space: %v", err)
	}

	return nil
}

// ListSpaces lists spaces the current user has access to.
func (s *Service) ListSpaces(ctx context.Context, req *pb.ListSpacesRequest) (*pb.ListSpacesResponse, error) {
	opts := &space.ListOptions{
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

	// Apply filters
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Owner != "" {
		opts.Filters["owner"] = req.Owner
	}
	if req.BkBizId > 0 {
		opts.Filters["bk_biz_id"] = req.BkBizId
	}
	if req.Name != "" {
		opts.Filters["name"] = req.Name
	}

	// Build order by
	if req.SortBy != "" {
		direction := "desc"
		if req.SortOrder == "asc" {
			direction = "asc"
		}
		opts.OrderBy = req.SortBy + " " + direction
	}

	spaces, total, err := s.store.List(ctx, opts)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list spaces: %v", err)
	}

	// Filter by user membership
	allowedIDs, err := s.getUserSpaceIDSet(ctx)
	if err != nil {
		return nil, err
	}

	protoSpaces := make([]*pb.Space, 0, len(spaces))
	for _, sp := range spaces {
		if allowedIDs != nil && !allowedIDs[sp.SpaceID] {
			continue
		}
		protoSpaces = append(protoSpaces, convertModelToSpace(sp))
	}

	filteredTotal := int32(total)
	if allowedIDs != nil {
		filteredTotal = int32(len(protoSpaces))
	}

	return &pb.ListSpacesResponse{
		Spaces:   protoSpaces,
		Total:    filteredTotal,
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// EnableSpace enables a space.
func (s *Service) EnableSpace(
	ctx context.Context,
	req *pb.EnableSpaceRequest,
) (_ *pb.EnableSpaceResponse, retErr error) {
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

	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	opts := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionEnable, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &opts
	beforeSnap = spaceAuditSnapshot(spaceModel)

	if err := s.store.UpdateStatusBySpaceID(ctx, req.SpaceId, model.StatusActive); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to enable space: %v", err)
	}

	spaceModel.Status = model.StatusActive
	afterSnap = spaceAuditSnapshot(spaceModel)
	detail, err := s.spaceDetail(ctx, spaceModel)
	if err != nil {
		return nil, err
	}
	return &pb.EnableSpaceResponse{
		Space: detail,
	}, nil
}

// DisableSpace disables a space.
func (s *Service) DisableSpace(
	ctx context.Context,
	req *pb.DisableSpaceRequest,
) (_ *pb.DisableSpaceResponse, retErr error) {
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

	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	opts := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionDisable, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &opts
	beforeSnap = spaceAuditSnapshot(spaceModel)

	// Cascade disable environments if requested and envStore is available
	affectedEnvs := int32(0)
	if req.Cascade && s.envStore != nil {
		envs, _, err := s.envStore.ListBySpace(ctx, req.SpaceId, nil)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to list environments: %v", err)
		}

		for _, env := range envs {
			if err := s.envStore.UpdateStatus(ctx, env.ID, model.StatusDisabled); err != nil {
				return nil, status.Errorf(
					codes.Internal,
					"failed to disable environment %s: %v",
					env.EnvironmentID,
					err,
				)
			}
			affectedEnvs++
		}
	}

	if err := s.store.UpdateStatusBySpaceID(ctx, req.SpaceId, model.StatusDisabled); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to disable space: %v", err)
	}

	spaceModel.Status = model.StatusDisabled
	afterSnap = spaceAuditSnapshot(spaceModel)
	detail, err := s.spaceDetail(ctx, spaceModel)
	if err != nil {
		return nil, err
	}
	return &pb.DisableSpaceResponse{
		Space:                detail,
		AffectedEnvironments: affectedEnvs,
	}, nil
}

// UpdateSpaceQuota updates space quota.
func (s *Service) UpdateSpaceQuota(
	ctx context.Context,
	req *pb.UpdateSpaceQuotaRequest,
) (_ *pb.UpdateSpaceQuotaResponse, retErr error) {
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

	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	if req.Quota == nil {
		return nil, status.Error(codes.InvalidArgument, "quota is required")
	}

	// Validate quota values
	if req.Quota.MaxEnvironments <= 0 {
		return nil, status.Error(codes.InvalidArgument, "max_environments must be greater than 0")
	}
	if req.Quota.MaxComponents <= 0 {
		return nil, status.Error(codes.InvalidArgument, "max_components must be greater than 0")
	}
	if req.Quota.MaxMembers <= 0 {
		return nil, status.Error(codes.InvalidArgument, "max_members must be greater than 0")
	}

	opts := makeSpaceAuditOptions(spaceModel.SpaceID, audithelper.ActionUpdateQuota, spaceModel.SpaceID, spaceModel.Name)
	auditOpts = &opts
	beforeSnap = spaceAuditSnapshot(spaceModel)

	if err := s.store.UpdateQuotaBySpaceID(ctx, req.SpaceId,
		int(req.Quota.MaxEnvironments),
		int(req.Quota.MaxComponents),
		int(req.Quota.MaxMembers),
	); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update quota: %v", err)
	}

	spaceModel.Quota.MaxEnvironments = int(req.Quota.MaxEnvironments)
	spaceModel.Quota.MaxComponents = int(req.Quota.MaxComponents)
	spaceModel.Quota.MaxMembers = int(req.Quota.MaxMembers)

	afterSnap = spaceAuditSnapshot(spaceModel)
	detail, err := s.spaceDetail(ctx, spaceModel)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateSpaceQuotaResponse{
		Space: detail,
	}, nil
}

// GetSpaceStatistics gets space statistics.
func (s *Service) GetSpaceStatistics(
	ctx context.Context,
	req *pb.GetSpaceStatisticsRequest,
) (*pb.GetSpaceStatisticsResponse, error) {
	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	return &pb.GetSpaceStatisticsResponse{
		SpaceId: spaceModel.SpaceID,
		Statistics: &pb.SpaceStatistics{
			EnvironmentCount: int32(spaceModel.Statistics.EnvironmentCount),
			ComponentCount:   int32(spaceModel.Statistics.ComponentCount),
			MemberCount:      int32(spaceModel.Statistics.MemberCount),
		},
		RefreshedAt: timestamppb.Now(),
	}, nil
}

// CheckSpaceQuota checks space quota.
func (s *Service) CheckSpaceQuota(
	ctx context.Context,
	req *pb.CheckSpaceQuotaRequest,
) (*pb.CheckSpaceQuotaResponse, error) {
	spaceModel, err := s.store.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	if spaceModel.Status == model.StatusDisabled {
		return nil, toGRPCError(ErrSpaceDisabled)
	}

	var current, limit int32
	switch req.ResourceType {
	case "environment":
		current = int32(spaceModel.Statistics.EnvironmentCount)
		limit = int32(spaceModel.Quota.MaxEnvironments)
	case "component":
		current = int32(spaceModel.Statistics.ComponentCount)
		limit = int32(spaceModel.Quota.MaxComponents)
	case "member":
		current = int32(spaceModel.Statistics.MemberCount)
		limit = int32(spaceModel.Quota.MaxMembers)
	default:
		return nil, status.Errorf(codes.InvalidArgument, "unknown resource type: %s", req.ResourceType)
	}

	remaining := limit - current
	allowed := remaining >= req.Increment

	return &pb.CheckSpaceQuotaResponse{
		Allowed:   allowed,
		Current:   current,
		Limit:     limit,
		Remaining: remaining,
	}, nil
}

func (s *Service) spaceDetail(ctx context.Context, m *model.Space) (*pb.SpaceDetail, error) {
	detail := convertModelToSpaceDetail(m)
	if err := s.attachBoundBcsProject(ctx, detail); err != nil {
		return nil, err
	}
	return detail, nil
}

func convertModelToSpaceDetail(m *model.Space) *pb.SpaceDetail {
	var bkBizID int32
	if m.BkBizID != nil {
		bkBizID = int32(*m.BkBizID)
	}

	return &pb.SpaceDetail{
		Id:          fmt.Sprintf("%d", m.ID),
		SpaceId:     m.SpaceID,
		Name:        m.Name,
		DisplayName: m.DisplayName,
		Description: m.Description,
		Status:      m.Status,
		Owner:       m.Owner,
		BkBizId:     bkBizID,
		Quota: &pb.SpaceQuota{
			MaxEnvironments: int32(m.Quota.MaxEnvironments),
			MaxComponents:   int32(m.Quota.MaxComponents),
			MaxMembers:      int32(m.Quota.MaxMembers),
		},
		Statistics: &pb.SpaceStatistics{
			EnvironmentCount: int32(m.Statistics.EnvironmentCount),
			ComponentCount:   int32(m.Statistics.ComponentCount),
			MemberCount:      int32(m.Statistics.MemberCount),
		},
		Labels:    m.Labels,
		CreatedBy: m.CreatedBy,
		UpdatedBy: m.UpdatedBy,
		CreatedAt: timestamppb.New(m.CreatedAt),
		UpdatedAt: timestamppb.New(m.UpdatedAt),
	}
}

func convertModelToSpace(m *model.Space) *pb.Space {
	d := convertModelToSpaceDetail(m)
	return &pb.Space{
		Id:          d.Id,
		SpaceId:     d.SpaceId,
		Name:        d.Name,
		DisplayName: d.DisplayName,
		Description: d.Description,
		Status:      d.Status,
		Owner:       d.Owner,
		BkBizId:     d.BkBizId,
		Quota:       d.Quota,
		Statistics:  d.Statistics,
		Labels:      d.Labels,
		CreatedBy:   d.CreatedBy,
		UpdatedBy:   d.UpdatedBy,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}
