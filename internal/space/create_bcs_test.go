package space

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/iam"
	"github.com/Tencent/bk-env-governance/pkg/iamsync"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type stubSpaceBcsStore struct {
	created   []*model.SpaceBcsProject
	listed    []*model.SpaceBcsProject
	listCalls int
	listErr   error
	err       error
}

func (s *stubSpaceBcsStore) ListBySpaceID(context.Context, string) ([]*model.SpaceBcsProject, error) {
	s.listCalls++
	if s.listErr != nil {
		return nil, s.listErr
	}
	if s.listed != nil {
		return s.listed, nil
	}
	return s.created, nil
}

func (s *stubSpaceBcsStore) Get(context.Context, string, string) (*model.SpaceBcsProject, error) {
	return nil, nil
}

func (s *stubSpaceBcsStore) GetCreatedBySpaceID(_ context.Context, spaceID string) (*model.SpaceBcsProject, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	items := s.listed
	if items == nil {
		items = s.created
	}
	for _, b := range items {
		if b.Origin == model.SpaceBcsProjectOriginCreated && b.SpaceID == spaceID {
			return b, nil
		}
	}
	return nil, nil
}

func (s *stubSpaceBcsStore) Create(_ context.Context, binding *model.SpaceBcsProject) error {
	if s.err != nil {
		return s.err
	}
	cp := *binding
	s.created = append(s.created, &cp)
	return nil
}

func (s *stubSpaceBcsStore) DeleteBySpaceID(_ context.Context, spaceID string) error {
	if s.err != nil {
		return s.err
	}
	filtered := make([]*model.SpaceBcsProject, 0, len(s.created))
	for _, b := range s.created {
		if b.SpaceID != spaceID {
			filtered = append(filtered, b)
		}
	}
	s.created = filtered
	if s.listed != nil {
		filteredListed := make([]*model.SpaceBcsProject, 0, len(s.listed))
		for _, b := range s.listed {
			if b.SpaceID != spaceID {
				filteredListed = append(filteredListed, b)
			}
		}
		s.listed = filteredListed
	}
	return nil
}

type nopIAMStore struct{}

func (nopIAMStore) GetGradeManagerBySpaceID(context.Context, string) (*model.IAMGradeManager, error) {
	return nil, nil
}
func (nopIAMStore) CreateGradeManager(context.Context, *model.IAMGradeManager) error { return nil }
func (nopIAMStore) GetAdminRoleBySpaceID(context.Context, string) (*model.IAMRole, error) {
	return nil, nil
}
func (nopIAMStore) CreateRole(context.Context, *model.IAMRole) error { return nil }

type countingIAMClient struct {
	mu        sync.Mutex
	createGM  int
	createErr error
}

func (c *countingIAMClient) CreateGradeManager(context.Context, iam.CreateGradeManagerRequest) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.createGM++
	return 0, c.createErr
}
func (c *countingIAMClient) CreateUserGroups(context.Context, int, ...iam.UserGroupParam) ([]iam.UserGroup, error) {
	return nil, nil
}
func (c *countingIAMClient) GrantUserGroupPolicies(context.Context, int, []iam.AuthorizationScope) error {
	return nil
}
func (c *countingIAMClient) AddUserGroupMembers(context.Context, int, []string) error    { return nil }
func (c *countingIAMClient) DeleteUserGroupMembers(context.Context, int, []string) error { return nil }
func (c *countingIAMClient) ListUserGroupMembers(context.Context, int) ([]iam.UserMember, error) {
	return nil, nil
}

func withSpaceIAMSyncer(bcsStore *stubSpaceBcsStore, client iam.Client) []ServiceOption {
	members := &listByUserMemberStore{}
	return []ServiceOption{
		WithMemberStore(members),
		WithIAMSyncer(iamsync.NewSyncer(client, nopIAMStore{}, bcsStore, members, "bk_bcs_app")),
	}
}

type countingBCSClient struct {
	stubBCSClient
	listCalls int
}

func (c *countingBCSClient) ListAuthorizedProjects(ctx context.Context) ([]bcs.Project, error) {
	c.listCalls++
	return c.stubBCSClient.ListAuthorizedProjects(ctx)
}

func authorizedProjects() []bcs.Project {
	return []bcs.Project{
		{ID: "p-1", Code: "alpha", Name: "Alpha", BkBizID: "1001"},
		{ID: "p-2", Code: "beta", Name: "Beta", BkBizID: "2002"},
	}
}

