// Package environment provides storage interfaces and implementations for environment service.
package environment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlEnvironmentStore implements EnvironmentStore using MySQL.
type mysqlEnvironmentStore struct {
	db *gorm.DB
}

// NewMySQLEnvironmentStore creates a new MySQL-based environment store.
func NewMySQLEnvironmentStore(db *gorm.DB) EnvironmentStore {
	return &mysqlEnvironmentStore{db: db}
}

// ErrDuplicateEnvironmentName 表示空间内已有同名且未删除的环境。
var ErrDuplicateEnvironmentName = errors.New("environment name already exists in space")

// LockSpaceForEnvironmentWrite 用空间行串行化同空间环境创建，保留软删后重用名称的语义。
func LockSpaceForEnvironmentWrite(ctx context.Context, db *gorm.DB, spaceID string) error {
	var space model.Space
	return db.WithContext(ctx).Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("space_id = ?", spaceID).Take(&space).Error
}

// Create creates a new environment.
func (s *mysqlEnvironmentStore) Create(ctx context.Context, env *model.Environment) error {
	if s.db.Name() != "mysql" {
		return s.db.WithContext(ctx).Create(env).Error
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := LockSpaceForEnvironmentWrite(ctx, tx, env.SpaceID); err != nil {
			return err
		}
		var existing model.Environment
		err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("space_id = ? AND name = ?", env.SpaceID, env.Name).Take(&existing).Error
		if err == nil {
			return ErrDuplicateEnvironmentName
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return tx.Create(env).Error
	})
}

// Get retrieves an environment by ID.
func (s *mysqlEnvironmentStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	var env model.Environment
	err := s.db.WithContext(ctx).First(&env, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &env, nil
}

// GetByEnvironmentID retrieves an environment by business ID.
func (s *mysqlEnvironmentStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	var env model.Environment
	err := s.db.WithContext(ctx).Where("environment_id = ?", envID).First(&env).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &env, nil
}

// GetBySpaceAndName retrieves an environment by space ID (business ID) and name.
func (s *mysqlEnvironmentStore) GetBySpaceAndName(
	ctx context.Context,
	spaceID string,
	name string,
) (*model.Environment, error) {
	var env model.Environment
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND name = ?", spaceID, name).
		First(&env).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &env, nil
}

// Update 只更新环境元数据，不能用旧快照覆盖任务锁、生命周期状态或部署计数。
func (s *mysqlEnvironmentStore) Update(ctx context.Context, env *model.Environment) error {
	return s.db.WithContext(ctx).Model(&model.Environment{}).Where("id = ?", env.ID).
		Select("*").
		Omit("id", "status", "active_tasks", "last_deployed_at", "last_deployed_by", "deploy_count",
			"archived_at", "archived_by", "created_at", "deleted_at").
		Updates(env).Error
}

// Delete soft-deletes an environment by ID.
func (s *mysqlEnvironmentStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.Environment{}, id).Error
}

// List retrieves environments with pagination and filtering.
func (s *mysqlEnvironmentStore) List(ctx context.Context, opts *ListOptions) ([]*model.Environment, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var envs []*model.Environment
	var total int64

	query := s.db.WithContext(ctx).Model(&model.Environment{})

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&envs).Error; err != nil {
		return nil, 0, err
	}

	return envs, total, nil
}

// ListBySpace lists all environments in a space (by business ID).
func (s *mysqlEnvironmentStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.Environment, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// UpdateStatus updates the status of an environment.
func (s *mysqlEnvironmentStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("id = ?", id).
		Where(s.noActiveTaskCondition()).
		Update("status", status).Error
}

// UpdateDeployInfo updates deployment information.
func (s *mysqlEnvironmentStore) UpdateDeployInfo(ctx context.Context, id uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_deployed_at": now,
			"deploy_count":     gorm.Expr("deploy_count + 1"),
		}).Error
}

// UpdateComponentCount updates the component count.
func (s *mysqlEnvironmentStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	return s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("id = ?", id).
		UpdateColumn("component_count", gorm.Expr("component_count + ?", delta)).Error
}

// Exists checks if an environment exists by name within a space (by business ID).
func (s *mysqlEnvironmentStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("space_id = ? AND name = ?", spaceID, name).
		Count(&count).Error
	return count > 0, err
}

// ExistsByEnvID checks if an environment exists by business ID.
func (s *mysqlEnvironmentStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("environment_id = ?", envID).
		Count(&count).Error
	return count > 0, err
}

// CountBySpace counts environments in a space (by business ID).
func (s *mysqlEnvironmentStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("space_id = ?", spaceID).
		Count(&count).Error
	return count, err
}

