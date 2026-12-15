package configset

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	configsetstore "github.com/Tencent/bk-env-governance/pkg/store/configset"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

const spaceID = "space-a"

type fixture struct {
	svc        *Service
	h          *Handler
	configsets configsetstore.Store
	instances  componentstore.ComponentInstanceStore
	envs       environmentstore.EnvironmentStore
	env        *model.Environment
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := testutil.SetupTestDB(t, &model.ConfigSet{}, &model.ConfigSetVersion{}, &model.ComponentInstance{},
		&model.Environment{}, &model.Space{})
	f := &fixture{
		configsets: configsetstore.NewMySQLStore(db),
		instances:  componentstore.NewMySQLComponentInstanceStore(db),
		envs:       environmentstore.NewMySQLEnvironmentStore(db),
	}
	spaces := spacestore.NewMySQLStore(db)
	require.NoError(t, spaces.Create(context.Background(), &model.Space{SpaceID: spaceID, Name: "a", Status: "active"}))
	f.env = &model.Environment{EnvironmentID: "env-1", SpaceID: spaceID, Name: "dev", Status: model.StatusRunning}
	require.NoError(t, f.envs.Create(context.Background(), f.env))
	f.svc = NewService(f.configsets,
		WithSpaceStore(spaces),
		WithComponentInstanceStore(f.instances),
		WithEnvironmentStore(f.envs),
	)
	f.h = NewHandler(f.svc)
	return f
}

func files(kv ...string) []*pb.ConfigSetFile {
	out := make([]*pb.ConfigSetFile, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, &pb.ConfigSetFile{Name: kv[i], Content: kv[i+1]})
	}
	return out
}

func grpcCode(err error) codes.Code {
	return status.Code(err)
}

func (f *fixture) create(t *testing.T, name string, kv ...string) *pb.ConfigSet {
	t.Helper()
	resp := &pb.CreateConfigSetResponse{}
	require.NoError(t, f.h.CreateConfigSet(context.Background(), &pb.CreateConfigSetRequest{
		SpaceId: spaceID, Name: name, DisplayName: "游戏", Files: files(kv...), Memo: "init",
	}, resp))
	return resp.ConfigSet
}

func TestCreateAndGet(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	b := f.create(t, "kingswar-game", "start.sh", "echo {{ .GAME_VER }}", "avatar.env", "ip={{ .sbx_game.ips }}")
	assert.Equal(t, int32(1), b.LatestVersion)
	assert.Equal(t, int32(2), b.FileCount)
	assert.True(t, strings.HasPrefix(b.ConfigSetId, "configset-"))
	assert.Equal(t, configsetref.Digest("echo {{ .GAME_VER }}"), b.Files[0].Sha256)

	got := &pb.GetConfigSetResponse{}
	require.NoError(t, f.h.GetConfigSet(ctx, &pb.GetConfigSetRequest{SpaceId: spaceID, Name: "kingswar-game"}, got))
	assert.Equal(t, "echo {{ .GAME_VER }}", got.ConfigSet.Files[0].Content)

	err := f.h.CreateConfigSet(ctx, &pb.CreateConfigSetRequest{
		SpaceId: spaceID, Name: "kingswar-game", Files: files("a", "b"),
	}, &pb.CreateConfigSetResponse{})
	assert.Equal(t, codes.AlreadyExists, grpcCode(err))

	bad := []*pb.CreateConfigSetRequest{
		{SpaceId: "", Name: "x", Files: files("a", "b")},
		{SpaceId: spaceID, Name: "Bad_Name", Files: files("a", "b")},
		{SpaceId: spaceID, Name: "x", Files: nil},
		{SpaceId: spaceID, Name: "x", Files: files("a", `{{ configSetFile "y/z" }}`)},
	}
	for i, req := range bad {
		_, err := f.svc.CreateConfigSet(ctx, req)
		assert.Equal(t, codes.InvalidArgument, grpcCode(err), "case %d", i)
	}
	_, err = f.svc.CreateConfigSet(ctx, &pb.CreateConfigSetRequest{SpaceId: "space-none", Name: "x", Files: files("a", "b")})
	assert.Equal(t, codes.NotFound, grpcCode(err))

	_, err = f.svc.GetConfigSet(ctx, &pb.GetConfigSetRequest{SpaceId: spaceID, Name: "none"})
	assert.Equal(t, codes.NotFound, grpcCode(err))

}

