package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

func TestBuildWorkflowDAG_ScopesExternalJobsWhenPlanCanOverlap(t *testing.T) {
	newStep := func(key, action, stepName string, releaseSteps ...string) *StepSpec {
		return &StepSpec{
			StepKey: key, ActionType: ActionTypeComponentInstance, Action: action,
			Target: &StepTarget{ComponentType: "binary-app", ResourceID: "cmp", PluginService: "platform"},
			Params: map[string]any{"release_step": stepName, "release_steps": releaseSteps},
		}
	}
	firstOp := newStep("stop-a", plugin.ActionCustomAction, "")
	secondOp := newStep("stop-b", plugin.ActionCustomAction, "")
	firstRelease := newStep("a#release#deploy", "update", "deploy", "a#release#deploy", "a#release#start")
	secondRelease := newStep("a#release#start", "update", "start", "a#release#deploy", "a#release#start")
	otherRelease := newStep("b#release#deploy", "update", "deploy", "b#release#deploy")
	otherRelease.Target.ResourceID, otherRelease.Target.PluginService = "cmp-b", "platform-alias"
	for _, tt := range []struct {
		name   string
		steps  []*StepSpec
		scoped bool
	}{
		{"普通单动作保留旧名", []*StepSpec{firstOp}, false},
		{"普通单发布链保留旧名", []*StepSpec{firstRelease, secondRelease}, false},
		{"同组件同任务中重复操作隔离", []*StepSpec{firstOp, secondOp}, true},
		{"多发布链相同步骤名隔离", []*StepSpec{firstRelease, secondRelease, otherRelease}, true},
		{"发布与自定义动作混排隔离", []*StepSpec{firstOp, firstRelease}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dag, err := (&TaskService{}).buildWorkflowDAGFromSteps("task", tt.steps)
			require.NoError(t, err)
			require.Len(t, dag.Tasks, len(tt.steps))
			for i, task := range dag.Tasks {
				assert.Equal(t, tt.steps[i].StepKey, task.Params["component_ref"])
				if tt.scoped {
					assert.Equal(t, true, task.Params["scoped_external_jobs"])
				} else {
					assert.NotContains(t, task.Params, "scoped_external_jobs")
				}
			}
		})
	}
}
