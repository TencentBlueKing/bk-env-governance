package task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func newOperationTestInstance(hasDraft bool) *model.ComponentInstance {
	inst := newTestComponentInstance(
		"cmp-tcaplus", "zone_a", "Zone A", "tcaplus", "system",
		nil, nil,
	)
	inst.InstanceType = model.InstanceTypeManaged
	inst.SpaceID = "s1"
	inst.Status = model.StatusRunning
	inst.InputConfig = model.JSON(`{"app_id":2001,"set_id":3001,"keep_data":true,` +
		`"hooks":[{"name":"notify","event":"beforeUpdate","template":"http-hook"}]}`)
	inst.OutputValues = model.JSON(`{"app_id":2001,"zone_id_list":[10001],"status":{"ready":true}}`)
	inst.HasPendingChanges = false
	inst.PendingChangeType = ""
	inst.DesiredConfig = nil
	if hasDraft {
		inst.HasPendingChanges = true
		inst.PendingChangeType = model.PendingChangeTypeConfigUpdate
		inst.DesiredConfig = model.JSON(`{"app_id":2001,"set_id":3001,"keep_data":false}`)
	}
	return inst
}

func TestResolveComponentInstanceSteps_OperationUsesInputConfig(t *testing.T) {
	for _, hasDraft := range []bool{false, true} {
		name := "无待发布变更"
		if hasDraft {
			name = "存在未发布草稿"
		}
		t.Run(name, func(t *testing.T) {
			store := newMockComponentStore()
			store.addInstance(newOperationTestInstance(hasDraft))
			svc := NewService(WithComponentStore(store))

			steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
				{ActionType: "component_instance", ResourceId: "cmp-tcaplus", Operation: "truncate", TimeoutSeconds: 1800},
			})
			require.NoError(t, err)
			require.Len(t, steps, 1, "操作步骤不展开 Hook 与发布步骤")

			step := steps[0]
			assert.Equal(t, plugin.ActionCustomAction, step.Action)
			assert.Equal(t, "truncate", step.Params["operation"])
			assert.Equal(t, int32(1800), step.Timeout)

			config, ok := step.Params["config"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, true, config["keep_data"], "配置取已发布的 InputConfig")
			assert.Equal(t, []any{float64(10001)}, config["zone_id_list"], "按 Get 规则合并已有输出")
			assert.Equal(t, "s1", step.Params["context"].(map[string]string)["space_id"])
		})
	}
}

func TestResolveComponentInstanceSteps_OperationRequiresInputConfig(t *testing.T) {
	store := newMockComponentStore()
	inst := newOperationTestInstance(false)
	inst.InputConfig = nil
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))

	_, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "cmp-tcaplus", Operation: "truncate"},
	})
	require.Error(t, err)
}

func TestResolveComponentInstanceSteps_OperationResolvesLatestConfigSetScript(t *testing.T) {
	store := newMockComponentStore()
	envID := uint64(9)
	appInst := newTestComponentInstance(
		"cmp-app", "game_svr", "Game Server", "binary-app", "system",
		nil, nil,
	)
	appInst.InstanceType = model.InstanceTypeManaged
	appInst.SpaceID = "s1"
	appInst.EnvironmentID = &envID
	appInst.Status = model.StatusRunning
	appInst.InputConfig = model.JSON(`{"carrier":{"type":"cvm","name":"cvm_group"},"package":{"source":"bkrepo","version":"1.0.0"}}`)
	appInst.OutputValues = model.JSON(`{"instances":[{"ip":"10.0.0.1"}]}`)
	// 即使组件绑定了 v1 的 ConfigSetRefs，自定义脚本仍读取配置集最新版本 v2
	appInst.ConfigSetRefs = model.ConfigSetRefs{{ConfigSet: "game-ops", Version: 1, File: "start.sh", SHA256: "old"}}
	store.addInstance(appInst)

	csSrc := &taskConfigSetSource{
		versions: map[string][]model.ConfigSetFiles{
			"s1/game-ops": {
				{taskConfigSetFile("ops.sh", "echo v1")},
				{taskConfigSetFile("ops.sh", "echo {{ .__env.name }}")},
			},
		},
	}
	svc := NewService(WithComponentStore(store), WithConfigSetSource(csSrc))

	actionParams, err := structpb.NewStruct(map[string]any{
		"configset": "game-ops",
		"file":      "ops.sh",
		"args":      []any{"--flag"},
	})
	require.NoError(t, err)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{
			ActionType:     "component_instance",
			ResourceId:     "cmp-app",
			Operation:      "run_script",
			TimeoutSeconds: 660,
			ActionParams:   actionParams,
		},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	ap, ok := steps[0].Params["action_params"].(map[string]any)
	require.True(t, ok)
	rs, ok := ap["_resolved_script"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "game-ops", rs["configset"])
	assert.Equal(t, 2, rs["version"])
	assert.Equal(t, "ops.sh", rs["file"])
	assert.Equal(t, "echo {{ .__env.name }}", rs["content"])
}
