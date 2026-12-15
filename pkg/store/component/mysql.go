// Package component provides storage interfaces and implementations for component service.
package component

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mysqlComponentTemplateStore implements ComponentTemplateStore using MySQL.
type mysqlComponentTemplateStore struct {
	db *gorm.DB
}

// NewMySQLComponentTemplateStore creates a new MySQL-based component template store.
func NewMySQLComponentTemplateStore(db *gorm.DB) ComponentTemplateStore {
	return &mysqlComponentTemplateStore{db: db}
}

// Create creates a new template.
func (s *mysqlComponentTemplateStore) Create(ctx context.Context, template *model.ComponentTemplate) error {
	return s.db.WithContext(ctx).Create(template).Error
}

// Get retrieves a template by ID.
func (s *mysqlComponentTemplateStore) Get(ctx context.Context, id uint64) (*model.ComponentTemplate, error) {
	var template model.ComponentTemplate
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
func (s *mysqlComponentTemplateStore) GetByTemplateID(
	ctx context.Context,
	templateID string,
) (*model.ComponentTemplate, error) {
	var template model.ComponentTemplate
	err := s.db.WithContext(ctx).Where("template_id = ?", templateID).First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// ListByTemplateIDs retrieves templates by a list of business template IDs.
func (s *mysqlComponentTemplateStore) ListByTemplateIDs(
	ctx context.Context,
	templateIDs []string,
) ([]*model.ComponentTemplate, error) {
	if len(templateIDs) == 0 {
		return nil, nil
	}
	var templates []*model.ComponentTemplate
	err := s.db.WithContext(ctx).Model(&model.ComponentTemplate{}).
		Where("template_id IN ?", templateIDs).
		Find(&templates).Error
	if err != nil {
		return nil, err
	}
	return templates, nil
}

// Update updates an existing template.
func (s *mysqlComponentTemplateStore) Update(ctx context.Context, template *model.ComponentTemplate) error {
	return s.db.WithContext(ctx).Save(template).Error
}

// Delete soft-deletes a template by ID.
func (s *mysqlComponentTemplateStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.ComponentTemplate{}, id).Error
}

// List retrieves templates with pagination and filtering.
func (s *mysqlComponentTemplateStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var templates []*model.ComponentTemplate
	var total int64

	query := s.db.WithContext(ctx).Model(&model.ComponentTemplate{})

	for key, value := range opts.Filters {
		switch v := value.(type) {
		case []string:
			query = query.Where(fmt.Sprintf("%s IN ?", key), v)
		default:
			query = query.Where(fmt.Sprintf("%s = ?", key), value)
		}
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

// ListBySpace lists templates in a space.
// When spaceID is non-empty, returns both space-specific and global (space_id="") templates.
// When spaceID is empty, returns only global templates.
func (s *mysqlComponentTemplateStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	if spaceID != "" {
		opts.Filters["space_id"] = []string{spaceID, ""}
	} else {
		opts.Filters["space_id"] = ""
	}
	return s.List(ctx, opts)
}

// ListByCategory lists templates by category.
func (s *mysqlComponentTemplateStore) ListByCategory(
	ctx context.Context,
	category string,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["category"] = category
	return s.List(ctx, opts)
}

// ListByProvider lists templates by provider.
func (s *mysqlComponentTemplateStore) ListByProvider(
	ctx context.Context,
	provider string,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["provider"] = provider
	return s.List(ctx, opts)
}

// ListPublished lists published templates.
func (s *mysqlComponentTemplateStore) ListPublished(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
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
func (s *mysqlComponentTemplateStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.ComponentTemplate{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// Exists checks if a template exists by template ID.
func (s *mysqlComponentTemplateStore) Exists(ctx context.Context, templateID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentTemplate{}).
		Where("template_id = ?", templateID).
		Count(&count).Error
	return count > 0, err
}

// mysqlComponentInstanceStore implements ComponentInstanceStore using MySQL.
type mysqlComponentInstanceStore struct {
	db *gorm.DB
}

// NewMySQLComponentInstanceStore creates a new MySQL-based component instance store.
func NewMySQLComponentInstanceStore(db *gorm.DB) ComponentInstanceStore {
	return &mysqlComponentInstanceStore{db: db}
}

// WithUpdateTransaction locks all affected component rows in stable ID order and
// runs the callback with a store bound to the same transaction.
func (s *mysqlComponentInstanceStore) WithUpdateTransaction(
	ctx context.Context,
	lockIDs []uint64,
	callback func(ComponentInstanceStore) error,
) error {
	if callback == nil {
		return errors.New("component update transaction callback is nil")
	}
	stableIDs := slices.Clone(lockIDs)
	slices.Sort(stableIDs)
	stableIDs = slices.Compact(stableIDs)

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(stableIDs) > 0 {
			var locked []model.ComponentInstance
			if err := tx.
				Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
				Where("id IN ?", stableIDs).
				Order("id ASC").
				Find(&locked).Error; err != nil {
				return fmt.Errorf("lock component instances: %w", err)
			}
			if len(locked) != len(stableIDs) {
				return fmt.Errorf(
					"lock component instances: expected %d rows, got %d",
					len(stableIDs),
					len(locked),
				)
			}
		}
		return callback(&mysqlComponentInstanceStore{db: tx})
	})
}

// Create creates a new instance.
func (s *mysqlComponentInstanceStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	return s.db.WithContext(ctx).Create(instance).Error
}

// Get retrieves an instance by ID.
func (s *mysqlComponentInstanceStore) Get(ctx context.Context, id uint64) (*model.ComponentInstance, error) {
	var instance model.ComponentInstance
	err := s.db.WithContext(ctx).First(&instance, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

// GetByComponentID retrieves an instance by business ID.
func (s *mysqlComponentInstanceStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	var instance model.ComponentInstance
	err := s.db.WithContext(ctx).Where("component_id = ?", componentID).First(&instance).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

// Update updates an existing instance.
func (s *mysqlComponentInstanceStore) Update(ctx context.Context, instance *model.ComponentInstance) error {
	return s.db.WithContext(ctx).Save(instance).Error
}

// Delete soft-deletes an instance by ID.
func (s *mysqlComponentInstanceStore) Delete(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Delete(&model.ComponentInstance{}, id).Error
}

// RestoreDeleted restores a component row deleted during a failed cross-store count update.
func (s *mysqlComponentInstanceStore) RestoreDeleted(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	if instance == nil {
		return errors.New("component instance is nil")
	}
	result := s.db.WithContext(ctx).
		Unscoped().
		Model(&model.ComponentInstance{}).
		Where("id = ?", instance.ID).
		Update("deleted_at", nil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("restore deleted component %d: expected 1 row, got %d", instance.ID, result.RowsAffected)
	}
	return nil
}

// List retrieves instances with pagination and filtering.
func (s *mysqlComponentInstanceStore) List(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var instances []*model.ComponentInstance
	var total int64

	query := s.db.WithContext(ctx).Model(&model.ComponentInstance{})

	for key, value := range opts.Filters {
		if value == nil {
			query = query.Where(fmt.Sprintf("%s IS NULL", key))
			continue
		}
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

	if err := query.Find(&instances).Error; err != nil {
		return nil, 0, err
	}

	return instances, total, nil
}

// ListBySpace lists instances in a space.
func (s *mysqlComponentInstanceStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["space_id"] = spaceID
	return s.List(ctx, opts)
}

// ListByEnvironment lists instances in an environment.
func (s *mysqlComponentInstanceStore) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["environment_id"] = envID
	return s.List(ctx, opts)
}

// ListSpaceScoped lists space-scoped instances (environment_id IS NULL) in a space.
func (s *mysqlComponentInstanceStore) ListSpaceScoped(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var instances []*model.ComponentInstance
	var total int64

	query := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("space_id = ? AND environment_id IS NULL", spaceID)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&instances).Error; err != nil {
		return nil, 0, err
	}

	return instances, total, nil
}

// ListByComponentIDs retrieves instances by a list of business component IDs in a single
// batch IN query.
func (s *mysqlComponentInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	if len(componentIDs) == 0 {
		return nil, nil
	}
	var instances []*model.ComponentInstance
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("component_id IN ?", componentIDs).
		Find(&instances).Error
	if err != nil {
		return nil, err
	}
	return instances, nil
}

// UpdateStatus updates the status of an instance.
func (s *mysqlComponentInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("status", status).Error
}

// UpdateHealthStatus updates the health status of an instance.
func (s *mysqlComponentInstanceStore) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus, healthMessage string,
) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"health_status":        healthStatus,
			"health_message":       healthMessage,
			"last_health_check_at": now,
		}).Error
}

// UpdateOutputValues updates the output values of an instance.
func (s *mysqlComponentInstanceStore) UpdateOutputValues(
	ctx context.Context,
	id uint64,
	outputValues model.JSON,
) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("output_values", outputValues).Error
}

