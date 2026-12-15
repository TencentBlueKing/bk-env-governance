package task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type taskConfigSetSource struct {
	versions map[string][]model.ConfigSetFiles
}

func (f *taskConfigSetSource) GetVersion(
	_ context.Context, spaceID, name string, version int,
) (*model.ConfigSet, *model.ConfigSetVersion, error) {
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
	return &model.ConfigSet{Name: name, LatestVersion: len(vs)}, &model.ConfigSetVersion{Version: version, Files: vs[version-1]}, nil
}

func taskConfigSetFile(name, content string) model.ConfigSetFile {
	return model.ConfigSetFile{Name: name, Content: content, SHA256: configsetref.Digest(content)}
}

func newConfigSetTaskService(t *testing.T) (*Service, *mockComponentInstanceStore) {
	t.Helper()
	store := newMockComponentStore()
	src := &taskConfigSetSource{versions: map[string][]model.ConfigSetFiles{
		"sp/game": {
			{taskConfigSetFile("start.sh", "echo v1"), taskConfigSetFile("avatar.env", "db={{ .mysql_main.host }}")},
			{taskConfigSetFile("start.sh", "echo v2"), taskConfigSetFile("avatar.env", "db={{ .mysql_main.host }}")},
		},
	}}
	return NewService(WithComponentStore(store), WithConfigSetSource(src)), store
}

// 创建任务时展开最新版本写入步骤参数；文件正文中的上游引用参与依赖推导。
func TestResolveSteps_ExpandsConfigSetRefsAndDerivesDependencies(t *testing.T) {
	svc, store := newConfigSetTaskService(t)
	mysql := newTestComponentInstance("comp-mysql", "mysql_main", "MySQL", "mysql", "platform-plugin",
		map[string]any{"port": 3306}, nil)
	mysql.SpaceID = "sp"
	app := newTestComponentInstance("comp-app", "app_svr", "App", "app", "platform-plugin", map[string]any{
		"start": `{{ configSetFile "game/start.sh" }}`,
		"env":   `{{ configSetFile "game/avatar.env" }}`,
	}, nil)
	app.SpaceID = "sp"
	store.addInstance(mysql)
	store.addInstance(app)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-mysql"},
		{ActionType: "component_instance", ResourceId: "comp-app"},
	})
	require.NoError(t, err)
	var appStep map[string]any
	var appDeps []string
	for _, s := range steps {
		if s.StepKey == "app_svr" {
			appStep, appDeps = s.Params, s.Dependencies
		}
	}
	require.NotNil(t, appStep)
	config := appStep["config"].(map[string]any)
	assert.Equal(t, "echo v2", config["start"])
	assert.Equal(t, "db={{ .mysql_main.host }}", config["env"])
	assert.Contains(t, appDeps, "mysql_main", "文件正文中的引用推导出依赖")
	refs, ok := appStep["configset_refs"].(model.ConfigSetRefs)
	require.True(t, ok)
	require.Len(t, refs, 2)
	assert.Equal(t, 2, refs[0].Version)

	// 持久化的草稿仍为引用表达式
	stored, err := store.GetByComponentID(context.Background(), "comp-app")
	require.NoError(t, err)
	assert.Contains(t, string(stored.DesiredConfig), "configSetFile")
}

// 删除按 configset_refs 记录的版本展开生效配置，不受配置集后续修改影响。
func TestResolveSteps_DeleteUsesRecordedConfigSetVersion(t *testing.T) {
	svc, store := newConfigSetTaskService(t)
	app := newTestComponentInstance("comp-app", "app_svr", "App", "app", "platform-plugin", nil, nil)
	app.SpaceID = "sp"
	app.InputConfig = model.JSON(`{"start":"{{ configSetFile \"game/start.sh\" }}"}`)
	app.DesiredConfig = model.JSON(`{"start":"{{ configSetFile \"game/removed.sh\" }}"}`)
	app.PendingChangeType = model.PendingChangeTypeRemove
	app.ConfigSetRefs = model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}}
	store.addInstance(app)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-app"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Equal(t, "echo v1", steps[0].Params["config"].(map[string]any)["start"])
	assert.NotContains(t, steps[0].Params, "configset_refs")
}

func TestResolveSteps_ConfigSetRefMissingFails(t *testing.T) {
	svc, store := newConfigSetTaskService(t)
	app := newTestComponentInstance("comp-app", "app_svr", "App", "app", "platform-plugin",
		map[string]any{"start": `{{ configSetFile "game/none.sh" }}`}, nil)
	app.SpaceID = "sp"
	store.addInstance(app)
	_, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-app"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "none.sh")
}
