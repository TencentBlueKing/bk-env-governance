// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
)

type notifierMetaMock struct {
	tryClaim func(ctx context.Context, projectID, taskID string) (bool, error)
}

func (m *notifierMetaMock) Create(context.Context, *model.TaskEngineMetadata) error { return nil }

func (m *notifierMetaMock) GetByProjectAndTask(context.Context, string, string) (*model.TaskEngineMetadata, error) {
	return nil, nil
}

func (m *notifierMetaMock) GetByTaskID(context.Context, string) (*model.TaskEngineMetadata, error) {
	return nil, nil
}

func (m *notifierMetaMock) GetByEngineDagInsID(context.Context, string) (*model.TaskEngineMetadata, error) {
	return nil, nil
}

func (m *notifierMetaMock) List(context.Context, *taskengine.ListFilter) ([]taskengine.TaskListItem, int64, error) {
	return nil, 0, nil
}

func (m *notifierMetaMock) Update(context.Context, *model.TaskEngineMetadata) error { return nil }

func (m *notifierMetaMock) TryTransitionStatus(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}

func (m *notifierMetaMock) TryClaimCallbackNotified(ctx context.Context, projectID, taskID string) (bool, error) {
	if m.tryClaim != nil {
		return m.tryClaim(ctx, projectID, taskID)
	}
	return false, nil
}

func (m *notifierMetaMock) TryResetForRetry(context.Context, string, string) (bool, error) {
	return false, nil
}

func (m *notifierMetaMock) RestoreAfterRetryError(context.Context, string, string, string, string, bool, *time.Time) error {
	return nil
}

func TestNotifyWorkflowEndIfUnclaimed_InvokesOnEndOnlyWhenClaimed(t *testing.T) {
	ctx := context.Background()
	var calls int
	store := &notifierMetaMock{
		tryClaim: func(context.Context, string, string) (bool, error) {
			calls++
			return calls == 1, nil
		},
	}
	var gotTaskID string
	onEnd := func(taskID, _, _, _ string, _ map[string]any) {
		gotTaskID = taskID
	}

	claimed, err := NotifyWorkflowEndIfUnclaimed(
		ctx,
		store,
		"p1",
		"t1",
		onEnd,
		"component_instance",
		"success",
		"r",
		map[string]any{"k": "v"},
	)
	require.NoError(t, err)
	require.True(t, claimed)
	require.Equal(t, "t1", gotTaskID)

	claimed, err = NotifyWorkflowEndIfUnclaimed(ctx, store, "p1", "t1", onEnd, "component_instance", "success", "r", nil)
	require.NoError(t, err)
	require.False(t, claimed)
	require.Equal(t, 2, calls)
}

func TestNotifyWorkflowEndIfUnclaimed_NoStore(t *testing.T) {
	claimed, err := NotifyWorkflowEndIfUnclaimed(
		context.Background(),
		nil,
		"p",
		"t",
		func(string, string, string, string, map[string]any) {},
		"",
		"",
		"",
		nil,
	)
	require.NoError(t, err)
	require.False(t, claimed)
}
