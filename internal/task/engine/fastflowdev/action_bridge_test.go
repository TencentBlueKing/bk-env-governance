// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/shiningrush/fastflow/pkg/entity/run"
	"github.com/shiningrush/fastflow/pkg/utils"
	"github.com/stretchr/testify/require"
)

type stubRunExecuteContext struct {
	ctx  context.Context
	vars map[string]string
	op   run.ShareDataOperator
}

func (s *stubRunExecuteContext) Context() context.Context {
	return s.ctx
}

func (s *stubRunExecuteContext) WithValue(key, value interface{}) {
	s.ctx = context.WithValue(s.ctx, key, value)
}

func (s *stubRunExecuteContext) ShareData() run.ShareDataOperator {
	return s.op
}

func (s *stubRunExecuteContext) Trace(_ string, _ ...run.TraceOp) {}

func (s *stubRunExecuteContext) Tracef(_ string, _ ...interface{}) {}

func (s *stubRunExecuteContext) GetVar(varName string) (string, bool) {
	v, ok := s.vars[varName]
	return v, ok
}

func (s *stubRunExecuteContext) IterateVars(iterateFunc utils.KeyValueIterateFunc) {
	for k, v := range s.vars {
		if !iterateFunc(k, v) {
			return
		}
	}
}

func TestLegacyShareDataAdapterSetAnyInitializesDict(t *testing.T) {
	shareData := &entity.ShareData{}
	adapter := newLegacyShareDataAdapter(shareData)

	err := adapter.Set(context.Background(), "mysql", map[string]any{
		"host": "127.0.0.1",
		"port": 3306,
	})
	require.NoError(t, err)

	raw, ok := shareData.Get("mysql")
	require.True(t, ok)

	out := map[string]any{}
	require.NoError(t, json.Unmarshal([]byte(raw), &out))
	require.Equal(t, "127.0.0.1", out["host"])
	require.Equal(t, float64(3306), out["port"])
}

func TestLegacyExecuteContextAdapterBaseParamUsesWorkflowIDVar(t *testing.T) {
	taskIns := &entity.TaskInstance{
		BaseInfo:   entity.BaseInfo{ID: "task-ins-id"},
		DagInsID:   "dag-ins-id",
		TaskID:     "step-key",
		Name:       "step-name",
		ActionName: "ComponentInstance",
	}
	ctx := entity.CtxWithRunningTaskIns(context.Background(), taskIns)
	runCtx := &stubRunExecuteContext{
		ctx: ctx,
		vars: map[string]string{
			"workflow_id": "workflow-task-id",
			"operator":    "alice",
		},
		op: &entity.ShareData{Dict: map[string]string{}},
	}

	legacyCtx := newLegacyExecuteContextAdapter(runCtx)
	base := legacyCtx.BaseParam()
	require.Equal(t, "workflow-task-id", base.WorkflowID)
	require.Equal(t, "task-ins-id", base.WorkflowTaskID)
	require.Equal(t, "step-key", base.WorkflowTaskCustomID)
	require.Equal(t, "step-name", base.WorkflowTaskName)
	require.Equal(t, "ComponentInstance", base.WorkflowActionName)
	require.Equal(t, "alice", base.Operator)
}
