// Package service provides package functionality.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

// LegacyQueryReader reads historical task data from legacy FastFlow tables.
type LegacyQueryReader interface {
	GetTask(ctx context.Context, taskID string) (*GetTaskResponse, error)
	GetTaskSteps(ctx context.Context, taskID string) ([]*TaskStepInfo, error)
}

type legacyQueryReader struct {
	db *gorm.DB
}

type legacyDagInstanceRow struct {
	ID        string          `gorm:"column:id;primaryKey"`
	DagID     string          `gorm:"column:dag_id"`
	Status    string          `gorm:"column:status"`
	VarsJSON  storemodel.JSON `gorm:"column:vars"`
	ShareData storemodel.JSON `gorm:"column:share_data"`
	Reason    string          `gorm:"column:reason"`
	CreatedAt time.Time       `gorm:"column:created_at"`
	UpdatedAt time.Time       `gorm:"column:updated_at"`
	StartTime *time.Time      `gorm:"column:start_time"`
	EndTime   *time.Time      `gorm:"column:end_time"`
}

func (legacyDagInstanceRow) TableName() string { return "t_dag_instance" }

type legacyTaskInstanceRow struct {
	ID         string          `gorm:"column:id;primaryKey"`
	WorkflowID string          `gorm:"column:workflow_id;index"`
	TaskID     string          `gorm:"column:task_id"`
	Name       string          `gorm:"column:name"`
	Status     string          `gorm:"column:status"`
	ParamsJSON storemodel.JSON `gorm:"column:params"`
	Reason     string          `gorm:"column:reason"`
	CreatedAt  time.Time       `gorm:"column:created_at"`
	UpdatedAt  time.Time       `gorm:"column:updated_at"`
	StartTime  *time.Time      `gorm:"column:start_time"`
	EndTime    *time.Time      `gorm:"column:end_time"`
}

func (legacyTaskInstanceRow) TableName() string { return "t_task_instance" }

type legacyWorkflowInstanceRow struct {
	ID         string     `gorm:"column:f_id;primaryKey"`
	DagID      string     `gorm:"column:f_dag_id"`
	Vars       string     `gorm:"column:f_vars"`
	ShareData  string     `gorm:"column:f_share_data"`
	Status     string     `gorm:"column:f_status"`
	Reason     string     `gorm:"column:f_reason"`
	CreateTime time.Time  `gorm:"column:f_create_time"`
	UpdateTime time.Time  `gorm:"column:f_update_time"`
	StartTime  *time.Time `gorm:"column:f_start_time"`
	EndTime    *time.Time `gorm:"column:f_end_time"`
}

func (legacyWorkflowInstanceRow) TableName() string { return "t_workflow_instance" }

type legacyWorkflowTaskInstanceRow struct {
	ID            string     `gorm:"column:f_id;primaryKey"`
	TaskName      string     `gorm:"column:f_task_name"`
	TaskID        string     `gorm:"column:f_task_id"`
	DagInstanceID string     `gorm:"column:f_dag_instance_id"`
	Status        string     `gorm:"column:f_status"`
	Params        string     `gorm:"column:f_params"`
	Reason        string     `gorm:"column:f_reason"`
	CreateTime    time.Time  `gorm:"column:f_create_time"`
	UpdateTime    time.Time  `gorm:"column:f_update_time"`
	StartTime     *time.Time `gorm:"column:f_start_time"`
	EndTime       *time.Time `gorm:"column:f_end_time"`
}

func (legacyWorkflowTaskInstanceRow) TableName() string { return "t_workflow_task_instance" }

// NewLegacyQueryReader creates a reader backed by a GORM DB handle.
func NewLegacyQueryReader(db *gorm.DB) LegacyQueryReader {
	if db == nil {
		return nil
	}
	return &legacyQueryReader{db: db}
}

func (r *legacyQueryReader) GetTask(ctx context.Context, taskID string) (*GetTaskResponse, error) {
	if r == nil || r.db == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var row legacyDagInstanceRow
	if err := r.db.WithContext(ctx).Where("id = ?", taskID).First(&row).Error; err == nil {
		return buildLegacyDagTaskResponse(row)
	} else if !canFallbackToWorkflowLegacy(err) {
		return nil, err
	}

	var workflowRow legacyWorkflowInstanceRow
	if err := r.db.WithContext(ctx).Where("f_id = ?", taskID).First(&workflowRow).Error; err != nil {
		return nil, err
	}
	return buildLegacyWorkflowTaskResponse(workflowRow)
}

func buildLegacyDagTaskResponse(row legacyDagInstanceRow) (*GetTaskResponse, error) {
	vars, err := parseJSONMap(row.VarsJSON)
	if err != nil {
		return nil, fmt.Errorf("parse legacy vars: %w", err)
	}
	output, err := parseJSONMap(row.ShareData)
	if err != nil {
		return nil, fmt.Errorf("parse legacy share_data: %w", err)
	}
	createdAt := coalesceTaskTime(row.StartTime, row.CreatedAt)
	updatedAt := coalesceTaskTime(row.EndTime, coalesceTaskTime(row.StartTime, row.UpdatedAt))

	resp := &GetTaskResponse{
		TaskID:     row.ID,
		WorkflowID: row.DagID,
		Status:     row.Status,
		Reason:     row.Reason,
		Variables:  vars,
		Output:     output,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}
	if row.EndTime != nil {
		t := *row.EndTime
		resp.CompletedAt = &t
	}
	return resp, nil
}

