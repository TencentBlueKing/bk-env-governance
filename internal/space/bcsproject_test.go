package space

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type stubBCSClient struct {
	projects      []bcs.Project
	err           error
	userAuth      auth.UserAuth
	allowCreate   bool
	createErr     error
	created       []*bcs.CreateProjectRequest
	updated       []*bcs.UpdateProjectRequest
	updateErr     error
	getProject    *bcs.Project
	getErr        error
	getNotFound   int
	getViewDenied int
	getCalls      int
}

func (s *stubBCSClient) ListSharedClusters(context.Context) ([]bcs.SharedCluster, error) {
	return nil, nil
}

func (s *stubBCSClient) ListAuthorizedProjects(ctx context.Context) ([]bcs.Project, error) {
	s.userAuth = auth.UserAuthFromContext(ctx)
	if s.err != nil {
		return nil, s.err
	}
	return s.projects, nil
}

func (s *stubBCSClient) GetProject(_ context.Context, projectCode string) (*bcs.Project, error) {
	s.getCalls++
	if s.getNotFound > 0 && s.getCalls <= s.getNotFound {
		return nil, bcs.ErrProjectNotFound
	}
	// getViewDenied 在 getNotFound 耗尽后计数，覆盖「创建前不存在、创建后暂时无查看权限」。
	if s.getViewDenied > 0 && s.getCalls-s.getNotFound <= s.getViewDenied {
		return nil, bcs.ErrProjectViewDenied
	}
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.getProject != nil {
		return s.getProject, nil
	}
	for i := range s.projects {
		if s.projects[i].Code == projectCode {
			p := s.projects[i]
			return &p, nil
		}
	}
	return nil, bcs.ErrProjectNotFound
}

func (s *stubBCSClient) UpdateProject(_ context.Context, req *bcs.UpdateProjectRequest) error {
	if req != nil {
		cp := *req
		s.updated = append(s.updated, &cp)
	}
	return s.updateErr
}

func (s *stubBCSClient) CreateProject(_ context.Context, req *bcs.CreateProjectRequest) error {
	if req != nil {
		cp := *req
		s.created = append(s.created, &cp)
	}
	if s.createErr != nil {
		return s.createErr
	}
	if s.allowCreate {
		return nil
	}
	return bcs.ErrCreateUnimplemented
}

