package space

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/samber/lo"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	bcsCreatePollInterval = 2 * time.Second
	// 须短于前端创建空间超时（110s），否则浏览器会先 cancel，走不到 DeadlineExceeded。
	bcsCreatePollTimeout = 90 * time.Second
)

type resolvedBcsProject struct {
	projectID   string
	projectCode string
	projectName string
	origin      string
}

// ListAuthorizedBcsProjects 列出当前用户在指定 CC 业务下有权限的 BCS 容器项目。
//
// 本方法不做空间维度鉴权（创建空间时还没有 spaceId）：结果的可见范围由 BCS 按
// X-Bcs-Username 过滤保证，只会返回调用者本就有权访问的项目。若将来改为以应用
// 身份查询 BCS，必须在此补上业务维度鉴权，否则会变成越权枚举。
func (s *Service) ListAuthorizedBcsProjects(
	ctx context.Context,
	req *pb.ListAuthorizedBcsProjectsRequest,
) (*pb.ListAuthorizedBcsProjectsResponse, error) {
	if req.GetBkBizId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "bk_biz_id is required and must be greater than 0")
	}

	bkBizID := strconv.Itoa(int(req.GetBkBizId()))
	// 支持按 projectCode 精确查询单项目，绕过上游 authorized_projects 全量列表超限问题。
	if projectCode := strings.TrimSpace(req.GetProjectCode()); projectCode != "" {
		p, err := s.bcsClient.GetProject(ctx, projectCode)
		if err != nil {
			switch {
			case errors.Is(err, bcs.ErrProjectNotFound):
				return nil, status.Errorf(codes.NotFound, "未找到 BCS 项目 %s", projectCode)
			case errors.Is(err, bcs.ErrProjectViewDenied):
				return nil, status.Errorf(codes.PermissionDenied, "无权查看 BCS 项目 %s", projectCode)
			default:
				return nil, grpcErrorFromExtAPI(err, "查询 BCS 项目")
			}
		}
		if p == nil || p.BkBizID != bkBizID {
			return nil, status.Errorf(codes.PermissionDenied, "BCS 项目 %s 不属于当前所选业务（%d）", projectCode, req.GetBkBizId())
		}
		return &pb.ListAuthorizedBcsProjectsResponse{
			Projects: []*pb.BcsProject{
				{
					ProjectId:   p.ID,
					ProjectCode: p.Code,
					ProjectName: p.Name,
				},
			},
		}, nil
	}

	projects, err := s.bcsClient.ListAuthorizedProjects(ctx)
	if err != nil {
		return nil, grpcErrorFromExtAPI(err, "查询 BCS 项目")
	}

	return &pb.ListAuthorizedBcsProjectsResponse{
		Projects: lo.FilterMap(projects, func(p bcs.Project, _ int) (*pb.BcsProject, bool) {
			if p.BkBizID != bkBizID {
				return nil, false
			}
			return &pb.BcsProject{
				ProjectId:   p.ID,
				ProjectCode: p.Code,
				ProjectName: p.Name,
			}, true
		}),
	}, nil
}

// provisionBcsProject 备好待落库的 BCS 关联。
// 省略 bcsProject：不关联。bind：校验已有项目。create：新建项目并轮询回查 project_id。
func (s *Service) provisionBcsProject(ctx context.Context, req *pb.CreateSpaceRequest) (*resolvedBcsProject, error) {
	return s.provisionBcsProjectSpec(ctx, req.GetBkBizId(), req.GetBcsProject())
}

func (s *Service) provisionBcsProjectSpec(
	ctx context.Context,
	bkBizID int32,
	spec *pb.CreateSpaceBcsProject,
) (*resolvedBcsProject, error) {
	if spec == nil {
		return nil, nil
	}
	switch spec.GetSourceType() {
	case "create":
		return s.createBcsProject(ctx, bkBizID, spec)
	case "bind":
		return s.resolveExistingBcsProject(ctx, bkBizID, strings.TrimSpace(spec.GetProjectCode()))
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid bcsProject.sourceType")
	}
}

