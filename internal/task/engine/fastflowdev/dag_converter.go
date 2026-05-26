// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/shiningrush/fastflow/pkg/entity"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

func toFastflowDAG(dag *engine.WorkflowDAG) (*entity.Dag, error) {
	if dag == nil {
		return nil, fmt.Errorf("dag is nil")
	}
	if dag.ID == "" {
		return nil, fmt.Errorf("dag id is required")
	}
	tasks := make([]entity.Task, 0, len(dag.Tasks))
	for _, t := range dag.Tasks {
		if t.Name == "" {
			return nil, fmt.Errorf("task name is required")
		}
		actionName := t.ActionName
		if actionName == "" {
			actionName = "ComponentInstance"
		}
		tasks = append(tasks, entity.Task{
			ID:          t.Name,
			Name:        t.Name,
			DependOn:    t.DependOn,
			ActionName:  actionName,
			TimeoutSecs: t.TimeoutSecs,
			Params:      t.Params,
		})
	}
	return &entity.Dag{
		BaseInfo: entity.BaseInfo{ID: dag.ID},
		Name:     dag.Name,
		Status:   entity.DagStatusNormal,
		Tasks:    tasks,
	}, nil
}

func decodeSpecVars(raw []byte) (map[string]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var src map[string]any
	if err := json.Unmarshal(raw, &src); err != nil {
		return nil, fmt.Errorf("unmarshal vars: %w", err)
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = fmt.Sprintf("%v", v)
	}
	return out, nil
}

func mapDagVars(vars entity.DagInstanceVars) map[string]any {
	if len(vars) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(vars))
	for k, v := range vars {
		out[k] = v.Value
	}
	return out
}

func mapVarsToAny(vars entity.DagInstanceVars) map[string]any {
	return mapDagVars(vars)
}

// decodeVarsJSONToAny parses task_engine_metadata.vars_json back to map[string]any.
// Returns nil on empty/null/error input so callers can fall back to dagIns.Vars.
func decodeVarsJSONToAny(raw []byte) map[string]any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func parseStepOutput(raw string) map[string]any {
	if raw == "" {
		return map[string]any{}
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
		return parsed
	}
	return map[string]any{"raw": raw}
}

func unixSecondsPtr(v int64) *time.Time {
	if v <= 0 {
		return nil
	}
	t := time.Unix(v, 0)
	return &t
}