func TestListAuthorizedBcsProjects(t *testing.T) {
	t.Parallel()

	allProjects := []bcs.Project{
		{ID: "p-same", Code: "alpha", Name: "Alpha", BkBizID: "1001"},
		{ID: "p-other", Code: "beta", Name: "Beta", BkBizID: "2002"},
		{ID: "p-same-2", Code: "gamma", Name: "Gamma", BkBizID: "1001"},
	}

	t.Run("按业务过滤并传入当前用户", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{projects: allProjects}
		svc := NewService(WithBCSClient(client))

		rsp, err := svc.ListAuthorizedBcsProjects(testutil.MockContext("u1", "alice", "Alice"), &pb.ListAuthorizedBcsProjectsRequest{
			BkBizId: 1001,
		})
		require.NoError(t, err)
		require.Equal(t, "alice", client.userAuth.Username)
		require.Len(t, rsp.GetProjects(), 2)
		require.Equal(t, "p-same", rsp.Projects[0].GetProjectId())
		require.Equal(t, "alpha", rsp.Projects[0].GetProjectCode())
		require.Equal(t, "Alpha", rsp.Projects[0].GetProjectName())
		require.Equal(t, "p-same-2", rsp.Projects[1].GetProjectId())
		require.Equal(t, "gamma", rsp.Projects[1].GetProjectCode())
	})

	t.Run("透传用户凭证以用户态访问 BCS", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{projects: allProjects}
		svc := NewService(WithBCSClient(client))

		ctx := metadata.NewIncomingContext(context.Background(), metadata.New(map[string]string{
			"x-user-name":             "alice",
			"x-user-credential-type":  auth.CredTypeBkTicket,
			"x-user-credential-value": "ticket-value",
		}))
		_, err := svc.ListAuthorizedBcsProjects(ctx, &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.NoError(t, err)
		require.Equal(t, auth.CredTypeBkTicket, client.userAuth.Cred.Type)
		require.Equal(t, "ticket-value", client.userAuth.Cred.Value)
	})

	// 无凭证的链路（Bearer JWT / 网关 JWT / CLI）退回应用态，不应因此失败。
	t.Run("无用户凭证时退回应用态", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{projects: allProjects}
		svc := NewService(WithBCSClient(client))

		_, err := svc.ListAuthorizedBcsProjects(
			testutil.MockContext("u1", "alice", "Alice"),
			&pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001},
		)
		require.NoError(t, err)
		require.True(t, client.userAuth.Cred.IsEmpty())
	})

	t.Run("Handler 转发", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{projects: allProjects}
		h := NewHandler(nil, WithHandlerBCSClient(client))
		var rsp pb.ListAuthorizedBcsProjectsResponse
		err := h.ListAuthorizedBcsProjects(testutil.MockContext("u1", "alice", "Alice"), &pb.ListAuthorizedBcsProjectsRequest{
			BkBizId: 1001,
		}, &rsp)
		require.NoError(t, err)
		require.Len(t, rsp.GetProjects(), 2)
	})

	t.Run("bkBizId 无效", func(t *testing.T) {
		t.Parallel()
		svc := NewService(WithBCSClient(&stubBCSClient{}))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{})
		require.Equal(t, codes.InvalidArgument, status.Code(err))

		_, err = svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: -1})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("缺少用户身份映射为 Unauthenticated", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: gateway.ErrUsernameRequired}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		require.Contains(t, err.Error(), "missing user identity")
	})

	t.Run("网关地址未配置映射为 Unavailable", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: gateway.ErrAPIURLRequired}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.Contains(t, err.Error(), "第三方服务未配置")
	})

	t.Run("BCS 调用失败", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: errors.New("upstream timeout")}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.Internal, status.Code(err))
		require.Contains(t, err.Error(), "upstream timeout")
	})

	t.Run("BCS HTTP 400 映射为 InvalidArgument", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: fmt.Errorf("%w: HTTP 400", gateway.ErrInvalidArgument)}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("BCS 无权限映射为 PermissionDenied", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: fmt.Errorf("%w: HTTP 403", gateway.ErrPermissionDenied)}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.PermissionDenied, status.Code(err))
	})

	t.Run("BCS 身份失效映射为 Unauthenticated", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{err: fmt.Errorf("%w: HTTP 401", gateway.ErrUnauthenticated)}
		svc := NewService(WithBCSClient(client))
		_, err := svc.ListAuthorizedBcsProjects(testutil.DefaultMockContext(), &pb.ListAuthorizedBcsProjectsRequest{BkBizId: 1001})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("按 projectCode 精确查询走 GetProject 绕过全量列表", func(t *testing.T) {
		t.Parallel()
		client := &stubBCSClient{
			projects: allProjects,
			err:      errors.New("message larger than max 50MB"),
		}
		svc := NewService(WithBCSClient(client))

		rsp, err := svc.ListAuthorizedBcsProjects(testutil.MockContext("u1", "alice", "Alice"), &pb.ListAuthorizedBcsProjectsRequest{
			BkBizId:     1001,
			ProjectCode: "alpha",
		})
		require.NoError(t, err)
		require.Equal(t, 1, client.getCalls)
		require.Len(t, rsp.GetProjects(), 1)
		require.Equal(t, "alpha", rsp.Projects[0].GetProjectCode())

		// 跨业务项目拒绝
		_, err = svc.ListAuthorizedBcsProjects(testutil.MockContext("u1", "alice", "Alice"), &pb.ListAuthorizedBcsProjectsRequest{
			BkBizId:     1001,
			ProjectCode: "beta",
		})
		require.Equal(t, codes.PermissionDenied, status.Code(err))

		// 不存在映射为 NotFound
		_, err = svc.ListAuthorizedBcsProjects(testutil.MockContext("u1", "alice", "Alice"), &pb.ListAuthorizedBcsProjectsRequest{
			BkBizId:     1001,
			ProjectCode: "missing-code",
		})
		require.Equal(t, codes.NotFound, status.Code(err))
	})
}

type stubBcsUpdateEnvStore struct {
	environmentstore.EnvironmentStore
	envs []*model.Environment
}

func (s *stubBcsUpdateEnvStore) ListBySpace(
	_ context.Context,
	_ string,
	_ *environmentstore.ListOptions,
) ([]*model.Environment, int64, error) {
	return s.envs, int64(len(s.envs)), nil
}

type stubBcsUpdateSpaceStore struct {
	spacestore.SpaceStore
	space *model.Space
}

func (s *stubBcsUpdateSpaceStore) GetBySpaceID(_ context.Context, spaceID string) (*model.Space, error) {
	if s.space != nil && s.space.SpaceID == spaceID {
		cp := *s.space
		return &cp, nil
	}
	return nil, nil
}