// updateSpaceBcsProject 在更新空间时补绑或更换关联的 BCS 容器项目。
// 更换时校验空间下是否存在已绑定旧项目的环境，避免破坏既有部署上下文。
func (s *Service) updateSpaceBcsProject(
	ctx context.Context,
	operator string,
	spaceModel *model.Space,
	spec *pb.CreateSpaceBcsProject,
) error {
	if spec == nil {
		return nil
	}
	if spaceModel.BkBizID == nil || *spaceModel.BkBizID <= 0 {
		return status.Error(codes.FailedPrecondition, "空间尚未绑定 CC 业务，无法关联 BCS 项目")
	}
	if s.spaceBcsProjectStore == nil {
		return status.Error(codes.Internal, "BCS 项目关联存储未初始化")
	}

	existingBindings, err := s.spaceBcsProjectStore.ListBySpaceID(ctx, spaceModel.SpaceID)
	if err != nil {
		return status.Errorf(codes.Internal, "查询空间已绑定 BCS 项目失败: %v", err)
	}

	targetCode := strings.TrimSpace(spec.GetProjectCode())
	if spec.GetSourceType() == "bind" && len(existingBindings) == 1 && existingBindings[0].ProjectCode == targetCode {
		return nil
	}

	if len(existingBindings) > 0 {
		if err := s.ensureNoEnvUsingBcsProjects(ctx, spaceModel.SpaceID, existingBindings); err != nil {
			return err
		}
	}

	if spec.GetSourceType() == "create" {
		created, err := s.spaceBcsProjectStore.GetCreatedBySpaceID(ctx, spaceModel.SpaceID)
		if err != nil {
			return status.Errorf(codes.Internal, "查询空间内建 BCS 项目失败: %v", err)
		}
		if created != nil {
			return status.Errorf(codes.AlreadyExists, "当前空间已创建过内建 BCS 项目（%s），不支持重复新建", created.ProjectCode)
		}
	}

	resolved, err := s.provisionBcsProjectSpec(ctx, int32(*spaceModel.BkBizID), spec)
	if err != nil {
		return err
	}

	if len(existingBindings) > 0 {
		if err := s.spaceBcsProjectStore.DeleteBySpaceID(ctx, spaceModel.SpaceID); err != nil {
			return status.Errorf(codes.Internal, "清理原 BCS 项目绑定失败: %v", err)
		}
	}

	if err := s.bindBcsProject(ctx, operator, spaceModel.SpaceID, resolved); err != nil {
		return err
	}

	if resolved != nil && resolved.origin == model.SpaceBcsProjectOriginCreated && s.iamSyncer != nil {
		s.iamSyncer.EnsureSpaceIAM(ctx, spaceModel)
	}
	return nil
}

func (s *Service) ensureNoEnvUsingBcsProjects(
	ctx context.Context,
	spaceID string,
	bindings []*model.SpaceBcsProject,
) error {
	if s.envStore == nil || len(bindings) == 0 {
		return nil
	}
	boundCodes := make(map[string]struct{}, len(bindings))
	for _, b := range bindings {
		if b.ProjectCode != "" {
			boundCodes[b.ProjectCode] = struct{}{}
		}
	}
	if len(boundCodes) == 0 {
		return nil
	}

	const pageSize = 200
	for page := 1; ; page++ {
		envs, total, err := s.envStore.ListBySpace(ctx, spaceID, &environmentstore.ListOptions{
			Page:     page,
			PageSize: pageSize,
		})
		if err != nil {
			return status.Errorf(codes.Internal, "校验空间环境 BCS 绑定失败: %v", err)
		}
		for _, env := range envs {
			if _, used := boundCodes[env.BcsProjectCode]; used {
				return status.Errorf(
					codes.FailedPrecondition,
					"空间下已有环境（%s）使用 BCS 项目 %s，暂不支持更换，请先清理相关环境",
					env.Name,
					env.BcsProjectCode,
				)
			}
		}
		if int64(page*pageSize) >= total || len(envs) < pageSize {
			break
		}
	}
	return nil
}

func (s *Service) createBcsProject(
	ctx context.Context,
	bkBizID int32,
	spec *pb.CreateSpaceBcsProject,
) (*resolvedBcsProject, error) {
	projectCode := spec.GetProjectCode()
	if projectCode == "" {
		return nil, status.Error(codes.InvalidArgument, "bcsProject.projectCode is required")
	}

	existing, err := s.bcsClient.GetProject(ctx, projectCode)
	switch {
	case err == nil:
		return nil, status.Errorf(codes.AlreadyExists, "BCS 项目 %s 已存在", existing.Code)
	case errors.Is(err, bcs.ErrProjectViewDenied):
		return nil, status.Errorf(codes.AlreadyExists, "BCS 项目 %s 已存在", projectCode)
	case !errors.Is(err, bcs.ErrProjectNotFound):
		return nil, grpcErrorFromExtAPI(err, "查询 BCS 项目")
	}

	// 创建项目
	if err := s.bcsClient.CreateProject(ctx, &bcs.CreateProjectRequest{
		ProjectCode: projectCode,
		ProjectName: spec.GetProjectName(),
		BkBizID:     strconv.Itoa(int(bkBizID)),
	}); err != nil {
		if errors.Is(err, bcs.ErrCreateUnimplemented) {
			return nil, status.Error(codes.Unimplemented, "新建 BCS 项目暂未开放")
		}
		return nil, grpcErrorFromExtAPI(err, "创建 BCS 项目")
	}

	project, err := s.waitForCreatedBcsProject(ctx, projectCode)
	if err != nil {
		return nil, err
	}
	if err := s.bcsClient.UpdateProject(ctx, &bcs.UpdateProjectRequest{
		ProjectID: project.ID,
		BkBizID:   strconv.Itoa(int(bkBizID)),
	}); err != nil {
		applog.FromContext(ctx).Warn("绑定 BCS 项目业务并启用容器失败",
			zap.String("project_id", project.ID),
			zap.String("project_code", project.Code),
			zap.Int32("bk_biz_id", bkBizID),
			zap.Error(err))
	}
	return &resolvedBcsProject{
		projectID:   project.ID,
		projectCode: project.Code,
		projectName: project.Name,
		origin:      model.SpaceBcsProjectOriginCreated,
	}, nil
}