func (r *legacyQueryReader) GetTaskSteps(ctx context.Context, taskID string) ([]*TaskStepInfo, error) {
	if r == nil || r.db == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var dagRow legacyDagInstanceRow
	if err := r.db.WithContext(ctx).Where("id = ?", taskID).First(&dagRow).Error; err == nil {
		return r.getLegacyDagTaskSteps(ctx, dagRow)
	} else if !canFallbackToWorkflowLegacy(err) {
		return nil, err
	}

	var workflowRow legacyWorkflowInstanceRow
	if err := r.db.WithContext(ctx).Where("f_id = ?", taskID).First(&workflowRow).Error; err != nil {
		return nil, err
	}
	return r.getLegacyWorkflowTaskSteps(ctx, workflowRow)
}

func (r *legacyQueryReader) getLegacyDagTaskSteps(
	ctx context.Context,
	dagRow legacyDagInstanceRow,
) ([]*TaskStepInfo, error) {
	shareData, err := parseJSONMap(dagRow.ShareData)
	if err != nil {
		return nil, fmt.Errorf("parse legacy share_data: %w", err)
	}

	var rows []legacyTaskInstanceRow
	if err := r.db.WithContext(ctx).
		Where("workflow_id = ?", dagRow.ID).
		Order("created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}

	steps := make([]*TaskStepInfo, 0, len(rows))
	for _, row := range rows {
		input, err := parseJSONMap(row.ParamsJSON)
		if err != nil {
			return nil, fmt.Errorf("parse legacy step params for %s: %w", row.ID, err)
		}
		output := map[string]any{}
		if raw, ok := shareData[row.TaskID]; ok {
			switch v := raw.(type) {
			case string:
				parsed, err := parseStringMapPayload(v)
				if err != nil {
					output["raw"] = v
				} else {
					output = parsed
				}
			case map[string]any:
				output = v
			default:
				output["raw"] = v
			}
		}

		steps = append(steps, &TaskStepInfo{
			StepID:      row.TaskID,
			InstanceID:  row.ID,
			Status:      row.Status,
			Input:       input,
			Output:      output,
			StartedAt:   timePtrOrNil(row.StartTime, row.CreatedAt),
			CompletedAt: timePtrOrNil(row.EndTime, row.UpdatedAt),
			Error:       row.Reason,
		})
	}
	return steps, nil
}

func buildLegacyWorkflowTaskResponse(row legacyWorkflowInstanceRow) (*GetTaskResponse, error) {
	vars, err := parseStringMapPayload(row.Vars)
	if err != nil {
		return nil, fmt.Errorf("parse workflow legacy vars: %w", err)
	}
	output, err := parseStringMapPayload(row.ShareData)
	if err != nil {
		return nil, fmt.Errorf("parse workflow legacy share_data: %w", err)
	}
	createdAt := coalesceTaskTime(row.StartTime, row.CreateTime)
	updatedAt := coalesceTaskTime(row.EndTime, coalesceTaskTime(row.StartTime, row.UpdateTime))

	resp := &GetTaskResponse{
		TaskID:     row.ID,
		WorkflowID: row.DagID,
		Status:     row.Status,
		Reason:     row.Reason,
		Variables:  vars,
		Output:     output,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}
	if row.EndTime != nil {
		t := *row.EndTime
		resp.CompletedAt = &t
	}
	return resp, nil
}

func (r *legacyQueryReader) getLegacyWorkflowTaskSteps(
	ctx context.Context,
	workflowRow legacyWorkflowInstanceRow,
) ([]*TaskStepInfo, error) {
	shareData, err := parseStringMapPayload(workflowRow.ShareData)
	if err != nil {
		return nil, fmt.Errorf("parse workflow legacy share_data: %w", err)
	}

	var rows []legacyWorkflowTaskInstanceRow
	if err := r.db.WithContext(ctx).
		Where("f_dag_instance_id = ?", workflowRow.ID).
		Order("f_create_time ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}

	steps := make([]*TaskStepInfo, 0, len(rows))
	for _, row := range rows {
		input, err := parseStringMapPayload(row.Params)
		if err != nil {
			return nil, fmt.Errorf("parse workflow legacy step params for %s: %w", row.ID, err)
		}
		output := map[string]any{}
		if raw, ok := shareData[row.TaskID]; ok {
			switch v := raw.(type) {
			case string:
				parsed, err := parseStringMapPayload(v)
				if err != nil {
					output["raw"] = v
				} else {
					output = parsed
				}
			case map[string]any:
				output = v
			default:
				output["raw"] = v
			}
		}

		steps = append(steps, &TaskStepInfo{
			StepID:      row.TaskID,
			InstanceID:  row.ID,
			Status:      row.Status,
			Input:       input,
			Output:      output,
			StartedAt:   timePtrOrNil(row.StartTime, row.CreateTime),
			CompletedAt: timePtrOrNil(row.EndTime, row.UpdateTime),
			Error:       row.Reason,
		})
	}
	return steps, nil
}

func parseJSONMap(raw storemodel.JSON) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return map[string]any{}, nil
	}
	return out, nil
}

func parseStringMapPayload(raw string) (map[string]any, error) {
	if raw == "" {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	if out == nil {
		return map[string]any{}, nil
	}
	return out, nil
}

func coalesceTaskTime(primary *time.Time, fallback time.Time) time.Time {
	if primary != nil && !primary.IsZero() {
		return *primary
	}
	return fallback
}

func timePtrOrNil(primary *time.Time, fallback time.Time) *time.Time {
	if primary != nil && !primary.IsZero() {
		t := *primary
		return &t
	}
	if fallback.IsZero() {
		return nil
	}
	t := fallback
	return &t
}

func canFallbackToWorkflowLegacy(err error) bool {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true
	}
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist")
}
