package component

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestListHookExecutionLogs_ComponentNotFound(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	hookStore := new(mockHookStore)
	s := NewService(WithInstanceStore(inst), WithHookStore(hookStore))

	inst.On("GetByComponentID", mock.Anything, "cmp-missing").Return(nil, nil)

	_, err := s.ListHookExecutionLogs(ctx, &ListHookExecutionLogsRequest{
		ComponentID: "cmp-missing",
	})
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.NotFound, st.Code())
}

func TestListHookExecutionLogs_EmptyComponentID(t *testing.T) {
	ctx := context.Background()
	s := NewService()

	_, err := s.ListHookExecutionLogs(ctx, &ListHookExecutionLogsRequest{})
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.InvalidArgument, st.Code())
}

func TestListHookExecutionLogs_Latest(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	hookStore := new(mockHookStore)
	s := NewService(WithInstanceStore(inst), WithHookStore(hookStore))

	now := time.Now()
	inst.On("GetByComponentID", mock.Anything, "cmp-1").Return(&model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 1},
		ComponentID: "cmp-1",
		SpaceID:     "sp-1",
	}, nil)

	logs := []*model.HookExecutionLog{
		{
			BaseModel:   model.BaseModel{ID: 10},
			ComponentID: "cmp-1",
			HookName:    "hook-a",
			HookEvent:   model.HookEventAfterCreate,
			TemplateRef: "notify-hook",
			Status:      model.HookStatusExecuted,
			StartedAt:   &now,
			EndedAt:     &now,
		},
		{
			BaseModel:   model.BaseModel{ID: 9},
			ComponentID: "cmp-1",
			HookName:    "hook-a",
			HookEvent:   model.HookEventAfterCreate,
			TemplateRef: "notify-hook",
			Status:      model.HookStatusFailed,
			StartedAt:   &now,
			EndedAt:     &now,
		},
		{
			BaseModel:   model.BaseModel{ID: 8},
			ComponentID: "cmp-1",
			HookName:    "hook-b",
			HookEvent:   model.HookEventBeforeCreate,
			TemplateRef: "pre-check",
			Status:      model.HookStatusExecuted,
			StartedAt:   &now,
			EndedAt:     &now,
		},
	}
	hookStore.On("ListByComponent", mock.Anything, "cmp-1", mock.AnythingOfType("*hookexecution.ListOptions")).
		Return(logs, int64(3), nil)

	resp, err := s.ListHookExecutionLogs(ctx, &ListHookExecutionLogsRequest{
		ComponentID: "cmp-1",
		Latest:      true,
	})
	require.NoError(t, err)
	// latest=true: return only one record per hook name (the one with the highest ID)
	assert.Len(t, resp.Logs, 2, "expected 2 unique hook names")
	assert.Equal(t, uint64(10), resp.Logs[0].ID, "hook-a latest should be ID=10")
	assert.Equal(t, uint64(8), resp.Logs[1].ID, "hook-b latest should be ID=8")
}

func TestListHookExecutionLogs_FilterByEvent(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	hookStore := new(mockHookStore)
	s := NewService(WithInstanceStore(inst), WithHookStore(hookStore))

	now := time.Now()
	inst.On("GetByComponentID", mock.Anything, "cmp-2").Return(&model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 2},
		ComponentID: "cmp-2",
		SpaceID:     "sp-1",
	}, nil)

	logs := []*model.HookExecutionLog{
		{
			BaseModel:   model.BaseModel{ID: 5},
			ComponentID: "cmp-2",
			HookName:    "hook-c",
			HookEvent:   model.HookEventAfterCreate,
			TemplateRef: "notify-hook",
			Status:      model.HookStatusExecuted,
			StartedAt:   &now,
		},
	}
	hookStore.On("ListByComponent", mock.Anything, "cmp-2", mock.MatchedBy(func(opts *hookexecution.ListOptions) bool {
		return opts.HookEvent == model.HookEventAfterCreate
	})).Return(logs, int64(1), nil)

	resp, err := s.ListHookExecutionLogs(ctx, &ListHookExecutionLogsRequest{
		ComponentID: "cmp-2",
		HookEvent:   model.HookEventAfterCreate,
	})
	require.NoError(t, err)
	assert.Len(t, resp.Logs, 1)
	assert.Equal(t, model.HookEventAfterCreate, resp.Logs[0].HookEvent)
}

func TestListHookExecutionLogs_NoHookStore(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	inst.On("GetByComponentID", mock.Anything, "cmp-3").Return(&model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 3},
		ComponentID: "cmp-3",
	}, nil)

	_, err := s.ListHookExecutionLogs(ctx, &ListHookExecutionLogsRequest{
		ComponentID: "cmp-3",
	})
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.Unimplemented, st.Code())
}
