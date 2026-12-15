package hookexecution

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestMySQLStore_CreateAndLatestByComponent(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.HookExecutionLog{})
	store := NewMySQLStore(db)
	ctx := context.Background()
	envID := uint64(1001)
	now := time.Now()

	first := &model.HookExecutionLog{
		ComponentID:   "comp-1",
		ComponentName: "mysql",
		ComponentType: "mysql",
		EnvironmentID: &envID,
		HookName:      "hk-before",
		TaskID:        "task-1",
		StepKey:       "create#before#hk-before",
		HookEvent:     model.HookEventBeforeCreate,
		TemplateRef:   "http-hook",
		Status:        model.HookStatusFailed,
		StartedAt:     &now,
		InputSnapshot: model.JSON(`{"url":"http://example.com/old"}`),
	}
	require.NoError(t, store.Create(ctx, first))

	second := &model.HookExecutionLog{
		ComponentID:   "comp-1",
		ComponentName: "mysql",
		ComponentType: "mysql",
		EnvironmentID: &envID,
		HookName:      "hk-before",
		TaskID:        "task-2",
		StepKey:       "create#before#hk-before",
		HookEvent:     model.HookEventBeforeCreate,
		TemplateRef:   "http-hook",
		Status:        model.HookStatusExecuted,
		StartedAt:     &now,
		OutputValues:  model.JSON(`{"ok":true}`),
	}
	require.NoError(t, store.Create(ctx, second))

	got, err := store.LatestByComponent(ctx, "comp-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, second.TaskID, got.TaskID)
	require.Equal(t, model.HookStatusExecuted, got.Status)
}

func TestMySQLStore_UpdateStatus(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.HookExecutionLog{})
	store := NewMySQLStore(db)
	ctx := context.Background()

	log := &model.HookExecutionLog{
		ComponentID: "comp-1",
		HookName:    "hk-after",
		TaskID:      "task-1",
		StepKey:     "create#after#hk-after",
		HookEvent:   model.HookEventAfterCreate,
		TemplateRef: "http-hook",
		Status:      model.HookStatusRunning,
	}
	require.NoError(t, store.Create(ctx, log))

	endedAt := time.Now()
	require.NoError(t, store.UpdateStatus(ctx, log.ID, StatusUpdate{
		Status:        model.HookStatusExecuted,
		StatusMessage: "ok",
		EndedAt:       &endedAt,
		OutputValues:  model.JSON(`{"statusCode":200}`),
	}))

	got, err := store.LatestByComponent(ctx, "comp-1")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, model.HookStatusExecuted, got.Status)
	require.Equal(t, "ok", got.StatusMessage)
	require.Equal(t, model.JSON(`{"statusCode":200}`), got.OutputValues)
	require.NotNil(t, got.EndedAt)
}

func TestMySQLStore_LatestByHookNames(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.HookExecutionLog{})
	store := NewMySQLStore(db)
	ctx := context.Background()

	rows := []*model.HookExecutionLog{
		{ComponentID: "comp-1", HookName: "hk-1", TaskID: "task-1", StepKey: "s1", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusFailed},
		{ComponentID: "comp-1", HookName: "hk-1", TaskID: "task-2", StepKey: "s2", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusExecuted},
		{ComponentID: "comp-1", HookName: "hk-2", TaskID: "task-2", StepKey: "s3", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusRunning},
		{ComponentID: "comp-2", HookName: "hk-1", TaskID: "task-2", StepKey: "s4", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusSkipped},
	}
	for _, row := range rows {
		require.NoError(t, store.Create(ctx, row))
	}

	got, err := store.LatestByHookNames(ctx, "comp-1", []string{"hk-1", "hk-2"})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, model.HookStatusExecuted, got["hk-1"].Status)
	require.Equal(t, model.HookStatusRunning, got["hk-2"].Status)
}

func TestLatestByHookNames(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.HookExecutionLog{})
	store := NewMySQLStore(db)
	ctx := context.Background()
	for _, row := range []*model.HookExecutionLog{
		{ComponentID: "comp-name", HookName: "notify", TaskID: "task-1", StepKey: "s1", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusFailed},
		{ComponentID: "comp-name", HookName: "notify", TaskID: "task-2", StepKey: "s2", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusExecuted},
		{ComponentID: "comp-name", HookName: "audit", TaskID: "task-2", StepKey: "s3", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusExecuted},
	} {
		require.NoError(t, store.Create(ctx, row))
	}

	nameStore, ok := store.(interface {
		LatestByHookNames(context.Context, string, []string) (map[string]*model.HookExecutionLog, error)
	})
	require.True(t, ok, "Store 缺少 LatestByHookNames")
	got, err := nameStore.LatestByHookNames(ctx, "comp-name", []string{"notify"})
	require.NoError(t, err)
	require.Equal(t, model.HookStatusExecuted, got["notify"].Status)
	require.Equal(t, "notify", got["notify"].HookName)

	filtered, total, err := store.ListByComponent(ctx, "comp-name", &ListOptions{
		Page: 1, PageSize: 20, HookName: "notify",
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, filtered, 2)
	for _, item := range filtered {
		require.Equal(t, "notify", item.HookName)
	}
}

func TestMySQLStore_ListByEnvironment(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.HookExecutionLog{})
	store := NewMySQLStore(db)
	ctx := context.Background()
	envID := uint64(1001)
	otherEnvID := uint64(1002)

	for _, row := range []*model.HookExecutionLog{
		{ComponentID: "comp-1", EnvironmentID: &envID, HookName: "hk-1", TaskID: "task-1", StepKey: "s1", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusExecuted},
		{ComponentID: "comp-2", EnvironmentID: &envID, HookName: "hk-2", TaskID: "task-1", StepKey: "s2", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusFailed},
		{ComponentID: "comp-3", EnvironmentID: &otherEnvID, HookName: "hk-3", TaskID: "task-1", StepKey: "s3", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", Status: model.HookStatusExecuted},
	} {
		require.NoError(t, store.Create(ctx, row))
	}

	logs, total, err := store.ListByEnvironment(ctx, envID, &ListOptions{Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, logs, 1)
	require.Equal(t, envID, *logs[0].EnvironmentID)
}
