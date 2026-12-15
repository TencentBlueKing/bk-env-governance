package action

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/templateutil"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// operationStore 每次读取返回实例副本，并记录整行 Update 与仅写输出两类写入，
// 用于验证操作步骤不会以执行开始时的旧快照覆盖期间被修改的草稿。
type operationStore struct {
	*mockActionComponentStore
	updateCalls  int
	outputWrites []map[string]any
}

func (s *operationStore) GetByComponentID(ctx context.Context, id string) (*storemodel.ComponentInstance, error) {
	inst, err := s.mockActionComponentStore.GetByComponentID(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := *inst
	return &cp, nil
}

func (s *operationStore) Update(ctx context.Context, inst *storemodel.ComponentInstance) error {
	s.updateCalls++
	return s.mockActionComponentStore.Update(ctx, inst)
}

func (s *operationStore) UpdateOutputValues(_ context.Context, id uint64, out storemodel.JSON) error {
	for _, inst := range s.instances {
		if inst.ID == id {
			inst.OutputValues = out
		}
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	s.outputWrites = append(s.outputWrites, m)
	return nil
}

func (s *operationStore) stored(t *testing.T) *storemodel.ComponentInstance {
	t.Helper()
	return s.instances["cmp-tcaplus"]
}

// scriptedPluginClient 按顺序返回预置响应，并在每次调用时执行回调。
type scriptedPluginClient struct {
	requests  []*plugin.ExecuteComponentRequest
	responses []*plugin.ExecuteComponentResponse
	onCall    func(n int, req *plugin.ExecuteComponentRequest)
}

func (c *scriptedPluginClient) ExecuteComponent(
	_ context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	cp := *req
	if req.Config != nil {
		cp.Config, _ = structpb.NewStruct(req.Config.AsMap())
	}
	c.requests = append(c.requests, &cp)
	if c.onCall != nil {
		c.onCall(len(c.requests), req)
	}
	if len(c.responses) == 0 {
		return &plugin.ExecuteComponentResponse{Success: true, ComponentReady: true}, nil
	}
	resp := c.responses[0]
	c.responses = c.responses[1:]
	return resp, nil
}

func mustOutput(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

func newOperationFixture(t *testing.T, client *scriptedPluginClient) (*ComponentInstanceAction, *operationStore) {
	t.Helper()
	store := &operationStore{mockActionComponentStore: newMockActionComponentStore()}
	store.addInstance(&storemodel.ComponentInstance{
		BaseModel:         storemodel.BaseModel{ID: 100},
		ComponentID:       "cmp-tcaplus",
		Name:              "zone_a",
		SpaceID:           "s1",
		ComponentType:     "tcaplus",
		InstanceType:      storemodel.InstanceTypeManaged,
		Status:            storemodel.StatusRunning,
		InputConfig:       storemodel.JSON(`{"app_id":2001}`),
		DesiredConfig:     storemodel.JSON(`{"app_id":2001,"keep_data":false}`),
		HasPendingChanges: true,
		PendingChangeType: storemodel.PendingChangeTypeConfigUpdate,
		OutputValues:      storemodel.JSON(`{"app_id":2001,"status":{"ready":true}}`),
	})
	return &ComponentInstanceAction{pluginClient: client, componentStore: store}, store
}

func operationParams() *ComponentInstanceParams {
	return &ComponentInstanceParams{
		InstanceID: "zone_a", ComponentRef: "zone_a", ComponentID: "cmp-tcaplus",
		ComponentType: "tcaplus", ProviderType: "system", PluginService: "platform-plugin",
		Action: plugin.ActionCustomAction, Operation: "truncate", InstanceType: storemodel.InstanceTypeManaged,
		Config: map[string]any{"app_id": float64(2001)},
	}
}

func assertDeclarationUntouched(t *testing.T, store *operationStore) {
	t.Helper()
	inst := store.stored(t)
	assert.Equal(t, storemodel.StatusRunning, inst.Status)
	assert.True(t, inst.HasPendingChanges)
	assert.Equal(t, storemodel.PendingChangeTypeConfigUpdate, inst.PendingChangeType)
	assert.JSONEq(t, `{"app_id":2001}`, string(inst.InputConfig))
	assert.JSONEq(t, `{"app_id":2001,"keep_data":false}`, string(inst.DesiredConfig))
	assert.Zero(t, store.updateCalls, "操作步骤不得整行回写组件实例")
}

func TestOperation_SyncSuccessOnlyWritesOutput(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{{
		Success: true, ComponentReady: true,
		Output: mustOutput(t, map[string]any{"last_apply": map[string]any{"action": "truncate"}}),
	}}}
	a, store := newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	p := operationParams()

	require.NoError(t, a.Run(ctx, p))
	require.NoError(t, a.RunAfter(ctx, p))

	require.Len(t, client.requests, 1)
	req := client.requests[0]
	assert.Equal(t, plugin.ActionCustomAction, req.Action)
	cfg := req.Config.AsMap()
	assert.Equal(t, map[string]any{
		"name": "truncate", "task_id": "wf-1", "step_key": "zone_a", "legacy_job_names": true,
	}, cfg[plugin.ConfigKeyCustomAction])
	assert.Equal(t, "tcaplus", cfg["component_type"])
	assert.Equal(t, "s1", req.Context["space_id"])

	output := decodeJSONMap(t, store.stored(t).OutputValues)
	assert.Equal(t, map[string]any{"action": "truncate"}, output["last_apply"])
	assert.Equal(t, float64(2001), output["app_id"], "保留已有输出")
	assertDeclarationUntouched(t, store)
}

func TestOperation_NoPendingChangesStillExecutes(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{{
		Success: true, ComponentReady: true,
		Output: mustOutput(t, map[string]any{"last_apply": map[string]any{"action": "truncate"}}),
	}}}
	a, store := newOperationFixture(t, client)
	inst := store.stored(t)
	inst.HasPendingChanges = false
	inst.PendingChangeType = ""
	inst.DesiredConfig = nil
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	p := operationParams()

	require.NoError(t, a.Run(ctx, p))
	require.NoError(t, a.RunAfter(ctx, p))

	require.Len(t, client.requests, 1, "无待发布变更时操作步骤仍须调用插件")
	assert.Equal(t, plugin.ActionCustomAction, client.requests[0].Action)
	stored := store.stored(t)
	assert.Equal(t, map[string]any{"action": "truncate"}, decodeJSONMap(t, stored.OutputValues)["last_apply"])
	assert.Equal(t, storemodel.StatusRunning, stored.Status)
	assert.False(t, stored.HasPendingChanges)
	assert.Empty(t, stored.DesiredConfig)
	assert.Zero(t, store.updateCalls)
}

func TestOperation_UsesLatestPersistedOutput(t *testing.T) {
	client := &scriptedPluginClient{}
	a, store := newOperationFixture(t, client)
	// 步骤参数是建任务时的快照；执行前另一次执行已落库外部事务（任务重试或并发操作）
	store.stored(t).OutputValues = storemodel.JSON(
		`{"app_id":2001,"pending_tasks":[{"ref_id":"tx-1"}],"last_apply":{"action":"truncate"}}`)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")
	p := operationParams()
	p.Config["pending_tasks"] = []any{}

	require.NoError(t, a.Run(ctx, p))

	cfg := client.requests[0].Config.AsMap()
	assert.Equal(t, []any{map[string]any{"ref_id": "tx-1"}}, cfg["pending_tasks"], "插件须看到最新持久化的 pending_tasks")
	assert.Equal(t, map[string]any{"action": "truncate"}, cfg["last_apply"])
	assert.Equal(t, "tcaplus", cfg["component_type"], "路由字段不被输出覆盖")
}

func TestOperation_AsyncPersistsBeforePollingAndPollsWithGet(t *testing.T) {
	var outputAtPoll map[string]any
	var store *operationStore
	client := &scriptedPluginClient{
		responses: []*plugin.ExecuteComponentResponse{
			{
				Success: true, ComponentReady: false, ComponentPhase: "Pending",
				Output: mustOutput(t, map[string]any{"pending_tasks": []any{map[string]any{"task_id": "tx-1"}}}),
			},
			{
				Success: true, ComponentReady: true, ComponentPhase: "Running",
				Output: mustOutput(t, map[string]any{"pending_tasks": []any{}}),
			},
		},
	}
	client.onCall = func(n int, _ *plugin.ExecuteComponentRequest) {
		if n == 2 {
			outputAtPoll = decodeJSONMap(t, store.stored(t).OutputValues)
		}
	}
	var a *ComponentInstanceAction
	a, store = newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, a.Run(ctx, operationParams()))

	require.Len(t, client.requests, 2)
	assert.Equal(t, ActionGet, client.requests[1].Action)
	assert.NotContains(t, client.requests[1].Config.AsMap(), plugin.ConfigKeyCustomAction)
	require.NotNil(t, outputAtPoll, "轮询前应已持久化首次输出")
	assert.NotEmpty(t, outputAtPoll["pending_tasks"], "外部事务标识须在轮询前落库")

	output := decodeJSONMap(t, store.stored(t).OutputValues)
	assert.Empty(t, output["pending_tasks"])
	assert.GreaterOrEqual(t, len(store.outputWrites), 2)
	assertDeclarationUntouched(t, store)
}

