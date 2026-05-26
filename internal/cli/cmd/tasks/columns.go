// Package tasks provides CLI commands for tasks.
package tasks

import (
	"fmt"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func taskTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "taskId", Header: "TASK ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "type", Header: "TYPE", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "spaceId", Header: "SPACE", Width: 0, Format: ""},
		{Field: "createdAt", Header: "AGE", Width: 0, Format: "age"},
	}
}

func taskWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "environmentId", Header: "ENVIRONMENT", Width: 0, Format: ""},
		{Field: "componentId", Header: "COMPONENT", Width: 0, Format: ""},
	}
}

func taskDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Task ID", Field: "taskId", Format: ""},
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Type", Field: "type", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Space", Field: "spaceId", Format: ""},
				{Label: "Environment", Field: "environmentId", Format: ""},
				{Label: "Created", Field: "createdAt", Format: "age"},
				{Label: "Updated", Field: "updatedAt", Format: "age"},
				{Label: "Finished", Field: "finishedAt", Format: "age"},
			},
		},
		{
			Title: "Error",
			Fields: []printer.DescribeField{
				{Label: "Code", Field: "error.code", Format: ""},
				{Label: "Message", Field: "error.message", Format: ""},
				{Label: "Failed Step", Field: "error.failedStepId", Format: ""},
			},
		},
	}
}

// unwrapTaskResource extracts the "task" sub-object from the API response,
// then back-fills empty top-level fields from inputParams so the display
// is as complete as possible.
func unwrapTaskResource(data map[string]interface{}) interface{} {
	if data == nil {
		return nil
	}
	task, ok := data["task"]
	if !ok {
		return data
	}
	tm, ok := task.(map[string]interface{})
	if !ok {
		return task
	}
	backfillFromInputParams(tm)
	return tm
}

// backfillTaskList applies backfillFromInputParams to every task in a list response.
func backfillTaskList(data map[string]interface{}, listKey string) {
	items, ok := data[listKey].([]interface{})
	if !ok {
		return
	}
	for _, item := range items {
		if tm, ok := item.(map[string]interface{}); ok {
			backfillFromInputParams(tm)
		}
	}
}

// backfillFromInputParams copies useful values from inputParams into
// top-level fields when those fields are empty.
func backfillFromInputParams(task map[string]interface{}) {
	params, ok := task["inputParams"].(map[string]interface{})
	if !ok {
		return
	}
	backfills := []struct{ dst, src string }{
		{"spaceId", "space_id"},
		{"environmentId", "environment_id"},
		{"type", "task_type"},
	}
	for _, bf := range backfills {
		if isEmpty(task[bf.dst]) {
			if v, ok := params[bf.src]; ok && !isEmpty(v) {
				task[bf.dst] = v
			}
		}
	}
}

func isEmpty(v interface{}) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && s == ""
}

// filterDescribeSections removes sections that have no meaningful data.
// For example, the "Error" section is omitted when the task has no error.
func filterDescribeSections(sections []printer.DescribeSection, data interface{}) []printer.DescribeSection {
	task, ok := data.(map[string]interface{})
	if !ok {
		return sections
	}
	var result []printer.DescribeSection
	for _, sec := range sections {
		if sec.Title == "Error" && !hasError(task) {
			continue
		}
		result = append(result, sec)
	}
	return result
}

func hasError(task map[string]interface{}) bool {
	errObj, ok := task["error"].(map[string]interface{})
	if !ok {
		return false
	}
	code, _ := errObj["code"].(string)
	msg, _ := errObj["message"].(string)
	return code != "" || msg != ""
}

func extractSteps(data map[string]interface{}) []interface{} {
	if data == nil {
		return nil
	}
	steps, ok := data["steps"].([]interface{})
	if !ok {
		return nil
	}
	return steps
}

func formatStepsBlock(steps []interface{}) string {
	if len(steps) == 0 {
		return "  (no steps)"
	}
	var b strings.Builder
	for _, raw := range steps {
		step, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name := mapStr(step, "name")
		status := mapStr(step, "status")
		action := mapStr(step, "action")

		label := name
		if label == "" {
			label = mapStr(step, "stepId")
		}
		parts := []string{fmt.Sprintf("  - %s", label)}
		if action != "" {
			parts = append(parts, fmt.Sprintf("[%s]", action))
		}
		if status != "" {
			parts = append(parts, status)
		}
		b.WriteString(strings.Join(parts, "  "))
		b.WriteByte('\n')
	}
	return b.String()
}

func mapStr(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return fmt.Sprintf("%v", v)
	}
	return s
}
