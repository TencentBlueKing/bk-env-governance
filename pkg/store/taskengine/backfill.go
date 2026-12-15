package taskengine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"gorm.io/gorm"
)

// BackfillListFields 给旧版任务补齐列表索引。按主键分批，只修改缺少空间的行并保留原更新时间。
// 无法确认归属的历史任务保留原状，可通过原任务 ID 查询。
func BackfillListFields(ctx context.Context, db *gorm.DB) (int, error) {
	var rows []model.TaskEngineMetadata
	skipped := 0
	err := db.WithContext(ctx).Where("space_id = ''").FindInBatches(&rows, 100, func(tx *gorm.DB, _ int) error {
		for _, row := range rows {
			fields, err := legacyListFields(tx, &row)
			if err != nil {
				return fmt.Errorf("回填任务 %s 索引失败: %w", row.TaskID, err)
			}
			if fields == nil {
				skipped++
				continue
			}
			update := tx.Model(&model.TaskEngineMetadata{}).Where("id = ? AND space_id = ''", row.ID)
			if err := update.UpdateColumns(fields).Error; err != nil {
				return err
			}
		}
		return nil
	}).Error
	return skipped, err
}

func legacyListFields(db *gorm.DB, row *model.TaskEngineMetadata) (map[string]any, error) {
	var vars struct {
		SpaceID       string `json:"space_id"`
		EnvironmentID string `json:"environment_id"`
		TaskType      string `json:"task_type"`
		Operator      string `json:"operator"`
	}
	var dag struct {
		Name  string
		Tasks []struct {
			Params struct {
				ComponentID string `json:"component_id"`
			}
		}
	}
	if len(row.VarsJSON) > 0 && json.Unmarshal(row.VarsJSON, &vars) != nil {
		return nil, nil
	}
	if len(row.DagJSON) > 0 && json.Unmarshal(row.DagJSON, &dag) != nil {
		return nil, nil
	}
	if vars.EnvironmentID != "" && row.EnvironmentID != "" && vars.EnvironmentID != row.EnvironmentID {
		return nil, nil
	}
	vars.EnvironmentID = cmp.Or(row.EnvironmentID, vars.EnvironmentID)
	ids := map[string]bool{}
	for _, step := range dag.Tasks {
		if id := step.Params.ComponentID; id != "" {
			ids[id] = true
		}
	}
	var envKey *uint64
	if len(ids) > 0 {
		space, key, err := legacyComponentScope(db, ids)
		if err != nil || space == "" || (vars.SpaceID != "" && space != vars.SpaceID) {
			return nil, err
		}
		vars.SpaceID, envKey = space, key
		if envKey == nil && vars.EnvironmentID != "" {
			return nil, nil
		}
	}
	if envKey != nil || vars.EnvironmentID != "" {
		envQuery := db.Unscoped().Select("space_id", "environment_id")
		if envKey != nil {
			envQuery = envQuery.Where("id = ?", *envKey)
		}
		if vars.EnvironmentID != "" {
			envQuery = envQuery.Where("environment_id = ?", vars.EnvironmentID)
		}
		var env model.Environment
		result := envQuery.Find(&env)
		if result.Error != nil || env.EnvironmentID == "" || (vars.SpaceID != "" && vars.SpaceID != env.SpaceID) {
			return nil, result.Error
		}
		vars.SpaceID, vars.EnvironmentID = env.SpaceID, env.EnvironmentID
	}
	if vars.SpaceID == "" {
		return nil, nil
	}
	return map[string]any{
		"space_id": vars.SpaceID, "environment_id": vars.EnvironmentID,
		"task_type": cmp.Or(row.TaskType, vars.TaskType), "created_by": cmp.Or(row.CreatedBy, vars.Operator),
		"name": cmp.Or(row.Name, dag.Name),
	}, nil
}

// legacyComponentScope 仅在全部引用的组件均存在且归属一致时返回空间。
func legacyComponentScope(db *gorm.DB, ids map[string]bool) (string, *uint64, error) {
	var targets []model.ComponentInstance
	query := db.Unscoped().Select("space_id", "environment_id").Where("component_id IN ?", slices.Collect(maps.Keys(ids)))
	if err := query.Find(&targets).Error; err != nil || len(targets) != len(ids) {
		return "", nil, err
	}
	first := targets[0]
	for _, target := range targets[1:] {
		a, b := first.EnvironmentID, target.EnvironmentID
		if first.SpaceID != target.SpaceID || (a == nil) != (b == nil) || (a != nil && *a != *b) {
			return "", nil, nil
		}
	}
	return first.SpaceID, first.EnvironmentID, nil
}