func TestUpdate_VersioningAndConflict(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.create(t, "game", "start.sh", "v1", "stop.sh", "stop")

	// 只改展示名：不新增版本
	resp := &pb.UpdateConfigSetResponse{}
	require.NoError(t, f.h.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "game", ExpectedVersion: 1, DisplayName: "新名",
		Files: files("start.sh", "v1", "stop.sh", "stop"),
	}, resp))
	assert.False(t, resp.VersionCreated)
	assert.Equal(t, int32(2), resp.ConfigSet.LatestVersion)
	assert.EqualValues(t, 1, resp.ConfigSet.Version)
	_, err := f.svc.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{SpaceId: spaceID, Name: "game", ExpectedVersion: 1, Files: files("start.sh", "v2")})
	assert.Equal(t, codes.Aborted, grpcCode(err))
	assert.Equal(t, "新名", resp.ConfigSet.DisplayName)

	// 文件变化：新增版本
	resp = &pb.UpdateConfigSetResponse{}
	require.NoError(t, f.h.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "game", ExpectedVersion: 2, Memo: "改启动脚本",
		Files: files("start.sh", "v2", "check.sh", "ok"),
	}, resp))
	assert.True(t, resp.VersionCreated)
	assert.Equal(t, int32(3), resp.ConfigSet.LatestVersion)
	ops := map[string]string{}
	for _, c := range resp.Changes {
		ops[c.Name] = c.Op
	}
	assert.Equal(t, map[string]string{"start.sh": "modified", "check.sh": "added", "stop.sh": "removed"}, ops)

	// 仅调整文件分组：持久化新分组且正文变更列表为空
	resp = &pb.UpdateConfigSetResponse{}
	require.NoError(t, f.h.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "game", ExpectedVersion: 3, Memo: "设置文件分组",
		Files: []*pb.ConfigSetFile{
			{Name: "start.sh", Content: "v2", Group: " 生命周期 "},
			{Name: "check.sh", Content: "ok", Group: "生命周期"},
		},
	}, resp))
	assert.True(t, resp.VersionCreated)
	assert.Equal(t, int32(4), resp.ConfigSet.LatestVersion)
	assert.Empty(t, resp.Changes)
	assert.Equal(t, "生命周期", resp.ConfigSet.Files[0].Group)
	assert.Equal(t, "生命周期", resp.ConfigSet.Files[1].Group)

	// 期望版本过期
	_, err = f.svc.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "game", ExpectedVersion: 1, Files: files("start.sh", "v3"),
	})
	assert.Equal(t, codes.Aborted, grpcCode(err))
	assert.Equal(t, "配置集已被他人修改，请刷新后重试", status.Convert(err).Message(), "冲突信息不暴露版本号")

	// 旧版本仍可读
	_, v1, err := f.configsets.GetVersion(ctx, spaceID, "game", 1)
	require.NoError(t, err)
	assert.Equal(t, "v1", v1.Files[0].Content)

	_, err = f.svc.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{SpaceId: spaceID, Name: "game", Files: files("a", "b")})
	assert.Equal(t, codes.InvalidArgument, grpcCode(err))
	_, err = f.svc.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "none", ExpectedVersion: 1, Files: files("a", "b"),
	})
	assert.Equal(t, codes.NotFound, grpcCode(err))
	_, err = f.svc.UpdateConfigSet(ctx, &pb.UpdateConfigSetRequest{
		SpaceId: spaceID, Name: "game", ExpectedVersion: 4, Files: files("a/b", "b"),
	})
	assert.Equal(t, codes.InvalidArgument, grpcCode(err))
}

