package environment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// fakeConfigSetSource 按 "<空间>/<配置集>" 保存版本列表（下标 = 版本号 - 1）。
type fakeConfigSetSource struct {
	versions map[string][]model.ConfigSetFiles
	err      error
}

func (f *fakeConfigSetSource) GetVersion(
	_ context.Context, spaceID, name string, version int,
) (*model.ConfigSet, *model.ConfigSetVersion, error) {
	if f.err != nil {
		return nil, nil, f.err
	}
	vs, ok := f.versions[spaceID+"/"+name]
	if !ok {
		return nil, nil, nil
	}
	if version <= 0 {
		version = len(vs)
	}
	if version > len(vs) {
		return &model.ConfigSet{Name: name}, nil, nil
	}
	return &model.ConfigSet{Name: name, LatestVersion: len(vs)},
		&model.ConfigSetVersion{Version: version, Files: vs[version-1]}, nil
}

func configSetFiles(kv ...string) model.ConfigSetFiles {
	out := model.ConfigSetFiles{}
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, model.ConfigSetFile{Name: kv[i], Content: kv[i+1], SHA256: configsetref.Digest(kv[i+1])})
	}
	return out
}

const configSetExpr = `{{ configSetFile "game/avatar.env" }}`

func configSetSpec(t *testing.T, name, content string) *pb.CanvasComponentSpec {
	t.Helper()
	cfg, err := structpb.NewStruct(map[string]any{"content": content})
	require.NoError(t, err)
	return &pb.CanvasComponentSpec{TemplateId: "tpl-mysql", Name: name, ComponentRef: name, InputConfig: cfg}
}

func setupConfigSetCanvas(t *testing.T) (*Service, *mockComponentInstanceStore, *fakeConfigSetSource, string, string) {
	t.Helper()
	svc, compStore, spaceID, envID := setupSaveCanvasHookService(t)
	src := &fakeConfigSetSource{versions: map[string][]model.ConfigSetFiles{
		spaceID + "/game": {configSetFiles("avatar.env", "ip={{ .db.host }}")},
	}}
	svc.configSetSource = src
	return svc, compStore, src, spaceID, envID
}

