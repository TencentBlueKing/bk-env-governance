// Package taskengine provides package functionality.
package taskengine

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestMetadataStore_CRUDAndCAS(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	row := &model.TaskEngineMetadata{
		ProjectID: "p1",
		TaskID:    "t1",
		Status:    "init",
		DagJSON:   model.JSON([]byte(`{"id":"t1","name":"t1","tasks":[]}`)),
	}
	if err := s.Create(ctx, row); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByProjectAndTask(ctx, "p1", "t1")
	if err != nil || got == nil || got.Status != "init" {
		t.Fatalf("GetByProjectAndTask: %+v err=%v", got, err)
	}
	ok, err := s.TryTransitionStatus(ctx, "p1", "t1", "init", "starting")
	if err != nil || !ok {
		t.Fatalf("TryTransitionStatus: ok=%v err=%v", ok, err)
	}
	ok, err = s.TryTransitionStatus(ctx, "p1", "t1", "init", "running")
	if err != nil || ok {
		t.Fatalf("second transition from init should fail: ok=%v err=%v", ok, err)
	}
	claimed, err := s.TryClaimCallbackNotified(ctx, "p1", "t1")
	if err != nil || !claimed {
		t.Fatalf("TryClaimCallbackNotified first: %v %v", claimed, err)
	}
	claimed, err = s.TryClaimCallbackNotified(ctx, "p1", "t1")
	if err != nil || claimed {
		t.Fatalf("TryClaimCallbackNotified second should fail: %v %v", claimed, err)
	}
}

func TestBackfillListFields_归属校验(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{}, &model.Environment{}, &model.ComponentInstance{})
	env := model.Environment{SpaceID: "space-a", EnvironmentID: "env-a"}
	require.NoError(t, db.Create(&env).Error)
	component := model.ComponentInstance{ComponentID: "component-a", SpaceID: env.SpaceID, EnvironmentID: &env.ID}
	require.NoError(t, db.Create(&component).Error)
	const target = `{"params":{"component_id":"component-a"}}`
	cases := []struct {
		id, vars, dag string
		resolved      bool
	}{
		{"components", `{}`, `{"tasks":[` + target + `,` + target + `]}`, true},
		{"environment", `{"environment_id":"env-a"}`, `{}`, true},
		{"partial", `{}`, `{"tasks":[` + target + `,{"params":{"component_id":"missing"}}]}`, false},
		{"conflict", `{"space_id":"space-b","environment_id":"env-a"}`, `{}`, false},
		{"invalid", `{"space_id":42}`, `{}`, false},
		{"unknown", `{}`, `{}`, false},
	}
	for _, c := range cases {
		require.NoError(t, db.Create(&model.TaskEngineMetadata{
			ProjectID: "default", TaskID: c.id, Name: "已有名称", VarsJSON: model.JSON(c.vars), DagJSON: model.JSON(c.dag),
		}).Error)
	}
	for range 2 {
		skipped, err := BackfillListFields(context.Background(), db)
		require.NoError(t, err)
		require.Equal(t, 4, skipped)
	}
	for _, c := range cases {
		var row model.TaskEngineMetadata
		require.NoError(t, db.Where("task_id = ?", c.id).First(&row).Error)
		require.Equal(t, "已有名称", row.Name)
		if c.resolved {
			require.Equal(t, env.SpaceID, row.SpaceID)
			require.Equal(t, env.EnvironmentID, row.EnvironmentID)
		} else {
			require.Empty(t, row.SpaceID)
			require.Empty(t, row.EnvironmentID)
		}
	}
}

// TestMetadataStore_FreshAutoMigrate_DefaultCallbackNotifiedFalse 空库 AutoMigrate 后插入行，
// callback_notified 默认为 false，满足 hook / GetTask fallback 去重 CAS 的前置条件。
func TestMetadataStore_FreshAutoMigrate_DefaultCallbackNotifiedFalse(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	row := &model.TaskEngineMetadata{
		ProjectID: "p0",
		TaskID:    "t0",
		Status:    "success",
		DagJSON:   model.JSON([]byte(`{"id":"t0","name":"t0","tasks":[]}`)),
	}
	require.NoError(t, s.Create(ctx, row))
	got, err := s.GetByProjectAndTask(ctx, "p0", "t0")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.False(t, got.CallbackNotified)
}