func (s *stubBcsUpdateSpaceStore) Update(_ context.Context, sp *model.Space) error {
	cp := *sp
	s.space = &cp
	return nil
}

func TestUpdateSpace_BcsProject(t *testing.T) {
	t.Parallel()

	bizID := 1001
	baseSpace := func() *model.Space {
		return &model.Space{
			SpaceID:     "space-bcs-1",
			Name:        "demo-space",
			DisplayName: "Demo",
			BkBizID:     &bizID,
		}
	}

	t.Run("未绑定空间支持补绑 BCS 项目", func(t *testing.T) {
		t.Parallel()
		bcsClient := &stubBCSClient{
			projects: []bcs.Project{{ID: "p-1", Code: "alpha", Name: "Alpha", BkBizID: "1001"}},
		}
		bcsStore := &stubSpaceBcsStore{}
		spaceStore := &stubBcsUpdateSpaceStore{space: baseSpace()}
		svc := NewService(
			WithStore(spaceStore),
			WithBCSClient(bcsClient),
			WithSpaceBcsProjectStore(bcsStore),
			WithEnvironmentStore(&stubBcsUpdateEnvStore{}),
		)

		rsp, err := svc.UpdateSpace(testutil.MockContext("u1", "alice", "Alice"), &pb.UpdateSpaceRequest{
			SpaceId: "space-bcs-1",
			BcsProject: &pb.CreateSpaceBcsProject{
				SourceType:  "bind",
				ProjectCode: "alpha",
			},
		})
		require.NoError(t, err)
		require.Equal(t, []string{"alpha"}, rsp.GetSpace().GetBcsProjectCodes())
	})

	t.Run("无环境使用旧项目时允许更换 BCS 项目", func(t *testing.T) {
		t.Parallel()
		bcsClient := &stubBCSClient{
			projects: []bcs.Project{{ID: "p-2", Code: "gamma", Name: "Gamma", BkBizID: "1001"}},
		}
		bcsStore := &stubSpaceBcsStore{
			created: []*model.SpaceBcsProject{
				{SpaceID: "space-bcs-1", ProjectCode: "alpha", ProjectID: "p-1", Origin: model.SpaceBcsProjectOriginExisting},
			},
		}
		spaceStore := &stubBcsUpdateSpaceStore{space: baseSpace()}
		svc := NewService(
			WithStore(spaceStore),
			WithBCSClient(bcsClient),
			WithSpaceBcsProjectStore(bcsStore),
			WithEnvironmentStore(&stubBcsUpdateEnvStore{
				envs: []*model.Environment{{Name: "env-no-bcs", BcsProjectCode: ""}},
			}),
		)

		rsp, err := svc.UpdateSpace(testutil.MockContext("u1", "alice", "Alice"), &pb.UpdateSpaceRequest{
			SpaceId: "space-bcs-1",
			BcsProject: &pb.CreateSpaceBcsProject{
				SourceType:  "bind",
				ProjectCode: "gamma",
			},
		})
		require.NoError(t, err)
		require.Equal(t, []string{"gamma"}, rsp.GetSpace().GetBcsProjectCodes())
	})

	t.Run("已有环境使用当前 BCS 项目时拒绝更换", func(t *testing.T) {
		t.Parallel()
		bcsClient := &stubBCSClient{
			projects: []bcs.Project{{ID: "p-2", Code: "gamma", Name: "Gamma", BkBizID: "1001"}},
		}
		bcsStore := &stubSpaceBcsStore{
			created: []*model.SpaceBcsProject{
				{SpaceID: "space-bcs-1", ProjectCode: "alpha", ProjectID: "p-1", Origin: model.SpaceBcsProjectOriginExisting},
			},
		}
		spaceStore := &stubBcsUpdateSpaceStore{space: baseSpace()}
		svc := NewService(
			WithStore(spaceStore),
			WithBCSClient(bcsClient),
			WithSpaceBcsProjectStore(bcsStore),
			WithEnvironmentStore(&stubBcsUpdateEnvStore{
				envs: []*model.Environment{{Name: "env-prod", BcsProjectCode: "alpha"}},
			}),
		)

		_, err := svc.UpdateSpace(testutil.MockContext("u1", "alice", "Alice"), &pb.UpdateSpaceRequest{
			SpaceId: "space-bcs-1",
			BcsProject: &pb.CreateSpaceBcsProject{
				SourceType:  "bind",
				ProjectCode: "gamma",
			},
		})
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		require.Contains(t, err.Error(), "env-prod")
		require.Contains(t, err.Error(), "alpha")
	})
}