func newCreateSpaceForBcsTest(name string, bizID int32, bcsProject *pb.CreateSpaceBcsProject) *pb.CreateSpaceRequest {
	return &pb.CreateSpaceRequest{
		Name:        name,
		DisplayName: name,
		BkBizId:     bizID,
		BcsProject:  bcsProject,
		Managers:    []string{"alice"},
	}
}

func TestCreateSpace_OmitBcsProject(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	client := &countingBCSClient{stubBCSClient: stubBCSClient{projects: authorizedProjects()}}
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))

	mockStore.On("Exists", mock.Anything, "omit-bcs").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("omit-bcs", 1001, nil))
	require.NoError(t, err)
	require.NotNil(t, resp.GetSpace())
	require.Empty(t, resp.Space.GetBcsProjectCodes())
	require.Empty(t, bcsStore.created)
	require.Equal(t, 0, client.listCalls)
	mockStore.AssertCalled(t, "Create", mock.Anything, mock.AnythingOfType("*model.Space"))
}

func TestCreateSpace_BindExistingBcsProject(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	client := &stubBCSClient{projects: authorizedProjects()}
	svc := NewService(
		WithStore(mockStore),
		WithMemberStore(&listByUserMemberStore{}),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	)
	mockStore.On("Exists", mock.Anything, "bind-space").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("bind-space", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "bind",
		ProjectCode: "alpha",
	}))
	require.NoError(t, err)
	require.Equal(t, []string{"alpha"}, resp.Space.GetBcsProjectCodes())
	require.Empty(t, client.updated)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, "alpha", bcsStore.created[0].ProjectCode)
	require.Equal(t, "p-1", bcsStore.created[0].ProjectID)
	require.Equal(t, model.SpaceBcsProjectOriginExisting, bcsStore.created[0].Origin)
	require.Equal(t, "Alpha", bcsStore.created[0].ProjectName)
	require.Equal(t, resp.Space.SpaceId, bcsStore.created[0].SpaceID)
}

func TestCreateSpace_BindBcsProjectRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		bizID    int32
		bcs      *pb.CreateSpaceBcsProject
		client   *stubBCSClient
		wantCode codes.Code
	}{
		{
			name:     "跨业务或无权限",
			bizID:    1001,
			bcs:      &pb.CreateSpaceBcsProject{SourceType: "bind", ProjectCode: "beta"},
			client:   &stubBCSClient{projects: authorizedProjects()},
			wantCode: codes.PermissionDenied,
		},
		{
			name:     "缺少 projectCode",
			bizID:    1001,
			bcs:      &pb.CreateSpaceBcsProject{SourceType: "bind"},
			client:   &stubBCSClient{projects: authorizedProjects()},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "未知 sourceType",
			bizID:    1001,
			bcs:      &pb.CreateSpaceBcsProject{SourceType: "clone", ProjectCode: "alpha"},
			client:   &stubBCSClient{projects: authorizedProjects()},
			wantCode: codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mockStore := new(MockSpaceStore)
			bcsStore := &stubSpaceBcsStore{}
			opts := []ServiceOption{
				WithStore(mockStore),
				WithSpaceBcsProjectStore(bcsStore),
				WithBCSClient(tt.client),
			}
			svc := NewService(opts...)
			mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
			mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

			_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("reject-space", tt.bizID, tt.bcs))
			require.Error(t, err)
			require.Equal(t, tt.wantCode, status.Code(err))
			require.Empty(t, bcsStore.created)
			mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		})
	}
}

func TestCreateSpace_BindBcsWhenClientUnconfigured(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(bcsStore), WithBCSClient(&stubBCSClient{getErr: gateway.ErrAPIURLRequired}))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("bind-space", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "bind",
		ProjectCode: "alpha",
	}))
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Contains(t, err.Error(), "第三方服务未配置")
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_BindBcsUsesGetProjectInsteadOfList(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	client := &countingBCSClient{
		stubBCSClient: stubBCSClient{
			err:        errors.New("trying to send message larger than max (52817197 vs. 52428800)"),
			getProject: &bcs.Project{ID: "p-1", Code: "alpha", Name: "Alpha", BkBizID: "1001"},
		},
	}
	svc := NewService(
		WithStore(mockStore),
		WithMemberStore(&listByUserMemberStore{}),
		WithSpaceBcsProjectStore(bcsStore),
		WithBCSClient(client),
	)
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("bind-space-exact", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "bind",
		ProjectCode: "alpha",
	}))
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Zero(t, client.listCalls, "绑定已有项目不应触发全量 ListAuthorizedProjects")
	require.Equal(t, 1, client.getCalls)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, "alpha", bcsStore.created[0].ProjectCode)
}