// UpdateMetadata updates only the metadata column of an instance.
func (s *mysqlComponentInstanceStore) UpdateMetadata(ctx context.Context, id uint64, metadata model.JSON) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("metadata", metadata).Error
}

// UpdateDependencies updates the dependencies of an instance.
func (s *mysqlComponentInstanceStore) UpdateDependencies(
	ctx context.Context,
	id uint64,
	dependencies model.JSON,
) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("dependencies", dependencies).Error
}

// AddSharedRef adds an environment reference to a shared instance.
func (s *mysqlComponentInstanceStore) AddSharedRef(ctx context.Context, id uint64, envID uint64) error {
	instance, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if instance == nil {
		return errors.New("instance not found")
	}

	envIDStr := strconv.FormatUint(envID, 10)
	if slices.Contains(instance.SharedRefs, envIDStr) {
		return nil
	}

	instance.SharedRefs = append(instance.SharedRefs, envIDStr)
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("shared_refs", instance.SharedRefs).Error
}

// RemoveSharedRef removes an environment reference from a shared instance.
func (s *mysqlComponentInstanceStore) RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error {
	instance, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if instance == nil {
		return errors.New("instance not found")
	}

	envIDStr := strconv.FormatUint(envID, 10)
	newRefs := slices.DeleteFunc(slices.Clone(instance.SharedRefs), func(ref string) bool {
		return ref == envIDStr
	})

	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("shared_refs", model.StringSlice(newRefs)).Error
}

