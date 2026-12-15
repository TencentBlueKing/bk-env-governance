package taskengine

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	defaultListPage     = 1
	defaultListPageSize = 20
	maxListPageSize     = 200
)

// taskListBaseColumns 与 TaskListItem 的展示字段保持一一对应，避免读取大体积 dag_json。
const taskListBaseColumns = `id, task_id, space_id, environment_id, name, description, task_type, status, priority,
	created_by, created_at, updated_at, started_at, finished_at, trigger_type, trigger_source, reason`

// List 按筛选条件分页查询任务元数据列表，默认按 created_at DESC 排序。
// 采用两段式查询（先仅按主键排序分页，再按主键批量回表），避免大快照进入 MySQL 排序缓冲区触发 1038。
func (s *mysqlMetadataStore) List(
	ctx context.Context,
	filter *ListFilter,
) ([]TaskListItem, int64, error) {
	if filter == nil {
		filter = &ListFilter{}
	}

	db := s.db.WithContext(ctx)

	var total int64
	if err := taskListQuery(db, filter).Count(&total).Error; err != nil || total == 0 {
		return nil, total, err
	}

	rows, err := readTaskPage(db, filter)
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func taskListQuery(db *gorm.DB, filter *ListFilter) *gorm.DB {
	query := db.Model(&model.TaskEngineMetadata{})
	if filter.SpaceID != "" {
		query = query.Where("space_id = ?", filter.SpaceID)
	}
	if filter.EnvironmentID != "" {
		query = query.Where("environment_id = ?", filter.EnvironmentID)
	}
	if filter.TaskType != "" {
		query = query.Where("task_type = ?", filter.TaskType)
	}
	if statuses := expandStatusFilter(filter.Status); len(statuses) == 1 {
		query = query.Where("status = ?", statuses[0])
	} else if len(statuses) > 1 {
		query = query.Where("status IN ?", statuses)
	}
	if filter.Priority != "" {
		query = query.Where("priority = ?", filter.Priority)
	}
	if filter.TriggeredBy != "" {
		query = query.Where("created_by = ?", filter.TriggeredBy)
	}
	if filter.StartTime != nil && !filter.StartTime.IsZero() {
		query = query.Where("created_at >= ?", *filter.StartTime)
	}
	if filter.EndTime != nil && !filter.EndTime.IsZero() {
		query = query.Where("created_at <= ?", *filter.EndTime)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		pattern := "%" + kw + "%"
		query = query.Where("(name LIKE ? OR task_id LIKE ? OR description LIKE ?)", pattern, pattern, pattern)
	}

	return query
}

func readTaskPage(db *gorm.DB, filter *ListFilter) ([]TaskListItem, error) {
	page := filter.Page
	if page <= 0 {
		page = defaultListPage
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultListPageSize
	}
	if pageSize > maxListPageSize {
		pageSize = maxListPageSize
	}

	orderClause := buildTaskListOrderClause(filter.SortBy, filter.SortOrder)

	// 第一段：排序仅携带主键，即使按未建索引列触发 filesort 也不会携带大快照与长文本。
	var ids []uint64
	err := taskListQuery(db, filter).
		Order(orderClause).
		Offset((page-1)*pageSize).
		Limit(pageSize).
		Pluck("id", &ids).Error
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	// 第二段：按主键批量回表。
	// - name 缺失时仅在数据库侧提取 dag_json 中的标量 $.name，避免将 MB 级快照传回应用层。
	// - 仅当空间/类型/创建人任一缺失时才回读 vars_json，避免空间级任务（environment_id 合法为空）每次全量加载。
	selectColumns := taskListBaseColumns + `,
		` + legacyNameSelectExpr(db) + `,
		CASE WHEN space_id = '' OR task_type = '' OR created_by = ''
			THEN vars_json END AS vars_json`
	var rows []taskListRow
	if err := db.Model(&model.TaskEngineMetadata{}).
		Select(selectColumns).
		Where("id IN ?", ids).
		Find(&rows).Error; err != nil {
		return nil, err
	}

	byID := make(map[uint64]TaskListItem, len(rows))
	for i := range rows {
		byID[rows[i].ID] = rows[i].listItem()
	}
	ordered := make([]TaskListItem, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			ordered = append(ordered, item)
		}
	}
	return ordered, nil
}

// legacyNameSelectExpr 仅在 name 为空时从 dag_json 提取字符串类型的 $.name，避免读取整份大快照。
func legacyNameSelectExpr(db *gorm.DB) string {
	if db.Name() == "mysql" {
		return `CASE WHEN name = '' AND JSON_TYPE(JSON_EXTRACT(dag_json, '$.name')) = 'STRING'
			THEN JSON_UNQUOTE(JSON_EXTRACT(dag_json, '$.name')) END AS legacy_name`
	}
	return `CASE WHEN name = '' AND json_type(dag_json, '$.name') = 'text'
		THEN json_extract(dag_json, '$.name') END AS legacy_name`
}

// expandStatusFilter 兼容常见状态别名（pending/init、cancelled/canceled、paused/suspended）。
func expandStatusFilter(raw string) []string {
	st := strings.ToLower(strings.TrimSpace(raw))
	if st == "" {
		return nil
	}
	switch st {
	case "pending", "init":
		return []string{"init", "pending", "starting"}
	case "canceled", "cancelled":
		return []string{"canceled", "cancelled"}
	case "suspended", "paused":
		return []string{"suspended", "paused"}
	default:
		return []string{st}
	}
}

// buildTaskListOrderClause 对排序字段与方向做白名单校验，防止 SQL 注入。
func buildTaskListOrderClause(sortBy, sortOrder string) string {
	col := "created_at"
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "created_at", "createdat":
		col = "created_at"
	case "updated_at", "updatedat":
		col = "updated_at"
	case "started_at", "startedat":
		col = "started_at"
	case "finished_at", "finishedat":
		col = "finished_at"
	}

	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
		dir = "ASC"
	}
	return col + " " + dir + ", id " + dir
}

// taskListRow 仅在存储层承接列表展示列与按需读取的历史兜底字段。
type taskListRow struct {
	TaskListItem `gorm:"embedded"`
	LegacyName   string     `gorm:"column:legacy_name"`
	VarsJSON     model.JSON `gorm:"column:vars_json"`
}

func (r *taskListRow) listItem() TaskListItem {
	item := r.TaskListItem
	item.Name = cmp.Or(item.Name, r.LegacyName)
	if len(r.VarsJSON) > 0 {
		var vars map[string]any
		if json.Unmarshal(r.VarsJSON, &vars) == nil {
			item.SpaceID = cmp.Or(item.SpaceID, stringVal(vars, "space_id"))
			item.EnvironmentID = cmp.Or(item.EnvironmentID, stringVal(vars, "environment_id"))
			item.TaskType = cmp.Or(item.TaskType, stringVal(vars, "task_type"))
			item.CreatedBy = cmp.Or(item.CreatedBy, stringVal(vars, "operator"))
		}
	}
	return item
}

func stringVal(m map[string]any, key string) string {
	value, _ := m[key].(string)
	return value
}
