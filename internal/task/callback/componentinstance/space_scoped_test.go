package componentinstance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	destroySpaceID     = "space-destroy"
	destroyComponentID = "cmp-shared-clb"
)

type mockSpaceComponentCounter struct {
	deltaBySpace map[string]int
}

func (m *mockSpaceComponentCounter) IncrementComponentCountBySpaceID(_ context.Context, spaceID string, delta int) error {
	if m.deltaBySpace == nil {
		m.deltaBySpace = map[string]int{}
	}
	m.deltaBySpace[spaceID] += delta
	return nil
}

func withSpaceComponentCounter(t *testing.T) *mockSpaceComponentCounter {
	t.Helper()
	counter := &mockSpaceComponentCounter{}
	prev := OptionalSpaceComponentCounter
	OptionalSpaceComponentCounter = counter
	t.Cleanup(func() { OptionalSpaceComponentCounter = prev })
	return counter
}

func destroyVars() map[string]interface{} {
	return map[string]interface{}{
		"task_type":                         model.TaskTypeSpaceScopedDestroy,
		"space_id":                          destroySpaceID,
		model.TaskVarSpaceScopedComponentID: destroyComponentID,
	}
}

func destroyedInstance() *model.ComponentInstance {
	return &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 42},
		ComponentID: destroyComponentID,
		SpaceID:     destroySpaceID,
		Status:      model.StatusUndeployed,
	}
}

func TestOnSpaceScopedDestroyEnd_SuccessDeletesRecordAndDecrementsCount(t *testing.T) {
	counter := withSpaceComponentCounter(t)
	store := new(MockComponentInstanceStore)
	store.On("GetByComponentID", mock.Anything, destroyComponentID).Return(destroyedInstance(), nil)
	store.On("Delete", mock.Anything, uint64(42)).Return(nil).Once()

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", destroyVars(), store)

	store.AssertExpectations(t)
	assert.Equal(t, -1, counter.deltaBySpace[destroySpaceID])
}

func TestOnSpaceScopedDestroyEnd_FailedKeepsRecord(t *testing.T) {
	counter := withSpaceComponentCounter(t)
	store := new(MockComponentInstanceStore)

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "failed", destroyVars(), store)
	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "canceled", destroyVars(), store)

	store.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	assert.Empty(t, counter.deltaBySpace)
}

func TestOnSpaceScopedDestroyEnd_InstanceStillPendingKeepsRecord(t *testing.T) {
	counter := withSpaceComponentCounter(t)
	inst := destroyedInstance()
	inst.Status = model.StatusFailed
	inst.HasPendingChanges = true
	inst.PendingChangeType = model.PendingChangeTypeRemove
	store := new(MockComponentInstanceStore)
	store.On("GetByComponentID", mock.Anything, destroyComponentID).Return(inst, nil)

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", destroyVars(), store)

	store.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	assert.Empty(t, counter.deltaBySpace)
}

func TestOnSpaceScopedDestroyEnd_InstanceAlreadyGoneIsNoop(t *testing.T) {
	counter := withSpaceComponentCounter(t)
	store := new(MockComponentInstanceStore)
	store.On("GetByComponentID", mock.Anything, destroyComponentID).Return(nil, nil)

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", destroyVars(), store)

	store.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	assert.Empty(t, counter.deltaBySpace)
}

func TestOnSpaceScopedDestroyEnd_EnvironmentComponentIgnored(t *testing.T) {
	counter := withSpaceComponentCounter(t)
	inst := destroyedInstance()
	envID := uint64(9)
	inst.EnvironmentID = &envID
	store := new(MockComponentInstanceStore)
	store.On("GetByComponentID", mock.Anything, destroyComponentID).Return(inst, nil)

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", destroyVars(), store)

	store.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	assert.Empty(t, counter.deltaBySpace)
}

func TestOnSpaceScopedDestroyEnd_MissingComponentIDOrStoreIsNoop(t *testing.T) {
	withSpaceComponentCounter(t)
	store := new(MockComponentInstanceStore)

	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", map[string]interface{}{}, store)
	OnSpaceScopedDestroyEnd(context.Background(), "task-1", "success", destroyVars(), nil)

	store.AssertNotCalled(t, "GetByComponentID", mock.Anything, mock.Anything)
}
