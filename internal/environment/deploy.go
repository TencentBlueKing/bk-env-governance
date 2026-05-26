// Package environment provides environment management service.
package environment

import (
	"context"
	"encoding/json"
	"fmt"

	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/store/model"

	"google.golang.org/protobuf/types/known/structpb"
)

const startTaskMaxAttempts = 3

// deployInstanceGroups holds component instances grouped by their deploy action.
type deployInstanceGroups struct {
	// deleteInstances are instances marked for removal (PendingChangeTypeRemove).
	deleteInstances []*model.ComponentInstance
	// dagInstances are all other instances (add, config_update, and unchanged).
	dagInstances []*model.ComponentInstance
}

// groupInstancesForDeploy separates all component instances into delete and DAG groups.
// Pending instances are classified by PendingChangeType; non-pending instances (unchanged)
// are included in the DAG group as placeholder nodes.
func groupInstancesForDeploy(allInstances []*model.ComponentInstance) *deployInstanceGroups {
	groups := &deployInstanceGroups{}
	for _, inst := range allInstances {
		if inst.HasPendingChanges && inst.PendingChangeType == model.PendingChangeTypeRemove {
			groups.deleteInstances = append(groups.deleteInstances, inst)
		} else {
			groups.dagInstances = append(groups.dagInstances, inst)
		}
	}
	return groups
}

// buildDeleteTaskSteps converts delete instances into TaskStepSpec list.
// 为了让删除步骤也能渲染依赖模板，需要把上游依赖组件作为占位步骤一并加入任务，
// 这样 task-server 可通过 get/skip 路径发布其已有输出供删除步骤渲染使用。
func buildDeleteTaskSteps(instancesToDelete, allInstances []*model.ComponentInstance) []*taskpb.TaskStepSpec {
	stepInstances := collectDeleteTaskInstances(instancesToDelete, allInstances)
	steps := make([]*taskpb.TaskStepSpec, 0, len(stepInstances))
	for _, inst := range stepInstances {
		steps = append(steps, &taskpb.TaskStepSpec{
			ActionType: "component_instance",
			ResourceId: inst.ComponentID,
		})
	}
	return steps
}

func collectDeleteTaskInstances(instancesToDelete, allInstances []*model.ComponentInstance) []*model.ComponentInstance {
	if len(instancesToDelete) == 0 {
		return nil
	}

	byID := make(map[string]*model.ComponentInstance, len(allInstances))
	for _, inst := range allInstances {
		if inst == nil || inst.ComponentID == "" {
			continue
		}
		byID[inst.ComponentID] = inst
	}

	visited := make(map[string]bool, len(allInstances))
	result := make([]*model.ComponentInstance, 0, len(instancesToDelete))

	var appendWithDependencies func(*model.ComponentInstance)
	appendWithDependencies = func(inst *model.ComponentInstance) {
		if inst == nil || inst.ComponentID == "" || visited[inst.ComponentID] {
			return
		}

		var deps []model.ComponentDependency
		if len(inst.Dependencies) > 0 {
			_ = json.Unmarshal(inst.Dependencies, &deps)
		}
		for _, dep := range deps {
			if depInst, ok := byID[dep.ComponentID]; ok {
				appendWithDependencies(depInst)
			}
		}

		visited[inst.ComponentID] = true
		result = append(result, inst)
	}

	for _, inst := range instancesToDelete {
		appendWithDependencies(inst)
	}

	return result
}

// buildDAGTaskSteps converts non-delete instances into TaskStepSpec list.
// This includes:
//   - add instances (PendingChangeTypeAdd)
//   - config_update instances (PendingChangeTypeConfigUpdate)
//   - unchanged instances (no pending change, included as DAG placeholder nodes)
//
// The task-server will resolve each step's full details from the DB using resource_id.
func buildDAGTaskSteps(instances []*model.ComponentInstance) []*taskpb.TaskStepSpec {
	steps := make([]*taskpb.TaskStepSpec, 0, len(instances))
	for _, inst := range instances {
		steps = append(steps, &taskpb.TaskStepSpec{
			ActionType: "component_instance",
			ResourceId: inst.ComponentID,
		})
	}
	return steps
}

// createTaskViaClient creates a task by calling the task service client.
// Returns the created task ID.
func createTaskViaClient(
	ctx context.Context,
	client taskpb.TaskServiceClient,
	name, description, taskType string,
	steps []*taskpb.TaskStepSpec,
	variables map[string]interface{},
) (string, error) {
	if client == nil {
		return "", fmt.Errorf("task client is not configured")
	}

	var vars *structpb.Struct
	if len(variables) > 0 {
		var err error
		vars, err = structpb.NewStruct(variables)
		if err != nil {
			return "", fmt.Errorf("failed to build task variables: %w", err)
		}
	}

	req := &taskpb.CreateTaskRequest{
		Name:        name,
		Description: description,
		Type:        taskType,
		Steps:       steps,
		Variables:   vars,
	}

	resp, err := client.CreateTask(ctx, req)
	if err != nil {
		return "", fmt.Errorf("failed to create task: %w", err)
	}

	if resp.Task == nil {
		return "", fmt.Errorf("task response is nil")
	}

	return resp.Task.TaskId, nil
}

// startTaskViaClient starts a previously created task.
func startTaskViaClient(ctx context.Context, client taskpb.TaskServiceClient, taskID string) error {
	if client == nil {
		return fmt.Errorf("task client is not configured")
	}

	logger := log.FromContext(ctx)
	var lastErr error
	for attempt := 1; attempt <= startTaskMaxAttempts; attempt++ {
		_, err := client.StartTask(ctx, &taskpb.StartTaskRequest{
			TaskId: taskID,
		})
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < startTaskMaxAttempts {
			logger.Warn("failed to start task, will retry",
				log.String("task_id", taskID),
				log.Int("attempt", attempt),
				log.Int("max_attempts", startTaskMaxAttempts),
				log.Error(err))
		}
	}

	return fmt.Errorf("failed to start task %s after %d attempts: %w", taskID, startTaskMaxAttempts, lastErr)
}