func TestCreateSpace_CreateBcsUnimplemented(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	client := &stubBCSClient{}
	svc := NewService(
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	)
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.Unimplemented, status.Code(err))
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsInvalidProjectCode(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{allowCreate: true}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType: "create",
	}))
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Empty(t, client.created)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsDoesNotValidateProjectCodePattern(t *testing.T) {
	// 测试场景：新建 BCS 项目时服务端不校验 projectCode 是否匹配 bkenv-{空间名}
	// 前置条件：BCS 客户端允许创建，标识尚未占用
	// 输入数据：sourceType=create，projectCode 与空间名无关
	// 预期结果：创建成功并按传入标识落关联
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getNotFound: 1,
		getProject:  &bcs.Project{ID: "pid-other", Code: "bkenv-other", Name: "other"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(append([]ServiceOption{
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	}, withSpaceIAMSyncer(bcsStore, &countingIAMClient{})...)...)
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-other",
	}))
	require.NoError(t, err)
	require.Len(t, client.created, 1)
	require.Equal(t, "bkenv-other", client.created[0].ProjectCode)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, "bkenv-other", bcsStore.created[0].ProjectCode)
}

func TestCreateSpace_CreateBcsViewDeniedMeansAlreadyExists(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate:   true,
		getViewDenied: 1,
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.AlreadyExists, status.Code(err))
	require.Contains(t, status.Convert(err).Message(), "bkenv-demo")
	require.Empty(t, client.created)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsAlreadyExist(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getProject:  &bcs.Project{ID: "pid-existing", Code: "bkenv-demo", Name: "已有项目"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.AlreadyExists, status.Code(err))
	require.Contains(t, status.Convert(err).Message(), "bkenv-demo")
	require.Empty(t, client.created)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsHTTP400FromBkci(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getNotFound: 1,
		createErr:   fmt.Errorf("%w: HTTP 400: {\"status\":2119002,\"message\":\"项目名或英文名重复\"}", gateway.ErrInvalidArgument),
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
		ProjectName: "演示项目",
	}))
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Contains(t, status.Convert(err).Message(), "项目名或英文名重复")
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsGetProjectError(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{allowCreate: true, getErr: gateway.ErrAPIURLRequired}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(WithStore(mockStore), WithBCSClient(client), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Empty(t, client.created)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsSuccessWritesCreatedOrigin(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getNotFound: 1,
		getProject:  &bcs.Project{ID: "pid-created", Code: "bkenv-demo", Name: "演示项目"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(append([]ServiceOption{
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	}, withSpaceIAMSyncer(bcsStore, &countingIAMClient{})...)...)
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
		ProjectName: "演示项目",
	}))
	require.NoError(t, err)
	require.Len(t, client.created, 1)
	require.Equal(t, "bkenv-demo", client.created[0].ProjectCode)
	require.Equal(t, "演示项目", client.created[0].ProjectName)
	require.Equal(t, "1001", client.created[0].BkBizID)
	require.Len(t, client.updated, 1)
	require.Equal(t, "pid-created", client.updated[0].ProjectID)
	require.Equal(t, "1001", client.updated[0].BkBizID)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, model.SpaceBcsProjectOriginCreated, bcsStore.created[0].Origin)
	require.Equal(t, "pid-created", bcsStore.created[0].ProjectID)
	require.Equal(t, "演示项目", bcsStore.created[0].ProjectName)
	require.Equal(t, resp.Space.SpaceId, bcsStore.created[0].SpaceID)
}

func TestCreateSpace_CreateBcsUpdateProjectErrorStillPersists(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		updateErr:   gateway.ErrAPIURLRequired,
		getNotFound: 1,
		getProject:  &bcs.Project{ID: "pid-created", Code: "bkenv-demo", Name: "演示项目"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(append([]ServiceOption{
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	}, withSpaceIAMSyncer(bcsStore, &countingIAMClient{})...)...)
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.NoError(t, err)
	require.NotNil(t, resp.GetSpace())
	require.Len(t, client.updated, 1)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, model.SpaceBcsProjectOriginCreated, bcsStore.created[0].Origin)
}