func TestListAndReferences(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.create(t, "game", "start.sh", "echo", "avatar.env", "x")
	f.create(t, "unused", "a", "b")

	envID := f.env.ID
	ref := `{"deploy":{"scripts":[{"content":"{{ configSetFile \"game/start.sh\" }}"}]}}`
	require.NoError(t, f.instances.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-eff", SpaceID: spaceID, EnvironmentID: &envID, Name: "app",
		InputConfig:   model.JSON(ref),
		ConfigSetRefs: model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}},
	}))
	require.NoError(t, f.instances.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-draft", SpaceID: spaceID, EnvironmentID: &envID, Name: "app2",
		DesiredConfig:     model.JSON(`{"c":"{{ configSetFile \"game/avatar.env\" }}"}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd,
	}))
	require.NoError(t, f.instances.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-del", SpaceID: spaceID, EnvironmentID: &envID, Name: "app3",
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		ConfigSetRefs: model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}},
	}))
	// 空间级公共组件：草稿与生效配置同时引用，只计一次
	require.NoError(t, f.instances.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-space", SpaceID: spaceID, Name: "shared",
		InputConfig: model.JSON(ref), DesiredConfig: model.JSON(ref),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}))
	// 未引用的组件
	require.NoError(t, f.instances.Create(ctx, &model.ComponentInstance{
		ComponentID: "cmp-none", SpaceID: spaceID, EnvironmentID: &envID, Name: "other",
		InputConfig: model.JSON(`{"c":"plain"}`),
	}))

	list := &pb.ListConfigSetsResponse{}
	require.NoError(t, f.h.ListConfigSets(ctx, &pb.ListConfigSetsRequest{SpaceId: spaceID, PageSize: 500}, list))
	require.Len(t, list.ConfigSets, 2)
	assert.Equal(t, int32(100), list.PageSize)
	assert.Equal(t, "game", list.ConfigSets[0].Name)
	assert.Equal(t, int32(4), list.ConfigSets[0].ReferenceCount)
	assert.Equal(t, int32(2), list.ConfigSets[0].FileCount)
	assert.Empty(t, list.ConfigSets[0].Files, "列表不含正文")
	assert.Equal(t, int32(0), list.ConfigSets[1].ReferenceCount)

	refs := &pb.ListConfigSetReferencesResponse{}
	require.NoError(t, f.h.ListConfigSetReferences(ctx, &pb.ListConfigSetReferencesRequest{SpaceId: spaceID, Name: "game"}, refs))
	got := map[string]string{}
	for _, r := range refs.References {
		got[r.ComponentId] = r.EnvironmentName + "/" + r.ComponentName
	}
	assert.Equal(t, map[string]string{
		"cmp-eff": "dev/app", "cmp-draft": "dev/app2", "cmp-del": "dev/app3", "cmp-space": "/shared",
	}, got, "生效配置、草稿与待删除实例的 configset_refs 均计为引用，每个组件一条")

	// 引用保护
	err := f.h.DeleteConfigSet(ctx, &pb.DeleteConfigSetRequest{SpaceId: spaceID, Name: "game"}, &emptypb.Empty{})
	assert.Equal(t, codes.FailedPrecondition, grpcCode(err))
	assert.Contains(t, err.Error(), "仍被 4 个组件引用")
	assert.Contains(t, err.Error(), "dev/app、dev/app2、dev/app3、shared")

	require.NoError(t, f.h.DeleteConfigSet(ctx, &pb.DeleteConfigSetRequest{SpaceId: spaceID, Name: "unused"}, &emptypb.Empty{}))
	_, err = f.svc.GetConfigSet(ctx, &pb.GetConfigSetRequest{SpaceId: spaceID, Name: "unused"})
	assert.Equal(t, codes.NotFound, grpcCode(err))
	err = f.svc.DeleteConfigSet(ctx, &pb.DeleteConfigSetRequest{SpaceId: spaceID, Name: "unused"})
	assert.Equal(t, codes.NotFound, grpcCode(err))
	_, err = f.svc.ListConfigSetReferences(ctx, &pb.ListConfigSetReferencesRequest{SpaceId: spaceID, Name: "unused"})
	assert.Equal(t, codes.NotFound, grpcCode(err))
}

func TestReferencedConfigSets(t *testing.T) {
	ref := func(b, f string) model.JSON {
		return model.JSON(`{"c":"{{ configSetFile \"` + b + "/" + f + `\" }}"}`)
	}
	got := referencedConfigSets(&model.ComponentInstance{
		InputConfig: ref("a", "x"), DesiredConfig: ref("b", "y"),
		ConfigSetRefs: model.ConfigSetRefs{{ConfigSet: "c", File: "z"}},
	})
	assert.Equal(t, map[string]struct{}{"a": {}, "b": {}, "c": {}}, got)
	assert.Empty(t, referencedConfigSets(&model.ComponentInstance{InputConfig: model.JSON(`{bad`)}))
}

func TestDescribeReferences_Truncates(t *testing.T) {
	refs := make([]*pb.ConfigSetReference, 12)
	for i := range refs {
		refs[i] = &pb.ConfigSetReference{ComponentName: "c", EnvironmentName: "e"}
	}
	got := describeReferences(refs)
	assert.Equal(t, 10, strings.Count(got, "e/c"))
	assert.True(t, strings.HasSuffix(got, " 等"))
}

func TestValidateMeta(t *testing.T) {
	long := make([]rune, maxMemoLen+1)
	for i := range long {
		long[i] = 'x'
	}
	assert.Error(t, validateMeta("", string(long)))
	assert.Error(t, validateMeta(string(long), ""))
	assert.NoError(t, validateMeta("a", "b"))
}