func TestOperation_PublishesFinalOutputToStepResult(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{
		{
			Success: true, ComponentReady: false,
			Output: mustOutput(t, map[string]any{"pending_tasks": []any{map[string]any{"task_id": "tx-1"}}}),
		},
		{
			Success: true, ComponentReady: true,
			Output: mustOutput(t, map[string]any{"pending_tasks": []any{}, "last_apply": map[string]any{"result": "success"}}),
		},
	}}
	a, _ := newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, a.Run(ctx, operationParams()))

	raw, ok := ctx.ShareData().GetString("zone_a")
	require.True(t, ok, "步骤结果应写入 ShareData 供任务详情展示")
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &out))
	assert.Equal(t, map[string]any{"result": "success"}, out["last_apply"])
	assert.Equal(t, float64(2001), out["app_id"], "以已持久化输出为基线")
}

func TestOperation_PollFailurePublishesOutputToStepResult(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{
		{Success: true, ComponentReady: false, Output: mustOutput(t, map[string]any{"pending_tasks": []any{"tx-1"}})},
		{
			Success: true, ComponentPhase: "Failed", ComponentMessage: "清档事务失败",
			Output: mustOutput(t, map[string]any{"last_apply": map[string]any{"result": "failed"}}),
		},
	}}
	a, _ := newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.Error(t, a.Run(ctx, operationParams()))
	raw, ok := ctx.ShareData().GetString("zone_a")
	require.True(t, ok)
	assert.Contains(t, raw, `"result":"failed"`)
}