func TestSaveCanvas_ConfigSetRefKeepsExpressionAndDerivesDependency(t *testing.T) {
	svc, compStore, src, spaceID, envID := setupConfigSetCanvas(t)

	// 文件正文引用 db，app 又被 db 引用时成环：证明依赖推导基于展开后的配置
	_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{
			configSetSpec(t, "app", configSetExpr),
			configSetSpec(t, "db", "{{ .app.port }}"),
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")

	// 画布要求引用的上游在 dependencies 中声明：文件正文中的引用同样受该约束
	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{
			configSetSpec(t, "app", configSetExpr),
			configSetSpec(t, "db", "plain"),
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[db]")

	app0 := configSetSpec(t, "app", configSetExpr)
	app0.Dependencies = []*pb.CanvasDependency{{ComponentRef: "db", IsRequired: true}}
	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{app0, configSetSpec(t, "db", "plain")},
	})
	require.NoError(t, err)
	var app *model.ComponentInstance
	for _, inst := range compStore.instances {
		if inst.Name == "app" {
			app = inst
		}
	}
	require.NotNil(t, app)
	assert.Contains(t, string(app.DesiredConfig), `configSetFile`, "草稿保存原始引用")
	assert.NotContains(t, string(app.DesiredConfig), "ip=")

	// 引用的上游组件不存在时与直接内联行为一致：报告缺失的组件名
	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{configSetSpec(t, "app", configSetExpr)},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db")

	src.err = errors.New("db down")
	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{configSetSpec(t, "app", configSetExpr), configSetSpec(t, "db", "x")},
	})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestSaveCanvas_ConfigSetRefErrors(t *testing.T) {
	svc, _, _, spaceID, envID := setupConfigSetCanvas(t)
	cases := map[string]string{
		"混写":     "#!/bin/sh " + configSetExpr,
		"配置集不存在": `{{ configSetFile "none/a.sh" }}`,
		"文件不存在":  `{{ configSetFile "game/none.sh" }}`,
	}
	for name, content := range cases {
		_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
			SpaceId: spaceID, EnvironmentId: envID,
			Components: []*pb.CanvasComponentSpec{configSetSpec(t, "app", content)},
		})
		require.Error(t, err, name)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}

	// 未注入配置集存储时含引用的配置无法保存
	svc.configSetSource = nil
	_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envID,
		Components: []*pb.CanvasComponentSpec{configSetSpec(t, "app", configSetExpr)},
	})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestPreviewDeploy_ListsConfigSetFileVersionChanges(t *testing.T) {
	svc, compStore, src, spaceID, envID := setupConfigSetCanvas(t)
	src.versions[spaceID+"/game"] = []model.ConfigSetFiles{
		configSetFiles("avatar.env", "v1", "start.sh", "s"),
		configSetFiles("avatar.env", "v2", "start.sh", "s"),
	}
	envDBID := uint64(601)
	cfg := `{"a":"{{ configSetFile \"game/avatar.env\" }}","b":"{{ configSetFile \"game/start.sh\" }}","v":1}`
	compStore.instances["cmp-app"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-app", SpaceID: spaceID, EnvironmentID: &envDBID,
		Name: "app", ComponentType: "binary-app", InputConfig: model.JSON(cfg),
		DesiredConfig:     model.JSON(`{"a":"{{ configSetFile \"game/avatar.env\" }}","b":"{{ configSetFile \"game/start.sh\" }}","v":2}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
		ConfigSetRefs: model.ConfigSetRefs{
			{ConfigSet: "game", Version: 1, File: "avatar.env", SHA256: configsetref.Digest("v1")},
			{ConfigSet: "game", Version: 1, File: "start.sh", SHA256: configsetref.Digest("s")},
		},
	}
	resp, err := svc.PreviewDeploy(context.Background(), &pb.PreviewDeployRequest{SpaceId: spaceID, EnvironmentId: envID})
	require.NoError(t, err)
	require.Len(t, resp.Changes, 1)
	assert.Equal(t, "binary-app", resp.Changes[0].ComponentType)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, resp.Changes[0].PendingChangeType)
	changes := resp.Changes[0].ConfigSetChanges
	require.Len(t, changes, 1, "只列出正文有变化的文件")
	assert.Equal(t, "avatar.env", changes[0].File)
	assert.Equal(t, int32(1), changes[0].FromVersion)
	assert.Equal(t, int32(2), changes[0].ToVersion)
	assert.NotEmpty(t, resp.DeployOrder)
}

func TestRejectGlobalTemplateConfigSetRefs(t *testing.T) {
	vals, err := structpb.NewStruct(map[string]any{"c": configSetExpr})
	require.NoError(t, err)
	comps := []*pb.TemplateComponent{{RefName: "app", DefaultValues: vals}}
	svc := NewService()
	_, err = svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{Components: comps})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = svc.UpdateTemplate(context.Background(), &pb.UpdateTemplateRequest{Components: comps})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.NoError(t, rejectGlobalTemplateConfigSetRefs("sp", comps), "空间级环境模板允许引用")
}

func TestConfigSetChangesPreview_SkipsPendingRemove(t *testing.T) {
	inst := &model.ComponentInstance{HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove}
	assert.Nil(t, configSetChangesPreview(inst, model.ConfigSetRefs{{ConfigSet: "g"}}))
	assert.Nil(t, configSetChangesPreview(nil, nil))
}

func TestValidateApplyManifestComponents_ConfigSetRefs(t *testing.T) {
	plain := &model.ComponentTemplate{TemplateID: "tpl-plain", ComponentType: "plain"}
	svc := NewService(WithConfigSetSource(&fakeConfigSetSource{versions: map[string][]model.ConfigSetFiles{
		"sp/game": {configSetFiles("avatar.env", "ip={{ .sbx_game.ips }} zone={{ .tcaplus_zone.zone_id }}")},
	}}))
	manifest := func(names ...string) *ApplyManifest {
		m := &ApplyManifest{Components: []ApplyManifestComponent{{
			Name: "game_svr", Provider: "system", InstanceType: model.InstanceTypeManaged,
			InputConfig: map[string]any{"config_templates": []any{map[string]any{"content": configSetExpr}}},
		}}}
		for _, n := range names {
			m.Components = append(m.Components, ApplyManifestComponent{
				Name: n, Provider: "system", InstanceType: model.InstanceTypeManaged, InputConfig: map[string]any{"a": 1},
			})
		}
		return m
	}
	templates := map[string]*model.ComponentTemplate{"game_svr": plain, "sbx_game": plain, "tcaplus_zone": plain}

	err := svc.validateApplyManifestComponents(context.Background(), "sp", manifest("sbx_game"), nil, templates)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tcaplus_zone", "报告缺失的上游组件名")

	m := manifest("sbx_game", "tcaplus_zone")
	require.NoError(t, svc.validateApplyManifestComponents(context.Background(), "sp", m, nil, templates))
	assert.Equal(t, configSetExpr,
		m.Components[0].InputConfig["config_templates"].([]any)[0].(map[string]any)["content"], "声明保留引用")

	// 跨空间不可解析
	err = svc.validateApplyManifestComponents(context.Background(), "other", manifest("sbx_game", "tcaplus_zone"), nil, templates)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不存在配置集 game")
}
