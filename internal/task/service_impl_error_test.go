// Package task provides package functionality.
package task

import (
	"testing"

	"github.com/stretchr/testify/assert"

	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
)

func TestTaskErrorFromSteps_FailedTask_ShouldExtractFirstFailedStepError(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{
			StepID: "step-1",
			Status: "success",
		},
		{
			StepID: "step-2",
			Status: "failed",
			Error:  " plugin API call failed: token expired ",
		},
		{
			StepID: "step-3",
			Status: "failed",
			Error:  "another error",
		},
	}

	got := taskErrorFromSteps("failed", steps)
	if assert.NotNil(t, got) {
		assert.Equal(t, "TASK_FAILED", got.Code)
		assert.Equal(t, "plugin API call failed: token expired", got.Message)
		assert.Equal(t, "step-2", got.FailedStepId)
	}
}

func TestTaskErrorFromSteps_NonFailedTask_ShouldReturnNil(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{
			StepID: "step-1",
			Status: "failed",
			Error:  "some error",
		},
	}

	assert.Nil(t, taskErrorFromSteps("running", steps))
}

func TestTaskErrorFromSteps_SkipsFailedStepWithEmptyError(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{StepID: "step-1", Status: "failed", Error: ""},
		{StepID: "step-2", Status: "failed", Error: "real message"},
	}
	got := taskErrorFromSteps("failed", steps)
	if assert.NotNil(t, got) {
		assert.Equal(t, "step-2", got.FailedStepId)
		assert.Equal(t, "real message", got.Message)
	}
}

func TestTaskErrorFromSteps_AllFailedStepsHaveWhitespaceOnlyError_ReturnsNil(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{StepID: "step-1", Status: "failed", Error: "   \t  "},
	}
	assert.Nil(t, taskErrorFromSteps("failed", steps))
}
