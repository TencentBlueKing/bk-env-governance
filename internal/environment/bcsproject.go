package environment

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
)

// ListBcsProjects 列出空间已关联的 BCS 容器项目，供创建环境时引用。
// 只读空间关联表，不向 BCS 拉授权列表：环境能引用的范围就是空间已挂的资产。
func (s *Service) ListBcsProjects(
	ctx context.Context,
	req *pb.ListBcsProjectsRequest,
) (*pb.ListBcsProjectsResponse, error) {
	if req.GetSpaceId() == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}

	bindings, err := s.spaceBcsProjectStore.ListBySpaceID(ctx, req.GetSpaceId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询空间 BCS 项目关联失败: %v", err)
	}

	projects := make([]*pb.BcsProject, 0, len(bindings))
	for _, b := range bindings {
		projects = append(projects, &pb.BcsProject{
			ProjectCode: b.ProjectCode,
			ProjectName: b.ProjectName,
		})
	}
	return &pb.ListBcsProjectsResponse{Projects: projects}, nil
}

// resolveBcsProjectCode 校验创建环境时携带的 BCS 项目引用，返回落库用的标识。
// 省略整个对象即不指定；带了对象就必须给出该空间已关联的标识。
func (s *Service) resolveBcsProjectCode(
	ctx context.Context,
	spaceID string,
	ref *pb.BcsProjectRef,
) (string, error) {
	if ref == nil {
		return "", nil
	}
	projectCode := strings.TrimSpace(ref.GetProjectCode())
	if projectCode == "" {
		return "", status.Error(codes.InvalidArgument, "bcsProject.projectCode 不能为空；不指定请省略 bcsProject")
	}

	binding, err := s.spaceBcsProjectStore.Get(ctx, spaceID, projectCode)
	if err != nil {
		return "", status.Errorf(codes.Internal, "查询空间 BCS 项目关联失败: %v", err)
	}
	if binding == nil {
		return "", status.Errorf(codes.InvalidArgument,
			"BCS 项目 %s 未关联到该空间，请先在空间中关联后再引用", projectCode)
	}
	return binding.ProjectCode, nil
}

// bcsProjectMismatchError 环境的 BCS 项目引用创建后只读，apply 打到存量环境时只能原样带回。
func bcsProjectMismatchError(manifestCode, boundCode string) error {
	switch {
	case manifestCode == "":
		return status.Errorf(codes.InvalidArgument,
			"环境已绑定 BCS 项目 %q，metadata.bcsProject 必须显式声明为该值",
			boundCode)
	case boundCode == "":
		return status.Errorf(codes.InvalidArgument,
			"暂不支持通过 manifest 为存量环境补绑，请通过页面操作或省略该字段")
	default:
		return status.Errorf(codes.InvalidArgument,
			"metadata.bcsProject %q 与环境已绑定的 BCS 项目 %q 不一致，创建后不可改绑",
			manifestCode, boundCode)
	}
}