// CountByTemplate counts environments using a template.
func (s *mysqlEnvironmentStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("template_id = ?", templateID).
		Count(&count).Error
	return count, err
}

// ListByStatus lists environments by status.
func (s *mysqlEnvironmentStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *ListOptions,
) ([]*model.Environment, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = status
	return s.List(ctx, opts)
}

// UpdateStatistics updates the component statistics.
func (s *mysqlEnvironmentStore) UpdateStatistics(
	ctx context.Context,
	id uint64,
	total, running, failed, healthScore int,
) error {
	return s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"total_components":   total,
			"running_components": running,
			"failed_components":  failed,
			"health_score":       healthScore,
		}).Error
}

// UpdateDeployedBy updates the last deployed by user.
func (s *mysqlEnvironmentStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	return s.db.WithContext(ctx).Model(&model.Environment{}).
		Where("id = ?", id).
		Update("last_deployed_by", deployedBy).Error
}

// AcquireActiveTask 原子抢占环境的活跃任务锁，并按调用意图累计部署次数。
func (s *mysqlEnvironmentStore) AcquireActiveTask(
	ctx context.Context,
	envID string,
	expectedStatus string,
	runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	var tasks model.ActiveTaskSlice
	if task.TaskID != "" {
		tasks = model.ActiveTaskSlice{task}
	}
	updates := map[string]any{"status": runningStatus, "active_tasks": tasks, "updated_at": time.Now()}
	if task.CountDeployment {
		updates["deploy_count"] = gorm.Expr("COALESCE(deploy_count, 0) + 1")
		updates["last_deployed_at"] = updates["updated_at"]
		if task.AcquiredAt != nil {
			updates["last_deployed_at"] = *task.AcquiredAt
		}
	}
	res := s.activeTaskQuery(ctx, envID, expectedStatus, nil, true).Updates(updates)
	return res.RowsAffected == 1, res.Error
}

func (s *mysqlEnvironmentStore) activeTaskQuery(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask, exactGeneration bool,
) *gorm.DB {
	q := s.db.WithContext(ctx).Model(&model.Environment{}).Where("environment_id = ?", envID)
	if exactGeneration || expectedStatus != "" {
		q = q.Where("status = ?", expectedStatus)
	}
	if expected == nil {
		return q.Where(s.noActiveTaskCondition())
	}
	var acquiredAt string
	if expected.AcquiredAt != nil {
		acquiredAt = expected.AcquiredAt.Format(time.RFC3339Nano)
	}
	if s.db.Name() == "sqlite" {
		cond := `SELECT 1 FROM json_each(NULLIF(active_tasks, '')) WHERE json_extract(value, '$.task_id') = ?`
		if exactGeneration {
			return q.Where("EXISTS ("+cond+" AND COALESCE(json_extract(value, '$.acquired_at'), '') = ?)",
				expected.TaskID, acquiredAt)
		}
		return q.Where("EXISTS ("+cond+")", expected.TaskID)
	}
	if exactGeneration && expected.AcquiredAt != nil {
		return q.Where("JSON_CONTAINS(active_tasks, JSON_OBJECT('task_id', ?, 'acquired_at', ?))",
			expected.TaskID, acquiredAt)
	}
	q = q.Where("JSON_CONTAINS(active_tasks, JSON_OBJECT('task_id', ?))", expected.TaskID)
	if exactGeneration {
		q = q.Where("NOT JSON_CONTAINS_PATH(active_tasks, 'one', '$[*].acquired_at')")
	}
	return q
}

func (s *mysqlEnvironmentStore) noActiveTaskCondition() string {
	if s.db.Name() == "sqlite" {
		return "(active_tasks IS NULL OR CAST(active_tasks AS TEXT) IN ('', 'null', '[]'))"
	}
	return "(active_tasks IS NULL OR JSON_TYPE(active_tasks) = 'NULL' OR JSON_LENGTH(active_tasks) = 0)"
}

// ReleaseActiveTask 仅当 active_tasks 包含指定 taskID 时清空锁并回滚环境状态为 fallbackStatus。
func (s *mysqlEnvironmentStore) ReleaseActiveTask(
	ctx context.Context,
	envID string,
	taskID string,
	fallbackStatus string,
) error {
	return s.activeTaskQuery(ctx, envID, "", &model.ActiveTask{TaskID: taskID}, false).
		Updates(map[string]any{"status": fallbackStatus, "active_tasks": nil}).Error
}