// Exists checks if an instance exists by component ID.
func (s *mysqlComponentInstanceStore) Exists(ctx context.Context, componentID string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("component_id = ?", componentID).
		Count(&count).Error
	return count > 0, err
}

// ExistsSpaceScopedName reports whether a space-scoped instance already uses name in the space.
func (s *mysqlComponentInstanceStore) ExistsSpaceScopedName(
	ctx context.Context,
	spaceID, name string,
) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("space_id = ? AND environment_id IS NULL AND LOWER(name) = LOWER(?)", spaceID, name).
		Count(&count).Error
	return count > 0, err
}

// CountBySpace counts instances in a space.
func (s *mysqlComponentInstanceStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("space_id = ?", spaceID).
		Count(&count).Error
	return count, err
}

// CountByEnvironment counts instances in an environment.
func (s *mysqlComponentInstanceStore) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("environment_id = ?", envID).
		Count(&count).Error
	return count, err
}

// CountByTemplate counts instances using a template.
func (s *mysqlComponentInstanceStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("template_id = ?", templateID).
		Count(&count).Error
	return count, err
}

// ListByStatus lists instances by status.
func (s *mysqlComponentInstanceStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["status"] = status
	return s.List(ctx, opts)
}

// ListByHealthStatus lists instances by health status.
func (s *mysqlComponentInstanceStore) ListByHealthStatus(
	ctx context.Context,
	healthStatus string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["health_status"] = healthStatus
	return s.List(ctx, opts)
}

// BatchUpdateStatus updates status for multiple instances.
func (s *mysqlComponentInstanceStore) BatchUpdateStatus(ctx context.Context, ids []uint64, status string) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id IN ?", ids).
		Update("status", status).Error
}

// ==================== Derivation Methods ====================

// ListDerivedInstances lists instances derived from a source component.
func (s *mysqlComponentInstanceStore) ListDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var instances []*model.ComponentInstance
	var total int64

	query := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("instance_type = ? AND JSON_EXTRACT(derivation, '$.source_component_id') = ?",
			model.InstanceTypeDerived, sourceComponentID)

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&instances).Error; err != nil {
		return nil, 0, err
	}

	return instances, total, nil
}

