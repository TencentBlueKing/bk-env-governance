package callback

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestWorkflowEndDispatcherRedactsFailureReasonAndHookInputs(t *testing.T) {
	core, observed := observer.New(zap.InfoLevel)
	dispatch := NewWorkflowEndDispatcher(zap.New(core), nil, nil, nil, nil)

	dispatch(
		"task-1",
		"unknown",
		"failed",
		"secret_id=dispatcher-kv-canary Bearer  header.payload.dispatcher-jwt-canary token=dispatcher-hook-canary",
		map[string]interface{}{
			"hooks": []any{map[string]any{"token": "dispatcher-vars-canary"}},
		},
	)

	require.Len(t, observed.All(), 1)
	encoded, err := observed.All()[0].ContextMap()["reason"].(string)
	require.True(t, err)
	require.NotContains(t, encoded, "dispatcher-kv-canary")
	require.NotContains(t, encoded, "dispatcher-jwt-canary")
	require.NotContains(t, encoded, "dispatcher-hook-canary")
	require.Contains(t, encoded, "******")
}

type fakeComponentStore struct {
	componentstore.ComponentInstanceStore
	instance *model.ComponentInstance
	deleted  []uint64
}

func (f *fakeComponentStore) GetByComponentID(_ context.Context, _ string) (*model.ComponentInstance, error) {
	return f.instance, nil
}

func (f *fakeComponentStore) Delete(_ context.Context, id uint64) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func TestWorkflowEndDispatcherRoutesSpaceScopedDestroy(t *testing.T) {
	store := &fakeComponentStore{instance: &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 7}, ComponentID: "cmp-1", SpaceID: "space-1", Status: model.StatusUndeployed,
	}}
	dispatch := NewWorkflowEndDispatcher(nil, nil, store, nil, nil)

	dispatch("task-1", model.TaskTypeSpaceScopedDestroy, "success", "", map[string]interface{}{
		model.TaskVarSpaceScopedComponentID: "cmp-1",
	})

	require.Equal(t, []uint64{7}, store.deleted)
}
