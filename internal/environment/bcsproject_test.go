package environment

import (
	"context"
	"errors"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubSpaceBcsProjectStore struct {
	bindings map[string][]*model.SpaceBcsProject
	err      error
}

func newStubSpaceBcsProjectStore(bindings ...*model.SpaceBcsProject) *stubSpaceBcsProjectStore {
	store := &stubSpaceBcsProjectStore{bindings: map[string][]*model.SpaceBcsProject{}}
	for _, b := range bindings {
		store.bindings[b.SpaceID] = append(store.bindings[b.SpaceID], b)
	}
	return store
}

func (s *stubSpaceBcsProjectStore) ListBySpaceID(
	_ context.Context,
	spaceID string,
) ([]*model.SpaceBcsProject, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.bindings[spaceID], nil
}

func (s *stubSpaceBcsProjectStore) Get(
	_ context.Context,
	spaceID, projectCode string,
) (*model.SpaceBcsProject, error) {
	if s.err != nil {
		return nil, s.err
	}
	for _, b := range s.bindings[spaceID] {
		if b.ProjectCode == projectCode {
			return b, nil
		}
	}
	return nil, nil
}

func (s *stubSpaceBcsProjectStore) GetCreatedBySpaceID(
	_ context.Context,
	spaceID string,
) (*model.SpaceBcsProject, error) {
	if s.err != nil {
		return nil, s.err
	}
	for _, b := range s.bindings[spaceID] {
		if b.Origin == model.SpaceBcsProjectOriginCreated {
			return b, nil
		}
	}
	return nil, nil
}

func (s *stubSpaceBcsProjectStore) Create(_ context.Context, binding *model.SpaceBcsProject) error {
	if s.err != nil {
		return s.err
	}
	s.bindings[binding.SpaceID] = append(s.bindings[binding.SpaceID], binding)
	return nil
}

func (s *stubSpaceBcsProjectStore) DeleteBySpaceID(_ context.Context, spaceID string) error {
	if s.err != nil {
		return s.err
	}
	delete(s.bindings, spaceID)
	return nil
}

func existingProject(spaceID, projectCode, projectName string) *model.SpaceBcsProject {
	return &model.SpaceBcsProject{
		SpaceID:     spaceID,
		ProjectCode: projectCode,
		ProjectName: projectName,
		Origin:      model.SpaceBcsProjectOriginExisting,
	}
}

func TestListBcsProjects(t *testing.T) {
	t.Parallel()

	t.Run("返回空间已挂项目与名称快照", func(t *testing.T) {
		t.Parallel()
		store := newStubSpaceBcsProjectStore(
			existingProject("space-1", "alpha", "Alpha"),
			existingProject("space-1", "beta", "Beta"),
			existingProject("space-2", "gamma", "Gamma"),
		)
		svc := NewService(WithSpaceBcsProjectStore(store))

		rsp, err := svc.ListBcsProjects(testutil.DefaultMockContext(), &pb.ListBcsProjectsRequest{
			SpaceId: "space-1",
		})
		require.NoError(t, err)
		require.Len(t, rsp.GetProjects(), 2)
		require.Equal(t, "alpha", rsp.Projects[0].GetProjectCode())
		require.Equal(t, "Alpha", rsp.Projects[0].GetProjectName())
		require.Equal(t, "beta", rsp.Projects[1].GetProjectCode())
	})

	t.Run("空关联返回空列表而不是错误", func(t *testing.T) {
		t.Parallel()
		svc := NewService(WithSpaceBcsProjectStore(newStubSpaceBcsProjectStore()))

		rsp, err := svc.ListBcsProjects(testutil.DefaultMockContext(), &pb.ListBcsProjectsRequest{
			SpaceId: "space-without-binding",
		})
		require.NoError(t, err)
		require.Empty(t, rsp.GetProjects())
	})

	t.Run("Handler 转发", func(t *testing.T) {
		t.Parallel()
		store := newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha"))
		h := NewHandler(nil, nil, nil, WithHandlerSpaceBcsProjectStore(store))

		var rsp pb.ListBcsProjectsResponse
		err := h.ListBcsProjects(testutil.DefaultMockContext(), &pb.ListBcsProjectsRequest{
			SpaceId: "space-1",
		}, &rsp)
		require.NoError(t, err)
		require.Len(t, rsp.GetProjects(), 1)
	})

	t.Run("缺少 spaceId", func(t *testing.T) {
		t.Parallel()
		svc := NewService(WithSpaceBcsProjectStore(newStubSpaceBcsProjectStore()))
		_, err := svc.ListBcsProjects(testutil.DefaultMockContext(), &pb.ListBcsProjectsRequest{})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("存储失败", func(t *testing.T) {
		t.Parallel()
		store := newStubSpaceBcsProjectStore()
		store.err = errors.New("db down")
		svc := NewService(WithSpaceBcsProjectStore(store))
		_, err := svc.ListBcsProjects(testutil.DefaultMockContext(), &pb.ListBcsProjectsRequest{SpaceId: "space-1"})
		require.Equal(t, codes.Internal, status.Code(err))
	})
}

func TestCreateEnvironment_BcsProjectReference(t *testing.T) {
	t.Parallel()

	newSvcWith := func(store *stubSpaceBcsProjectStore) (*Service, *mockEnvStore) {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "demo"}
		envStore := newMockEnvStore()
		return NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithSpaceBcsProjectStore(store),
		), envStore
	}

	t.Run("省略 bcsProject 即不指定", func(t *testing.T) {
		t.Parallel()
		svc, envStore := newSvcWith(newStubSpaceBcsProjectStore())

		rsp, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
			SpaceId: "space-1",
			Name:    "env-a",
		})
		require.NoError(t, err)
		require.Empty(t, rsp.GetEnvironment().GetBcsProjectCode())
		require.Empty(t, envStore.envs[rsp.GetEnvironment().GetEnvironmentId()].BcsProjectCode)
	})

	t.Run("引用空间已挂项目", func(t *testing.T) {
		t.Parallel()
		svc, envStore := newSvcWith(newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")))

		rsp, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
			SpaceId:    "space-1",
			Name:       "env-b",
			BcsProject: &pb.BcsProjectRef{ProjectCode: "alpha"},
		})
		require.NoError(t, err)
		require.Equal(t, "alpha", rsp.GetEnvironment().GetBcsProjectCode())
		require.Equal(t, "alpha", envStore.envs[rsp.GetEnvironment().GetEnvironmentId()].BcsProjectCode)
	})

	t.Run("引用未关联项目被拒绝且环境不落库", func(t *testing.T) {
		t.Parallel()
		svc, envStore := newSvcWith(newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")))

		_, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
			SpaceId:    "space-1",
			Name:       "env-c",
			BcsProject: &pb.BcsProjectRef{ProjectCode: "not-bound"},
		})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		require.Empty(t, envStore.envs)
	})

	t.Run("bcsProject 存在但 projectCode 为空被拒绝", func(t *testing.T) {
		t.Parallel()
		svc, envStore := newSvcWith(newStubSpaceBcsProjectStore())

		_, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
			SpaceId:    "space-1",
			Name:       "env-d",
			BcsProject: &pb.BcsProjectRef{},
		})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		require.Empty(t, envStore.envs)
	})

	t.Run("多个环境可引用同一项目", func(t *testing.T) {
		t.Parallel()
		svc, _ := newSvcWith(newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")))

		for _, name := range []string{"env-e", "env-f"} {
			rsp, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
				SpaceId:    "space-1",
				Name:       name,
				BcsProject: &pb.BcsProjectRef{ProjectCode: "alpha"},
			})
			require.NoError(t, err)
			require.Equal(t, "alpha", rsp.GetEnvironment().GetBcsProjectCode())
		}
	})

	t.Run("关联查询失败", func(t *testing.T) {
		t.Parallel()
		store := newStubSpaceBcsProjectStore()
		store.err = errors.New("db down")
		svc, envStore := newSvcWith(store)

		_, err := svc.CreateEnvironment(testutil.DefaultMockContext(), &pb.CreateEnvironmentRequest{
			SpaceId:    "space-1",
			Name:       "env-g",
			BcsProject: &pb.BcsProjectRef{ProjectCode: "alpha"},
		})
		require.Equal(t, codes.Internal, status.Code(err))
		require.Empty(t, envStore.envs)
	})
}