// ListDerivableComponents lists shared components that allow derivation.
func (s *mysqlComponentInstanceStore) ListDerivableComponents(
	ctx context.Context,
	spaceID string,
	opts *ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}

	var instances []*model.ComponentInstance
	var total int64

	// Query instances that are shared (environment_id IS NULL) and have templates that allow derivation
	query := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("space_id = ? AND environment_id IS NULL AND status = ?", spaceID, model.StatusRunning)

	for key, value := range opts.Filters {
		query = query.Where(fmt.Sprintf("%s = ?", key), value)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = query.Offset(opts.GetOffset()).Limit(opts.PageSize).Order("created_at DESC")

	if err := query.Find(&instances).Error; err != nil {
		return nil, 0, err
	}

	return instances, total, nil
}

// UpdateDerivation updates the derivation info of a derived instance.
func (s *mysqlComponentInstanceStore) UpdateDerivation(ctx context.Context, id uint64, derivation model.JSON) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("derivation", derivation).Error
}

// AddDerivedInstance adds a derived instance reference to a shared component.
func (s *mysqlComponentInstanceStore) AddDerivedInstance(ctx context.Context, id uint64, derivedRef model.JSON) error {
	instance, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if instance == nil {
		return errors.New("instance not found")
	}

	// Append the derived ref to the existing list
	// For simplicity, we just update the whole field
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update(
			"derived_instances",
			gorm.Expr("JSON_ARRAY_APPEND(COALESCE(derived_instances, '[]'), '$', ?)", derivedRef),
		).Error
}

// RemoveDerivedInstance removes a derived instance reference from a shared component.
func (s *mysqlComponentInstanceStore) RemoveDerivedInstance(
	ctx context.Context,
	id uint64,
	derivedComponentID string,
) error {
	// This requires more complex JSON manipulation, for now use a simple approach
	instance, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if instance == nil {
		return errors.New("instance not found")
	}

	// Update derived_instances by removing the entry with matching component_id
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("derived_instances",
			gorm.Expr(
				"JSON_REMOVE(derived_instances, JSON_UNQUOTE(JSON_SEARCH(derived_instances, 'one', ?, NULL, '$[*].component_id')))",
				derivedComponentID,
			)).Error
}

// CountDerivedInstances counts instances derived from a source component.
func (s *mysqlComponentInstanceStore) CountDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("instance_type = ? AND JSON_EXTRACT(derivation, '$.source_component_id') = ?",
			model.InstanceTypeDerived, sourceComponentID).
		Count(&count).Error
	return count, err
}

// ListByComponentType lists templates by component type.
func (s *mysqlComponentTemplateStore) ListByComponentType(
	ctx context.Context,
	componentType string,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["component_type"] = componentType
	return s.List(ctx, opts)
}

// ListDerivable lists templates that allow derivation.
func (s *mysqlComponentTemplateStore) ListDerivable(
	ctx context.Context,
	opts *ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	if opts == nil {
		opts = &ListOptions{Page: 1, PageSize: 20}
	}
	if opts.Filters == nil {
		opts.Filters = make(map[string]interface{})
	}
	opts.Filters["allow_derivation"] = true
	opts.Filters["status"] = model.StatusPublished
	opts.Filters["enabled"] = true
	return s.List(ctx, opts)
}

// GetByProviderAndComponentType retrieves a template by provider and component type.
func (s *mysqlComponentTemplateStore) GetByProviderAndComponentType(
	ctx context.Context,
	provider, componentType string,
) (*model.ComponentTemplate, error) {
	var template model.ComponentTemplate
	result := s.db.WithContext(ctx).
		Where("provider = ? AND component_type = ?", provider, componentType).
		First(&template)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, result.Error
	}
	return &template, nil
}

// ListTemplateCandidates returns exact-scope template candidates for Apply resolution.
func (s *mysqlComponentTemplateStore) ListTemplateCandidates(
	ctx context.Context,
	spaceID, provider, name string,
) ([]*model.ComponentTemplate, error) {
	var templates []*model.ComponentTemplate
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND provider = ? AND name = ?", spaceID, provider, name).
		Order("id ASC").
		Find(&templates).Error
	return templates, err
}

// ==================== ComponentRef Compatibility Methods ====================

