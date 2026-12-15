package space

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func (s *Service) requireNumberingStore() error {
	if s.numberingStore == nil {
		return status.Error(codes.Internal, "environment numbering store is not configured")
	}
	return nil
}

func (s *Service) requireGlobalAdminForNumbering(ctx context.Context) (string, error) {
	userID := strings.TrimSpace(auth.GetUserID(ctx))
	if userID == "" {
		return "", status.Error(codes.Unauthenticated, "missing user identity")
	}
	if !s.isGlobalAdmin(userID) {
		return "", status.Error(codes.PermissionDenied, "仅平台管理员可管理空间环境编号配置与号段")
	}
	return userID, nil
}

func (s *Service) resolveSpaceForNumbering(ctx context.Context, spaceID string) (*model.Space, error) {
	spaceID = strings.TrimSpace(spaceID)
	if spaceID == "" {
		return nil, status.Error(codes.InvalidArgument, "space_id is required")
	}
	sp, err := s.store.GetBySpaceID(ctx, spaceID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if sp == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}
	return sp, nil
}

func mapNumberingStoreError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, environmentstore.ErrNumberingInvalidArgument),
		errors.Is(err, environmentstore.ErrNumberingCountExceedsLimit):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, environmentstore.ErrNumberingRangeOverlap):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, environmentstore.ErrNumberingRangeNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, environmentstore.ErrNumberingSpaceDisabled):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, environmentstore.ErrNumberingResourceExhausted):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return status.Errorf(codes.Internal, "environment numbering operation failed: %v", err)
	}
}

func spaceNumberingConfigToProto(
	cfg *model.SpaceEnvironmentNumbering,
	canManage bool,
) *pb.SpaceNumberingConfig {
	if cfg == nil {
		return nil
	}
	out := &pb.SpaceNumberingConfig{
		SpaceId:         cfg.SpaceID,
		Enabled:         cfg.Enabled,
		MaxCount:        int32(cfg.MaxCount),
		CooldownSeconds: int32(cfg.CooldownSeconds),
		ExternalScope:   cfg.ExternalScope,
		UpdatedBy:       cfg.UpdatedBy,
		CanManage:       canManage,
	}
	if !cfg.UpdatedAt.IsZero() {
		out.UpdatedAt = timestamppb.New(cfg.UpdatedAt)
	}
	return out
}

func spaceNumberRangeToProto(ro environmentstore.NumberRangeOverview) *pb.SpaceNumberRange {
	r := ro.Range
	if r == nil {
		return nil
	}
	out := &pb.SpaceNumberRange{
		RangeId:                r.RangeID,
		SpaceId:                r.SpaceID,
		StartNumber:            int32(r.StartNumber),
		EndNumber:              int32(r.EndNumber),
		Enabled:                r.Enabled,
		VerificationNote:       r.VerificationNote,
		TotalCount:             ro.TotalCount,
		AllocatedCount:         ro.AllocatedCount,
		CoolingCount:           ro.CoolingCount,
		RemainingCount:         ro.RemainingCount,
		MaxContiguousAvailable: ro.MaxContiguousAvailable,
		CreatedBy:              r.CreatedBy,
		UpdatedBy:              r.UpdatedBy,
	}
	if !r.CreatedAt.IsZero() {
		out.CreatedAt = timestamppb.New(r.CreatedAt)
	}
	if !r.UpdatedAt.IsZero() {
		out.UpdatedAt = timestamppb.New(r.UpdatedAt)
	}
	return out
}

func findRangeOverview(
	ranges []environmentstore.NumberRangeOverview,
	rangeID string,
	fallback *model.EnvironmentNumberRange,
) environmentstore.NumberRangeOverview {
	for _, ro := range ranges {
		if ro.Range != nil && ro.Range.RangeID == rangeID {
			return ro
		}
	}
	if fallback == nil {
		return environmentstore.NumberRangeOverview{}
	}
	total := fallback.TotalCount()
	return environmentstore.NumberRangeOverview{
		Range:                  fallback,
		TotalCount:             total,
		RemainingCount:         total,
		MaxContiguousAvailable: total,
	}
}

