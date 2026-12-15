//go:build integration

package taskengine_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/tests/integration/internal/testmysql"
)

// TestListTasksLargeSnapshot 验证按未建索引的时间列排序时，大快照仍能在默认排序缓冲区下分页。
func TestListTasksLargeSnapshot(t *testing.T) {
	db := testmysql.Start(t).DB
	require.NoError(t, db.AutoMigrate(&model.TaskEngineMetadata{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.Exec("SET SESSION sort_buffer_size = 262144").Error)

	s := taskengine.NewMySQLMetadataStore(db)
	ctx := context.Background()
	dag := model.JSON(`{"name":"历史任务","payload":"` + strings.Repeat("x", 1<<20) + `"}`)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, finishHour := range []int{6, 4, 1, 5, 2, 3} {
		finished := base.Add(time.Duration(finishHour) * time.Hour)
		row := &model.TaskEngineMetadata{
			ProjectID:  "p",
			TaskID:     fmt.Sprintf("t-%d", i),
			SpaceID:    "s",
			DagJSON:    dag,
			FinishedAt: &finished,
		}
		row.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		require.NoError(t, s.Create(ctx, row))
	}

	// 捕获 List 实际执行的有序分页查询及绑定参数，供默认排序的执行计划断言使用。
	var pageSQL string
	var pageArgs []any
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:capture_task_page", func(tx *gorm.DB) {
		if _, ordered := tx.Statement.Clauses["ORDER BY"]; ordered {
			pageSQL = tx.Statement.SQL.String()
			pageArgs = slices.Clone(tx.Statement.Vars)
		}
	}))

	for _, tc := range []struct {
		sortBy string
		want   []string
	}{
		{"", []string{"t-3", "t-2"}},
		{"finished_at", []string{"t-1", "t-5"}},
	} {
		pageSQL = ""
		pageArgs = nil

		rows, total, err := s.List(ctx, &taskengine.ListFilter{SpaceID: "s", SortBy: tc.sortBy, Page: 2, PageSize: 2})
		require.NoError(t, err)
		require.EqualValues(t, 6, total)
		require.Len(t, rows, len(tc.want))
		for i, row := range rows {
			require.Equal(t, tc.want[i], row.TaskID)
			require.Equal(t, "历史任务", row.Name)
		}
		if tc.sortBy == "" {
			require.NotEmpty(t, pageSQL)
			var plan struct{ Key, Extra string }
			require.NoError(t, db.Raw("EXPLAIN "+pageSQL, pageArgs...).Scan(&plan).Error)
			require.Equal(t, "idx_task_space_page", plan.Key)
			require.NotContains(t, plan.Extra, "filesort")
		}
	}
}