// GetByComponentRef retrieves an instance by environment ID and legacy component ref.
// 实例级 component_ref 已废弃，这里兼容地按实例名称查询。
func (s *mysqlComponentInstanceStore) GetByComponentRef(
	ctx context.Context,
	envID uint64,
	componentRef string,
) (*model.ComponentInstance, error) {
	var instance model.ComponentInstance
	err := s.db.WithContext(ctx).
		Where("environment_id = ? AND name = ?", envID, componentRef).
		First(&instance).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &instance, nil
}

// ListComponentRefsByEnvironment returns legacy component refs in an environment.
// 实例级 component_ref 已废弃，这里兼容地返回实例名称。
func (s *mysqlComponentInstanceStore) ListComponentRefsByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]string, error) {
	var refs []string
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("environment_id = ? AND name != ''", envID).
		Pluck("name", &refs).Error
	return refs, err
}

// UpdateExternalInfo updates the external info of an instance.
func (s *mysqlComponentInstanceStore) UpdateExternalInfo(
	ctx context.Context,
	id uint64,
	externalInfo model.JSON,
) error {
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Update("external_info", externalInfo).Error
}

// ==================== Config Draft Methods ====================

// ListPendingChangesByEnvironment lists instances with pending changes in an environment.
func (s *mysqlComponentInstanceStore) ListPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]*model.ComponentInstance, error) {
	var instances []*model.ComponentInstance
	err := s.db.WithContext(ctx).
		Where("environment_id = ? AND has_pending_changes = ?", envID, true).
		Order("created_at DESC").
		Find(&instances).Error
	if err != nil {
		return nil, err
	}
	return instances, nil
}

// ListPendingChangesBySpace lists instances with pending changes in a space.
func (s *mysqlComponentInstanceStore) ListPendingChangesBySpace(
	ctx context.Context,
	spaceID string,
) ([]*model.ComponentInstance, error) {
	var instances []*model.ComponentInstance
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND has_pending_changes = ?", spaceID, true).
		Order("created_at DESC").
		Find(&instances).Error
	if err != nil {
		return nil, err
	}
	return instances, nil
}

// CountPendingChangesByEnvironment counts instances with pending changes in an environment.
func (s *mysqlComponentInstanceStore) CountPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("environment_id = ? AND has_pending_changes = ?", envID, true).
		Count(&count).Error
	return count, err
}

// ClearPendingChanges clears pending change status for specified instances.
// If componentIDs is empty, clears all pending changes in the environment.
func (s *mysqlComponentInstanceStore) ClearPendingChanges(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	query := s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("environment_id = ? AND has_pending_changes = ?", envID, true)

	if len(componentIDs) > 0 {
		query = query.Where("component_id IN ?", componentIDs)
	}

	return query.Updates(map[string]interface{}{
		"has_pending_changes": false,
		"pending_change_type": nil,
		"desired_config":      nil,
		"last_edited_at":      nil,
		"last_edited_by":      nil,
	}).Error
}

// MarkForRemoval marks a component instance for removal (pending delete).
func (s *mysqlComponentInstanceStore) MarkForRemoval(ctx context.Context, id uint64, editedBy string) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"has_pending_changes": true,
			"pending_change_type": model.PendingChangeTypeRemove,
			"last_edited_at":      now,
			"last_edited_by":      editedBy,
		}).Error
}

// UpdateDesiredConfig updates the desired config and pending change status.
func (s *mysqlComponentInstanceStore) UpdateDesiredConfig(
	ctx context.Context,
	id uint64,
	desiredConfig model.JSON,
	changeType, editedBy string,
) error {
	now := time.Now()
	return s.db.WithContext(ctx).Model(&model.ComponentInstance{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"desired_config":      desiredConfig,
			"has_pending_changes": true,
			"pending_change_type": changeType,
			"last_edited_at":      now,
			"last_edited_by":      editedBy,
		}).Error
}

// DeletePendingAddComponents deletes components that are pending add (not yet deployed).
func (s *mysqlComponentInstanceStore) DeletePendingAddComponents(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	query := s.db.WithContext(ctx).
		Where("environment_id = ? AND pending_change_type = ?", envID, model.PendingChangeTypeAdd)

	if len(componentIDs) > 0 {
		query = query.Where("component_id IN ?", componentIDs)
	}

	return query.Delete(&model.ComponentInstance{}).Error
}