func spaceNumberingSummaryToProto(s environmentstore.SpaceNumberingSummary) *pb.SpaceNumberingSummary {
	return &pb.SpaceNumberingSummary{
		TotalCount:             s.TotalCount,
		AllocatedCount:         s.AllocatedCount,
		CoolingCount:           s.CoolingCount,
		RemainingCount:         s.RemainingCount,
		MaxContiguousAvailable: s.MaxContiguousAvailable,
	}
}

// GetSpaceNumbering 查询空间环境编号配置、号段列表及容量汇总（允许空间成员/空间管理员只读查看）。
func (s *Service) GetSpaceNumbering(
	ctx context.Context,
	req *pb.GetSpaceNumberingRequest,
) (*pb.GetSpaceNumberingResponse, error) {
	if err := s.requireNumberingStore(); err != nil {
		return nil, err
	}
	sp, err := s.resolveSpaceForNumbering(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}
	overview, err := s.numberingStore.GetSpaceOverview(ctx, sp.SpaceID)
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}

	canManage := s.isGlobalAdmin(auth.GetUserID(ctx))
	ranges := make([]*pb.SpaceNumberRange, 0, len(overview.Ranges))
	for _, r := range overview.Ranges {
		ranges = append(ranges, spaceNumberRangeToProto(r))
	}
	return &pb.GetSpaceNumberingResponse{
		Config:  spaceNumberingConfigToProto(overview.Config, canManage),
		Ranges:  ranges,
		Summary: spaceNumberingSummaryToProto(overview.Summary),
	}, nil
}

// UpdateSpaceNumbering 更新空间环境编号开关、单环境上限与外部系统范围说明（仅平台管理员）。
func (s *Service) UpdateSpaceNumbering(
	ctx context.Context,
	req *pb.UpdateSpaceNumberingRequest,
) (_ *pb.UpdateSpaceNumberingResponse, retErr error) {
	if err := s.requireNumberingStore(); err != nil {
		return nil, err
	}
	operator, err := s.requireGlobalAdminForNumbering(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := s.resolveSpaceForNumbering(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}

	var beforeSnap, afterSnap any
	auditOpts := audithelper.RecordOptions{
		SpaceID:      sp.SpaceID,
		Category:     audithelper.CategorySpace,
		Action:       audithelper.ActionUpdate,
		ResourceType: audithelper.ResourceTypeNumbering,
		ResourceID:   sp.SpaceID,
		ResourceName: sp.Name,
	}
	defer func() {
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, auditOpts, retErr, beforeSnap, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, auditOpts, beforeSnap, afterSnap)
		}
	}()

	prevCfg, _ := s.numberingStore.GetSpaceConfig(ctx, sp.SpaceID)
	if prevCfg != nil {
		beforeSnap = map[string]any{
			"enabled":          prevCfg.Enabled,
			"max_count":        prevCfg.MaxCount,
			"cooldown_seconds": prevCfg.CooldownSeconds,
			"external_scope":   prevCfg.ExternalScope,
		}
	}

	var cooldownPtr *int
	if req.CooldownSeconds != nil {
		v := int(req.GetCooldownSeconds())
		cooldownPtr = &v
	}

	updated, err := s.numberingStore.UpsertSpaceConfig(ctx, environmentstore.UpdateSpaceNumberingParams{
		SpaceID:         sp.SpaceID,
		Enabled:         req.GetEnabled(),
		MaxCount:        int(req.GetMaxCount()),
		CooldownSeconds: cooldownPtr,
		ExternalScope:   req.GetExternalScope(),
		UpdatedBy:       operator,
	})
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}

	afterSnap = map[string]any{
		"enabled":          updated.Enabled,
		"max_count":        updated.MaxCount,
		"cooldown_seconds": updated.CooldownSeconds,
		"external_scope":   updated.ExternalScope,
	}
	return &pb.UpdateSpaceNumberingResponse{
		Config: spaceNumberingConfigToProto(updated, true),
	}, nil
}