func TestOperation_PluginFailureKeepsComponentStatus(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{{
		Success: false, ErrorCode: "PRECONDITION_FAILED", ErrorMessage: "存在进行中的清档操作",
	}}}
	a, store := newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := a.Run(ctx, operationParams())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "存在进行中的清档操作")
	assertDeclarationUntouched(t, store)
}

func TestOperation_PollFailedPhaseKeepsComponentStatus(t *testing.T) {
	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{
		{
			Success: true, ComponentReady: false,
			Output: mustOutput(t, map[string]any{"pending_tasks": []any{map[string]any{"task_id": "tx-1"}}}),
		},
		{
			Success: true, ComponentReady: false, ComponentPhase: "Failed", ComponentMessage: "清档事务失败",
			Output: mustOutput(t, map[string]any{"last_apply": map[string]any{"action": "truncate", "result": "failed"}}),
		},
	}}
	a, store := newOperationFixture(t, client)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := a.Run(ctx, operationParams())
	require.Error(t, err)
	output := decodeJSONMap(t, store.stored(t).OutputValues)
	assert.Equal(t, "failed", output["last_apply"].(map[string]any)["result"])
	assertDeclarationUntouched(t, store)
}

func TestOperation_BinaryAppDynamicContextStepResultAndActiveLock(t *testing.T) {
	db := testutil.SetupTestDB(t, &storemodel.ComponentTemplate{})
	tplStore := componentstore.NewMySQLComponentTemplateStore(db)
	require.NoError(t, tplStore.Create(context.Background(), &storemodel.ComponentTemplate{
		TemplateID: binaryTemplateID, Name: "binary-app", Version: "v1", ComponentType: "binary-app",
		Layer: "application",
		Application: storemodel.JSON(`{"flow":"binary","carrierTypes":["cvm","sandbox"],` +
			`"endpointKind":"instances","dynamicReleaseSteps":true}`),
	}))

	client := &scriptedPluginClient{responses: []*plugin.ExecuteComponentResponse{{
		Success: true, ComponentReady: true,
		Output: mustOutput(t, map[string]any{
			"last_custom_action": map[string]any{"action": "run_script", "result": "success"},
			plugin.OutputKeyStepResult: map[string]any{
				"job_link": "https://job.example.com/123",
				"hosts":    []any{map[string]any{"ip": "10.0.0.1", "exit_code": float64(0), "log_tail": "secret-log"}},
			},
		}),
	}}}

	envID := uint64(7)
	store := &operationStore{mockActionComponentStore: newMockActionComponentStore()}
	store.addInstance(&storemodel.ComponentInstance{
		BaseModel:     storemodel.BaseModel{ID: 101},
		ComponentID:   "cmp-app",
		Name:          "game_svr",
		SpaceID:       "s1",
		EnvironmentID: &envID,
		TemplateID:    binaryTemplateID,
		ComponentType: "binary-app",
		InstanceType:  storemodel.InstanceTypeManaged,
		Status:        storemodel.StatusRunning,
		InputConfig:   storemodel.JSON(`{"carrier":{"type":"cvm","name":"cvm_group"},"package":{"source":"bkrepo","version":"1.0.0"}}`),
		OutputValues:  storemodel.JSON(`{"instances":[{"ip":"10.0.0.1"}],"_active_action":{"task_id":"wf-app","action":"run_script"}}`),
	})

	locker := lock.NewLocal()
	a := (&ComponentInstanceAction{pluginClient: client, componentStore: store}).
		WithTemplateStore(tplStore).
		WithHostLocker(locker)

	p := &ComponentInstanceParams{
		InstanceID: "game_svr", ComponentRef: "game_svr", ComponentID: "cmp-app",
		ComponentType: "binary-app", ProviderType: "system", PluginService: "platform-plugin",
		Action: plugin.ActionCustomAction, Operation: "run_script", InstanceType: storemodel.InstanceTypeManaged,
		Config: map[string]any{
			"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
			"package": map[string]any{"source": "bkrepo", "version": "1.0.0"},
		},
		ActionParams: templateutil.EscapeValue(map[string]any{
			"configset": "game",
			"file":      "ops.sh",
			"args":      []any{"{{literal-not-template}}"},
			"_resolved_script": map[string]any{
				"configset": "game", "version": 2, "file": "ops.sh",
				"content": "echo {{ .cvm_group.bk_biz_id }}",
			},
		}).(map[string]any),
		RenderData: map[string]any{
			"cvm_group": carrierOutput("10.0.0.1"),
		},
	}

	ctx := createMockExecuteContext(t, "wf-app", "task-app")
	require.NoError(t, a.RunBefore(ctx, p))
	require.NoError(t, a.Run(ctx, p))

	// 验证插件收到 _carrier、task_id、渲染后的脚本正文，但用户 args 保持字面量
	require.Len(t, client.requests, 1)
	cfg := client.requests[0].Config.AsMap()
	assert.NotNil(t, cfg[plugin.ConfigKeyCarrier])
	actCtx := cfg[plugin.ConfigKeyCustomAction].(map[string]any)
	assert.Equal(t, "wf-app", actCtx["task_id"])
	ap := actCtx["params"].(map[string]any)
	assert.Equal(t, []any{"{{literal-not-template}}"}, ap["args"])
	assert.Equal(t, "echo 100148", ap["_resolved_script"].(map[string]any)["content"])

	// OutputValues 中只保存 last_custom_action 与原有 instances，不含 _step_result 与 _active_action
	saved := decodeJSONMap(t, store.instances["cmp-app"].OutputValues)
	assert.NotContains(t, saved, plugin.OutputKeyStepResult)
	assert.NotContains(t, saved, outputKeyActiveAction)
	assert.NotNil(t, saved["last_custom_action"])
	assert.NotNil(t, saved["instances"])

	// ShareData 包含完整的 _step_result
	raw, ok := ctx.ShareData().GetString("game_svr")
	require.True(t, ok)
	var shared map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &shared))
	assert.Contains(t, shared, plugin.OutputKeyStepResult)
}