func TestCreateSpace_IAMFailureDoesNotFailCaller(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getNotFound: 1,
		getProject:  &bcs.Project{ID: "pid-created", Code: "bkenv-demo", Name: "演示项目"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	iamClient := &countingIAMClient{createErr: errors.New("iam down")}
	svc := NewService(append([]ServiceOption{
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	}, withSpaceIAMSyncer(bcsStore, iamClient)...)...)
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
		ProjectName: "演示项目",
	}))
	require.NoError(t, err)
	require.NotNil(t, resp.GetSpace())
	require.Equal(t, model.SpaceBcsProjectOriginCreated, bcsStore.created[0].Origin)
	require.Eventually(t, func() bool {
		iamClient.mu.Lock()
		defer iamClient.mu.Unlock()
		return iamClient.createGM == 1
	}, time.Second, 10*time.Millisecond)
}

func TestCreateSpace_CreateBcsPollTimeoutDoesNotPersistSpace(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{allowCreate: true}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	)
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	ctx, cancel := context.WithTimeout(testutil.MockContext("u1", "alice", "Alice"), 50*time.Millisecond)
	t.Cleanup(cancel)

	started := time.Now()
	_, err := svc.CreateSpace(ctx, newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Less(t, time.Since(started), time.Second)
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	require.Contains(t, err.Error(), "BCS 项目超时")
	require.Len(t, client.created, 1)
	require.GreaterOrEqual(t, client.getCalls, 2)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsPollCanceledDoesNotPersistSpace(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{allowCreate: true}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	)
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	ctx, cancel := context.WithCancel(testutil.MockContext("u1", "alice", "Alice"))
	cancel()

	_, err := svc.CreateSpace(ctx, newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.Canceled, status.Code(err))
	require.Len(t, client.created, 1)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_CreateBcsPollViewDeniedRetriesUntilVisible(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate:   true,
		getNotFound:   1,
		getViewDenied: 1,
		getProject:    &bcs.Project{ID: "pid-created", Code: "bkenv-demo", Name: "演示项目"},
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(append([]ServiceOption{
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	}, withSpaceIAMSyncer(bcsStore, &countingIAMClient{})...)...)
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.NoError(t, err)
	require.NotNil(t, resp.GetSpace())
	require.GreaterOrEqual(t, client.getCalls, 3)
	require.Len(t, bcsStore.created, 1)
	require.Equal(t, "pid-created", bcsStore.created[0].ProjectID)
}

func TestCreateSpace_CreateBcsPollQueryErrorRetriesUntilTimeout(t *testing.T) {
	t.Parallel()
	client := &stubBCSClient{
		allowCreate: true,
		getNotFound: 1,
		getErr:      errors.New("upstream timeout"),
	}
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{}
	svc := NewService(
		WithStore(mockStore),
		WithBCSClient(client),
		WithSpaceBcsProjectStore(bcsStore),
	)
	mockStore.On("Exists", mock.Anything, mock.Anything).Return(false, nil).Maybe()
	mockStore.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()

	ctx, cancel := context.WithTimeout(testutil.MockContext("u1", "alice", "Alice"), 50*time.Millisecond)
	t.Cleanup(cancel)

	_, err := svc.CreateSpace(ctx, newCreateSpaceForBcsTest("demo", 1001, &pb.CreateSpaceBcsProject{
		SourceType:  "create",
		ProjectCode: "bkenv-demo",
	}))
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	require.Contains(t, err.Error(), "BCS 项目超时")
	require.Contains(t, err.Error(), "upstream timeout")
	require.Len(t, client.created, 1)
	require.Empty(t, bcsStore.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestListSpaces_DoesNotLoadBcsBindings(t *testing.T) {
	// 测试场景：列表不查询空间 BCS 关联表。
	// 前置条件：关联表有记录。
	// 预期结果：ListBySpaceID 不被调用。
	t.Parallel()

	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{
		listed: []*model.SpaceBcsProject{{SpaceID: "space-1", ProjectCode: "alpha"}},
	}
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("List", mock.Anything, mock.AnythingOfType("*space.ListOptions")).Return([]*model.Space{{
		SpaceID: "space-1",
		Name:    "demo",
		Status:  model.StatusActive,
	}}, int64(1), nil)

	resp, err := svc.ListSpaces(context.Background(), &pb.ListSpacesRequest{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, resp.Spaces, 1)
	require.Zero(t, bcsStore.listCalls)
}

func TestGetSpace_ReturnsBoundBcsProjectCodes(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{
		listed: []*model.SpaceBcsProject{
			{SpaceID: "space-1", ProjectCode: "alpha"},
			{SpaceID: "space-1", ProjectCode: "gamma"},
		},
	}
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(bcsStore))
	bizID := 1001
	mockStore.On("GetBySpaceID", mock.Anything, "space-1").Return(&model.Space{
		SpaceID: "space-1",
		Name:    "withbcs",
		Status:  model.StatusActive,
		BkBizID: &bizID,
	}, nil)

	resp, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceId: "space-1"})
	require.NoError(t, err)
	require.Equal(t, []string{"alpha", "gamma"}, resp.Space.GetBcsProjectCodes())
	require.Equal(t, int32(1001), resp.Space.GetBkBizId())
}

func TestUpdateSpace_ReturnsBoundBcsProjectCodes(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	bcsStore := &stubSpaceBcsStore{
		listed: []*model.SpaceBcsProject{
			{SpaceID: "space-1", ProjectCode: "alpha"},
			{SpaceID: "space-1", ProjectCode: "gamma"},
		},
	}
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(bcsStore))
	mockStore.On("GetBySpaceID", mock.Anything, "space-1").Return(&model.Space{
		SpaceID:     "space-1",
		Name:        "withbcs",
		DisplayName: "old",
		Status:      model.StatusActive,
	}, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	resp, err := svc.UpdateSpace(context.Background(), &pb.UpdateSpaceRequest{
		SpaceId:     "space-1",
		DisplayName: "new",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"alpha", "gamma"}, resp.Space.GetBcsProjectCodes())
	require.Equal(t, "new", resp.Space.GetDisplayName())
}

func TestGetSpace_NoBindingLeavesBcsProjectCodesEmpty(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	mockStore.On("GetBySpaceID", mock.Anything, "space-1").Return(&model.Space{
		SpaceID: "space-1",
		Name:    "nobcs",
		Status:  model.StatusActive,
	}, nil)

	resp, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceId: "space-1"})
	require.NoError(t, err)
	require.Empty(t, resp.Space.GetBcsProjectCodes())
}