// CreateSpaceNumberRange 在空间下追加新的专用环境号段（仅平台管理员）。
func (s *Service) CreateSpaceNumberRange(
	ctx context.Context,
	req *pb.CreateSpaceNumberRangeRequest,
) (_ *pb.CreateSpaceNumberRangeResponse, retErr error) {
	if err := s.requireNumberingStore(); err != nil {
		return nil, err
	}
	operator, err := s.requireGlobalAdminForNumbering(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := s.resolveSpaceForNumbering(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}

	var afterSnap any
	auditOpts := audithelper.RecordOptions{
		SpaceID:      sp.SpaceID,
		Category:     audithelper.CategorySpace,
		Action:       audithelper.ActionCreate,
		ResourceType: audithelper.ResourceTypeNumberRange,
		ResourceID:   sp.SpaceID,
		ResourceName: sp.Name,
	}
	defer func() {
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, auditOpts, retErr, nil, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, auditOpts, nil, afterSnap)
		}
	}()

	created, err := s.numberingStore.CreateRange(ctx, environmentstore.CreateNumberRangeParams{
		SpaceID:          sp.SpaceID,
		StartNumber:      int64(req.GetStartNumber()),
		EndNumber:        int64(req.GetEndNumber()),
		VerificationNote: req.GetVerificationNote(),
		Operator:         operator,
	})
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}
	auditOpts.ResourceID = created.RangeID
	afterSnap = map[string]any{
		"range_id":          created.RangeID,
		"start_number":      created.StartNumber,
		"end_number":        created.EndNumber,
		"verification_note": created.VerificationNote,
	}

	overview, err := s.numberingStore.GetSpaceOverview(ctx, sp.SpaceID)
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}
	rangeOverview := findRangeOverview(overview.Ranges, created.RangeID, created)
	return &pb.CreateSpaceNumberRangeResponse{
		Range:   spaceNumberRangeToProto(rangeOverview),
		Summary: spaceNumberingSummaryToProto(overview.Summary),
	}, nil
}

// UpdateSpaceNumberRange 暂停或恢复空间下的指定号段（仅平台管理员）。
func (s *Service) UpdateSpaceNumberRange(
	ctx context.Context,
	req *pb.UpdateSpaceNumberRangeRequest,
) (_ *pb.UpdateSpaceNumberRangeResponse, retErr error) {
	if err := s.requireNumberingStore(); err != nil {
		return nil, err
	}
	operator, err := s.requireGlobalAdminForNumbering(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := s.resolveSpaceForNumbering(ctx, req.GetSpaceId())
	if err != nil {
		return nil, err
	}

	rangeID := strings.TrimSpace(req.GetRangeId())
	action := audithelper.ActionDisable
	if req.GetEnabled() {
		action = audithelper.ActionEnable
	}
	var afterSnap any
	auditOpts := audithelper.RecordOptions{
		SpaceID:      sp.SpaceID,
		Category:     audithelper.CategorySpace,
		Action:       action,
		ResourceType: audithelper.ResourceTypeNumberRange,
		ResourceID:   rangeID,
		ResourceName: sp.Name,
	}
	defer func() {
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, auditOpts, retErr, nil, afterSnap)
		} else {
			s.auditHelper.RecordSuccess(ctx, auditOpts, nil, afterSnap)
		}
	}()

	updated, err := s.numberingStore.SetRangeEnabled(ctx, sp.SpaceID, rangeID, req.GetEnabled(), operator)
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}

	overview, err := s.numberingStore.GetSpaceOverview(ctx, sp.SpaceID)
	if err != nil {
		return nil, mapNumberingStoreError(err)
	}
	rangeOverview := findRangeOverview(overview.Ranges, updated.RangeID, updated)
	afterSnap = map[string]any{
		"range_id":                 updated.RangeID,
		"enabled":                  updated.Enabled,
		"remaining_count":          rangeOverview.RemainingCount,
		"max_contiguous_available": rangeOverview.MaxContiguousAvailable,
	}
	return &pb.UpdateSpaceNumberRangeResponse{
		Range:   spaceNumberRangeToProto(rangeOverview),
		Summary: spaceNumberingSummaryToProto(overview.Summary),
	}, nil
}