func (s *mysqlEnvironmentStore) TransitionActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
	nextStatus string, next model.ActiveTaskSlice,
) (bool, error) {
	res := s.activeTaskQuery(ctx, envID, expectedStatus, expected, true).
		Updates(map[string]any{"status": nextStatus, "active_tasks": next})
	return res.RowsAffected == 1, res.Error
}

func (s *mysqlEnvironmentStore) DeleteWithActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
) (bool, error) {
	res := s.activeTaskQuery(ctx, envID, expectedStatus, expected, true).Delete(&model.Environment{})
	return res.RowsAffected == 1, res.Error
}

func (s *mysqlEnvironmentStore) UpdateArchiveStatus(
	ctx context.Context, env *model.Environment, expectedStatus string,
) (bool, error) {
	res := s.activeTaskQuery(ctx, env.EnvironmentID, expectedStatus, nil, true).
		Updates(map[string]any{"status": env.Status, "archived_at": env.ArchivedAt, "archived_by": env.ArchivedBy})
	return res.RowsAffected == 1, res.Error
}

// mysqlEnvironmentTemplateStore implements EnvironmentTemplateStore using MySQL.
type mysqlEnvironmentTemplateStore struct {
	db *gorm.DB
}

// NewMySQLEnvironmentTemplateStore creates a new MySQL-based environment template store.
func NewMySQLEnvironmentTemplateStore(db *gorm.DB) EnvironmentTemplateStore {
	return &mysqlEnvironmentTemplateStore{db: db}
}

// Create creates a new template.
func (s *mysqlEnvironmentTemplateStore) Create(ctx context.Context, template *model.EnvironmentTemplate) error {
	return s.db.WithContext(ctx).Create(template).Error
}

// Get retrieves a template by ID.
func (s *mysqlEnvironmentTemplateStore) Get(ctx context.Context, id uint64) (*model.EnvironmentTemplate, error) {
	var template model.EnvironmentTemplate
	err := s.db.WithContext(ctx).First(&template, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// GetByTemplateID retrieves a template by business ID.
func (s *mysqlEnvironmentTemplateStore) GetByTemplateID(
	ctx context.Context,
	templateID string,
) (*model.EnvironmentTemplate, error) {
	var template model.EnvironmentTemplate
	err := s.db.WithContext(ctx).Where("template_id = ?", templateID).First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// Update updates an existing template.
func (s *mysqlEnvironmentTemplateStore) Update(ctx context.Context, template *model.EnvironmentTemplate) error {
	return s.db.WithContext(ctx).Model(&model.EnvironmentTemplate{}).Where("id = ?", template.ID).
		Select("name", "display_name", "description", "version", "status", "enabled", "manifest_yaml", "component_count",
			"variables", "updated_by", "updated_at").Updates(template).Error
}

// Delete soft-deletes a template by ID.
func (s *mysqlEnvironmentTemplateStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.EnvironmentTemplate{}, id).Error
}

// List retrieves templates with pagination and filtering.
func (s *mysqlEnvironmentTemplateStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var templates []*model.EnvironmentTemplate
	var total int64

	query := s.db.WithContext(ctx).Model(&model.EnvironmentTemplate{})
	if opts.ManifestOnly {
		query = query.Where("manifest_yaml <> ''")
	}
	if opts.Keyword != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(opts.Keyword)
		pattern := "%" + escaped + "%"
		query = query.Where("(name LIKE ? ESCAPE '!' OR display_name LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!')",
			pattern, pattern, pattern)
	}

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if opts.OrderBy != "" {
		query = query.Order(opts.OrderBy)
	} else {
		query = query.Order("created_at DESC")
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize)

	if err := query.Find(&templates).Error; err != nil {
		return nil, 0, err
	}

	return templates, total, nil
}

// ListBySpace lists templates in a space (by business ID).
func (s *mysqlEnvironmentTemplateStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListPublished lists published templates.
func (s *mysqlEnvironmentTemplateStore) ListPublished(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = model.StatusPublished
	opts.Filters["enabled"] = true
	return s.List(ctx, opts)
}

// UpdateStatus updates the status of a template.
func (s *mysqlEnvironmentTemplateStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.EnvironmentTemplate{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// IncrementUsageCount increments the usage count.
func (s *mysqlEnvironmentTemplateStore) IncrementUsageCount(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&model.EnvironmentTemplate{}).
		Where("id = ?", id).
		UpdateColumn("usage_count", gorm.Expr("usage_count + 1")).Error
}

// Exists checks if a template exists by template ID.
func (s *mysqlEnvironmentTemplateStore) Exists(ctx context.Context, templateID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.EnvironmentTemplate{}).
		Where("template_id = ?", templateID).
		Count(&count).Error
	return count > 0, err
}