func (s *Service) waitForCreatedBcsProject(ctx context.Context, projectCode string) (*bcs.Project, error) {
	ctx, cancel := context.WithTimeout(ctx, bcsCreatePollTimeout)
	defer cancel()

	ticker := time.NewTicker(bcsCreatePollInterval)
	defer ticker.Stop()

	var lastErr error
	for {
		project, err := s.bcsClient.GetProject(ctx, projectCode)
		if err == nil {
			return project, nil
		}
		lastErr = err
		// 创建人通常已有查看权限；轮询到 ViewDenied 是同步窗口内尚未可读，按未就绪处理，不打 Warn。
		if !errors.Is(err, bcs.ErrProjectNotFound) && !errors.Is(err, bcs.ErrProjectViewDenied) {
			applog.FromContext(ctx).Warn("轮询 BCS 项目失败",
				zap.String("project_code", projectCode),
				zap.Error(err))
		}

		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, status.FromContextError(ctx.Err()).Err()
			}
			return nil, status.Errorf(codes.DeadlineExceeded, "轮询 BCS 项目超时: %v", lastErr)
		case <-ticker.C:
		}
	}
}

func (s *Service) resolveExistingBcsProject(
	ctx context.Context,
	bkBizID int32,
	projectCode string,
) (*resolvedBcsProject, error) {
	if projectCode == "" {
		return nil, status.Error(codes.InvalidArgument, "bcsProject.projectCode is required")
	}

	p, err := s.bcsClient.GetProject(ctx, projectCode)
	if err != nil {
		if errors.Is(err, bcs.ErrProjectNotFound) || errors.Is(err, bcs.ErrProjectViewDenied) {
			return nil, status.Error(codes.PermissionDenied, "no permission to bind the BCS project")
		}
		return nil, grpcErrorFromExtAPI(err, "查询 BCS 项目")
	}
	if p == nil || p.BkBizID != strconv.Itoa(int(bkBizID)) {
		return nil, status.Error(codes.PermissionDenied, "no permission to bind the BCS project")
	}
	return &resolvedBcsProject{
		projectID:   p.ID,
		projectCode: p.Code,
		projectName: p.Name,
		origin:      model.SpaceBcsProjectOriginExisting,
	}, nil
}

func (s *Service) bindBcsProject(ctx context.Context, operator, spaceID string, resolved *resolvedBcsProject) error {
	if resolved == nil {
		return nil
	}
	binding := &model.SpaceBcsProject{
		SpaceID:     spaceID,
		ProjectCode: resolved.projectCode,
		ProjectID:   resolved.projectID,
		ProjectName: resolved.projectName,
		Origin:      resolved.origin,
	}
	binding.CreatedBy = operator
	binding.UpdatedBy = operator
	if err := s.spaceBcsProjectStore.Create(ctx, binding); err != nil {
		return status.Errorf(codes.Internal, "failed to bind BCS project: %v", err)
	}
	return nil
}

// attachBoundBcsProject 按关联时间升序写入已挂的 BCS 项目标识；未关联则为空列表。
func (s *Service) attachBoundBcsProject(ctx context.Context, space *pb.SpaceDetail) error {
	bindings, err := s.spaceBcsProjectStore.ListBySpaceID(ctx, space.GetSpaceId())
	if err != nil {
		return status.Errorf(codes.Internal, "查询空间 BCS 项目关联失败: %v", err)
	}
	projectCodes := make([]string, 0, len(bindings))
	for _, b := range bindings {
		projectCodes = append(projectCodes, b.ProjectCode)
	}
	space.BcsProjectCodes = projectCodes
	return nil
}
