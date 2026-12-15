// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/shiningrush/fastflow/pkg/entity/run"

	"github.com/Tencent/bk-env-governance/internal/task/action"
	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
)

type legacyComponentAction interface {
	ParameterNew() any
	Run(ctx actionctx.ExecuteContext, params any) error
	RunBefore(ctx actionctx.ExecuteContext, params any) error
	RunAfter(ctx actionctx.ExecuteContext, params any) error
}

type componentInstanceBridgeAction struct {
	resolveAction func() (legacyComponentAction, error)
}

func (a *componentInstanceBridgeAction) getAction() (legacyComponentAction, error) {
	if a != nil && a.resolveAction != nil {
		return a.resolveAction()
	}
	return action.NewRegisteredComponentInstanceAction()
}

type legacyExecuteContextAdapter struct {
	ctx       run.ExecuteContext
	shareData actionctx.ShareDataOperator
	baseParam actionctx.WorkflowBaseParam
}

func newLegacyExecuteContextAdapter(ctx run.ExecuteContext) actionctx.ExecuteContext {
	out := &legacyExecuteContextAdapter{
		ctx:       ctx,
		shareData: newLegacyShareDataAdapter(ctx.ShareData()),
	}
	out.baseParam = out.buildBaseParam()
	return out
}

func (a *legacyExecuteContextAdapter) buildBaseParam() actionctx.WorkflowBaseParam {
	base := actionctx.WorkflowBaseParam{}
	if a == nil || a.ctx == nil {
		return base
	}
	if workflowID, ok := a.ctx.GetVar("workflow_id"); ok && workflowID != "" {
		base.WorkflowID = workflowID
	}
	if operator, ok := a.ctx.GetVar("operator"); ok && operator != "" {
		base.Operator = operator
	}
	taskIns, ok := entity.CtxRunningTaskIns(a.ctx.Context())
	if !ok || taskIns == nil {
		return base
	}
	if base.WorkflowID == "" {
		base.WorkflowID = taskIns.DagInsID
	}
	base.WorkflowTaskID = taskIns.ID
	base.WorkflowTaskCustomID = taskIns.TaskID
	base.WorkflowTaskName = taskIns.Name
	base.WorkflowActionName = taskIns.ActionName
	return base
}

func (a *legacyExecuteContextAdapter) Context() context.Context {
	return a.ctx.Context()
}

func (a *legacyExecuteContextAdapter) ShareData() actionctx.ShareDataOperator {
	return a.shareData
}

func (a *legacyExecuteContextAdapter) BaseParam() actionctx.WorkflowBaseParam {
	return a.baseParam
}

func (a *legacyExecuteContextAdapter) WithValue(key, value interface{}) {
	a.ctx.WithValue(key, value)
}

func (a *legacyExecuteContextAdapter) GetVar(varName string) (interface{}, bool) {
	return a.ctx.GetVar(varName)
}

func (a *legacyExecuteContextAdapter) IterateVars(iterateFunc actionctx.KeyValueIterateFunc) {
	a.ctx.IterateVars(func(key, val string) bool {
		return iterateFunc(key, val)
	})
}

func (*componentInstanceBridgeAction) Name() string {
	return "ComponentInstance"
}

func (a *componentInstanceBridgeAction) ParameterNew() interface{} {
	act, err := a.getAction()
	if err != nil {
		return &action.ComponentInstanceParams{}
	}
	return act.ParameterNew()
}

func (a *componentInstanceBridgeAction) Run(ctx run.ExecuteContext, params interface{}) error {
	act, err := a.getAction()
	if err != nil {
		return err
	}
	return act.Run(newLegacyExecuteContextAdapter(ctx), params)
}

func (a *componentInstanceBridgeAction) RunBefore(ctx run.ExecuteContext, params interface{}) error {
	ctx.Trace(stepStartTrace)
	act, err := a.getAction()
	if err != nil {
		return err
	}
	return act.RunBefore(newLegacyExecuteContextAdapter(ctx), params)
}

func (a *componentInstanceBridgeAction) RunAfter(ctx run.ExecuteContext, params interface{}) error {
	act, err := a.getAction()
	if err != nil {
		return err
	}
	return act.RunAfter(newLegacyExecuteContextAdapter(ctx), params)
}