func TestOperation_ConcurrentActionRejectedWithoutClearingActiveMarker(t *testing.T) {
	locker := lock.NewLocal()
	unlock, acquired, err := locker.TryLock(context.Background(), operationLockKeyPrefix+"cmp-tcaplus")
	require.NoError(t, err)
	require.True(t, acquired)
	defer unlock()

	client := &scriptedPluginClient{}
	a, store := newOperationFixture(t, client)
	a.WithHostLocker(locker)
	store.stored(t).OutputValues = storemodel.JSON(`{"app_id":2001,"_active_action":{"task_id":"wf-running","action":"truncate"}}`)

	ctx := createMockExecuteContext(t, "wf-second", "task-second")
	err = a.Run(ctx, operationParams())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "已有正在执行的自定义动作")
	assert.Empty(t, client.requests, "未获得锁时不得调用插件")

	// 正在运行任务的 _active_action 必须保留
	saved := decodeJSONMap(t, store.stored(t).OutputValues)
	assert.Contains(t, saved, outputKeyActiveAction)
}

func TestOperation_UsesFrozenConfigAndLatestOutput(t *testing.T) {
	// 建单快照不能被其他发布写入的新 InputConfig 替换；输出仍然实时合并。
	client := &scriptedPluginClient{
		responses: []*plugin.ExecuteComponentResponse{{
			Success:        true,
			ComponentReady: true,
			Output:         mustOutput(t, map[string]any{"status": map[string]any{"ready": true}}),
		}},
	}
	a, store := newOperationFixture(t, client)
	store.stored(t).InputConfig = storemodel.JSON(`{"app_id":2001,"table_version":"v2_updated"}`)
	store.stored(t).OutputValues = storemodel.JSON(`{"zone_id":10002,"status":{"ready":true}}`)

	p := operationParams()
	p.Config = map[string]any{"app_id": 2001, "table_version": "v1_snapshot"}

	ctx := createMockExecuteContext(t, "wf-update-then-op", "task-op")
	require.NoError(t, a.Run(ctx, p))

	require.Len(t, client.requests, 1)
	sentCfg := client.requests[0].Config.AsMap()
	assert.Equal(t, "v1_snapshot", sentCfg["table_version"], "应保留建单配置快照")
	assert.Equal(t, float64(10002), sentCfg["zone_id"], "同时叠加最新 OutputValues")
}

func TestOperation_PreservesExpandedSnapshotWhenInputConfigHasConfigSetRefs(t *testing.T) {
	// 若 DB 中 InputConfig 含未展开的 configSetFile 引用，不得覆盖建单阶段已展开的快照配置。
	client := &scriptedPluginClient{
		responses: []*plugin.ExecuteComponentResponse{{
			Success:        true,
			ComponentReady: true,
			Output:         mustOutput(t, map[string]any{"status": map[string]any{"ready": true}}),
		}},
	}
	a, store := newOperationFixture(t, client)
	store.stored(t).InputConfig = storemodel.JSON(`{"script":"{{ configSetFile \"ops/stop.sh\" }}"}`)

	p := operationParams()
	p.Config = map[string]any{"script": "echo expanded-script"}

	ctx := createMockExecuteContext(t, "wf-cs-op", "task-op")
	require.NoError(t, a.Run(ctx, p))

	require.Len(t, client.requests, 1)
	sentCfg := client.requests[0].Config.AsMap()
	assert.Equal(t, "echo expanded-script", sentCfg["script"], "含 configSetFile 时保留建单展开快照")
}