func TestGetSpace_ListBindingError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithSpaceBcsProjectStore(&stubSpaceBcsStore{listErr: context.DeadlineExceeded}))
	mockStore.On("GetBySpaceID", mock.Anything, "space-1").Return(&model.Space{
		SpaceID: "space-1",
		Name:    "withbcs",
		Status:  model.StatusActive,
	}, nil)

	_, err := svc.GetSpace(context.Background(), &pb.GetSpaceRequest{SpaceId: "space-1"})
	require.Equal(t, codes.Internal, status.Code(err))
	require.Contains(t, err.Error(), "查询空间 BCS 项目关联失败")
}

type recordingMemberStore struct {
	listByUserMemberStore
	created []*model.Member
}

func (s *recordingMemberStore) Create(_ context.Context, m *model.Member) error {
	cp := *m
	s.created = append(s.created, &cp)
	return nil
}

func (s *recordingMemberStore) BatchCreate(_ context.Context, members []*model.Member) error {
	for _, m := range members {
		cp := *m
		s.created = append(s.created, &cp)
	}
	return nil
}

func TestCreateSpace_ManagersBecomeSpaceAdmins(t *testing.T) {
	t.Parallel()
	members := &recordingMemberStore{}
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(members), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))
	mockStore.On("Exists", mock.Anything, "demo").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	req := newCreateSpaceForBcsTest("demo", 1001, nil)
	req.Managers = []string{"alice", "", "bob", "bob", "carol"}
	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), req)
	require.NoError(t, err)
	mockStore.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(s *model.Space) bool {
		return s.Statistics.MemberCount == 3
	}))

	var admins []string
	for _, m := range members.created {
		require.Equal(t, member.RoleSpaceAdmin, m.RoleCode)
		admins = append(admins, m.UserID)
	}
	require.Equal(t, []string{"alice", "bob", "carol"}, admins)
}

func TestCreateSpace_WithoutManagersRejected(t *testing.T) {
	t.Parallel()
	members := &recordingMemberStore{}
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(members), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := newCreateSpaceForBcsTest("demo", 1001, nil)
	req.Managers = nil
	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Contains(t, err.Error(), "缺少管理员")
	require.Empty(t, members.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateSpace_BlankManagersRejected(t *testing.T) {
	t.Parallel()
	members := &recordingMemberStore{}
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(members), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	req := newCreateSpaceForBcsTest("demo", 1001, nil)
	req.Managers = []string{"", "  "}
	_, err := svc.CreateSpace(testutil.MockContext("u1", "alice", "Alice"), req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Contains(t, err.Error(), "缺少管理员")
	require.Empty(t, members.created)
	mockStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}