func TestMetadataStore_TryResetForRetry_AndRestore(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	// 场景1：首次失败并已通知回调后，TryResetForRetry 应复位为 running + callback_notified=false，
	// 并发第二次复位应失败，且复位后 TryClaimCallbackNotified 可再次成功抢占。
	require.NoError(t, s.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:        "p1",
		TaskID:           "t-retry-1",
		Status:           model.StatusFailed,
		Reason:           "step check failed",
		CallbackNotified: true,
		DagJSON:          model.JSON([]byte(`{"id":"t-retry-1","name":"t-retry-1","tasks":[]}`)),
	}))

	ok, err := s.TryResetForRetry(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.True(t, ok)

	got, err := s.GetByProjectAndTask(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.Equal(t, "starting", got.Status)
	require.Empty(t, got.Reason)
	require.False(t, got.CallbackNotified)

	// 并发重复复位应返回 false
	ok, err = s.TryResetForRetry(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.False(t, ok)

	// 补偿回滚后恢复原状态
	require.NoError(t, s.RestoreAfterRetryError(ctx, "p1", "t-retry-1", model.StatusFailed, "step check failed", true, nil))
	got, err = s.GetByProjectAndTask(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.Equal(t, model.StatusFailed, got.Status)
	require.Equal(t, "step check failed", got.Reason)
	require.True(t, got.CallbackNotified)

	// 再次复位后，终态回调 CAS 可重新抢占成功
	ok, err = s.TryResetForRetry(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.True(t, ok)

	claimed, err := s.TryClaimCallbackNotified(ctx, "p1", "t-retry-1")
	require.NoError(t, err)
	require.True(t, claimed)

	// 场景2：hook 丢失、由 GetTask 兜底将 callback_notified 置为 true 但 status 仍为 running 的任务，同样支持复位
	require.NoError(t, s.Create(ctx, &model.TaskEngineMetadata{
		ProjectID:        "p1",
		TaskID:           "t-retry-fallback",
		Status:           "running",
		CallbackNotified: true,
		DagJSON:          model.JSON([]byte(`{"id":"t-retry-fallback","name":"t-retry-fallback","tasks":[]}`)),
	}))
	ok, err = s.TryResetForRetry(ctx, "p1", "t-retry-fallback")
	require.NoError(t, err)
	require.True(t, ok)
}

func TestMetadataStore_List_FiltersSortAndPagination(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	base := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
	rows := []*model.TaskEngineMetadata{
		{
			ProjectID: "p1", TaskID: "t-1", SpaceID: "sp-1", EnvironmentID: "env-1",
			Name: "部署轻舟环境", Description: "发布 v1.0", TaskType: "environment_deploy",
			Status: "success", Priority: "high", CreatedBy: "alice",
		},
		{
			ProjectID: "p1", TaskID: "t-2", SpaceID: "sp-1", EnvironmentID: "env-2",
			Name: "重启游戏进程", Description: "binary-app restart", TaskType: "component_action",
			Status: "init", Priority: "normal", CreatedBy: "bob",
		},
		{
			ProjectID: "p1", TaskID: "t-3", SpaceID: "sp-1", EnvironmentID: "env-1",
			Name: "清档重建", Description: "tcaplus truncate", TaskType: "component_action",
			Status: "failed", Priority: "high", CreatedBy: "alice", Reason: "zone locked",
		},
		{
			ProjectID: "p1", TaskID: "t-4", SpaceID: "sp-2", EnvironmentID: "env-9",
			Name: "其他空间任务", TaskType: "environment_deploy",
			Status: "running", Priority: "normal", CreatedBy: "charlie",
		},
	}
	for i, r := range rows {
		r.CreatedAt = base.Add(time.Duration(i) * 10 * time.Minute)
		require.NoError(t, s.Create(ctx, r))
	}

	// 按 space_id 查询 + 默认 created_at DESC 排序
	got, total, err := s.List(ctx, &ListFilter{SpaceID: "sp-1", Page: 1, PageSize: 2})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, got, 2)
	require.Equal(t, "t-3", got[0].TaskID)
	require.Equal(t, "t-2", got[1].TaskID)

	// 第二页分页
	got, total, err = s.List(ctx, &ListFilter{SpaceID: "sp-1", Page: 2, PageSize: 2})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, got, 1)
	require.Equal(t, "t-1", got[0].TaskID)

	// 组合筛选：space_id + environment_id + triggered_by + keyword
	got, total, err = s.List(ctx, &ListFilter{
		SpaceID:       "sp-1",
		EnvironmentID: "env-1",
		TriggeredBy:   "alice",
		Keyword:       "清档",
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, got, 1)
	require.Equal(t, "t-3", got[0].TaskID)

	// 状态别名兼容：pending 匹配 init
	got, total, err = s.List(ctx, &ListFilter{SpaceID: "sp-1", Status: "pending"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, got, 1)
	require.Equal(t, "t-2", got[0].TaskID)

	// 时间区间 + 升序排序
	start := base.Add(5 * time.Minute)
	end := base.Add(25 * time.Minute)
	got, total, err = s.List(ctx, &ListFilter{
		SpaceID:   "sp-1",
		StartTime: &start,
		EndTime:   &end,
		SortBy:    "created_at",
		SortOrder: "asc",
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, "t-2", got[0].TaskID)
	require.Equal(t, "t-3", got[1].TaskID)
}

func TestMetadataStore_ListPageLegacyFields(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()
	created := time.Now().UTC().Truncate(time.Second)
	started := created.Add(time.Second)
	finished := created.Add(2 * time.Second)

	cases := []struct {
		taskID      string
		envID       string
		name        string
		creator     string
		dagJSON     string
		wantEnvID   string
		wantName    string
		wantCreator string
	}{
		{
			taskID: "t-full", envID: "e", name: "当前名称", creator: "alice",
			dagJSON:   `{"name":"历史名称"}`,
			wantEnvID: "e", wantName: "当前名称", wantCreator: "alice",
		},
		{
			// 空间级任务 environment_id 合法为空，不应误读 vars_json 覆盖展示字段。
			taskID: "t-space-only", envID: "", name: "空间任务", creator: "alice",
			dagJSON:   `{"name":"历史名称"}`,
			wantEnvID: "", wantName: "空间任务", wantCreator: "alice",
		},
		{
			taskID: "t-missing-name", envID: "e", name: "", creator: "alice",
			dagJSON:   `{"name":"历史名称"}`,
			wantEnvID: "e", wantName: "历史名称", wantCreator: "alice",
		},
		{
			taskID: "t-nonstring-dag-name", envID: "e", name: "", creator: "alice",
			dagJSON:   `{"name":123}`,
			wantEnvID: "e", wantName: "", wantCreator: "alice",
		},
		{
			taskID: "t-missing-creator", envID: "e", name: "当前名称", creator: "",
			dagJSON:   `{"name":"历史名称"}`,
			wantEnvID: "e", wantName: "当前名称", wantCreator: "bob",
		},
		{
			taskID: "t-missing-both", envID: "", name: "", creator: "",
			dagJSON:   `{"name":"历史名称"}`,
			wantEnvID: "old-env", wantName: "历史名称", wantCreator: "bob",
		},
	}
	for _, tc := range cases {
		row := &model.TaskEngineMetadata{
			ProjectID: "p", TaskID: tc.taskID, SpaceID: "s", EnvironmentID: tc.envID,
			Name: tc.name, Description: "desc-" + tc.taskID, TaskType: "custom",
			Status: model.StatusFailed, Priority: "high", CreatedBy: tc.creator,
			TriggerType: "api", TriggerSource: "webhook", Reason: "err-" + tc.taskID,
			StartedAt: &started, FinishedAt: &finished,
			DagJSON:  model.JSON(tc.dagJSON),
			VarsJSON: model.JSON(`{"operator":"bob","environment_id":"old-env","task_type":"old","space_id":"old"}`),
		}
		row.CreatedAt = created
		require.NoError(t, s.Create(ctx, row))
	}

	rows, total, err := s.List(ctx, &ListFilter{SpaceID: "s"})
	require.NoError(t, err)
	require.EqualValues(t, len(cases), total)
	require.Len(t, rows, len(cases))
	for i, got := range rows {
		// 同一创建时间按主键倒序。
		want := cases[len(cases)-1-i]
		require.NotZero(t, got.ID)
		require.Equal(t, want.taskID, got.TaskID)
		require.Equal(t, "s", got.SpaceID)
		require.Equal(t, want.wantEnvID, got.EnvironmentID)
		require.Equal(t, want.wantName, got.Name)
		require.Equal(t, "desc-"+want.taskID, got.Description)
		require.Equal(t, "custom", got.TaskType)
		require.Equal(t, model.StatusFailed, got.Status)
		require.Equal(t, "high", got.Priority)
		require.Equal(t, want.wantCreator, got.CreatedBy)
		require.False(t, got.CreatedAt.IsZero())
		require.False(t, got.UpdatedAt.IsZero())
		require.NotNil(t, got.StartedAt)
		require.NotNil(t, got.FinishedAt)
		require.Equal(t, "api", got.TriggerType)
		require.Equal(t, "webhook", got.TriggerSource)
		require.Equal(t, "err-"+want.taskID, got.Reason)
	}
}
