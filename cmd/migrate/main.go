// Package main provides the database migration entrypoint.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
)

// migrateComponentSpaceIDToString migrates component_templates and component_instances
// space_id from bigint (spaces.id) to varchar(64) (spaces.space_id business ID).
// Idempotent: skips if column is already varchar.
func migrateComponentSpaceIDToString(db *gorm.DB) error {
	for _, table := range []string{"component_templates", "component_instances"} {
		var colType string
		err := db.Raw(
			"SELECT COLUMN_TYPE FROM INFORMATION_SCHEMA.COLUMNS "+
				"WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? "+
				"AND COLUMN_NAME = 'space_id'",
			table,
		).Scan(&colType).Error
		if err != nil {
			return fmt.Errorf("check column type for %s: %w", table, err)
		}
		if colType == "" {
			continue
		}
		// Already string type (varchar/char)
		if colType == "varchar(64)" || colType == "char(64)" {
			continue
		}
		// Migrate: add temp column, backfill from spaces, drop old, rename
		tmpCol := "space_id_new"
		if err := db.Exec(
			fmt.Sprintf(
				"ALTER TABLE `%s` ADD COLUMN `%s` VARCHAR(64) NULL",
				table,
				tmpCol,
			),
		).Error; err != nil {
			return fmt.Errorf("add column %s.%s: %w", table, tmpCol, err)
		}
		if err := db.Exec(fmt.Sprintf(
			"UPDATE `%s` ct INNER JOIN `spaces` s ON ct.space_id = s.id SET ct.%s = s.space_id",
			table, tmpCol,
		)).Error; err != nil {
			return fmt.Errorf("backfill %s.space_id from spaces: %w", table, err)
		}
		if err := db.Exec(fmt.Sprintf("ALTER TABLE `%s` DROP COLUMN `space_id`", table)).Error; err != nil {
			return fmt.Errorf("drop old space_id on %s: %w", table, err)
		}
		if err := db.Exec(
			fmt.Sprintf(
				"ALTER TABLE `%s` CHANGE COLUMN `%s` `space_id` VARCHAR(64) NULL",
				table,
				tmpCol,
			),
		).Error; err != nil {
			return fmt.Errorf("rename %s to space_id on %s: %w", tmpCol, table, err)
		}
		if table == "component_instances" {
			if err := db.Exec(
				"ALTER TABLE `component_instances` " +
					"MODIFY COLUMN `space_id` VARCHAR(64) NOT NULL",
			).Error; err != nil {
				return fmt.Errorf("set component_instances.space_id NOT NULL: %w", err)
			}
		}
	}
	return nil
}

var configPath = flag.String("config", "configs/environment-server.yaml", "path to config file")

func main() {
	flag.Parse()

	cfg, err := config.LoadEnvironmentServerConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	mysqlClient, err := mysql.New(&cfg.Database, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to connect to MySQL: %v\n", err)
		os.Exit(1)
	}
	defer mysqlClient.Close()

	fmt.Println("Starting database migration...")
	// Legacy workflow-engine SQL migrations are no longer invoked here.
	// Existing historical workflow tables remain on already-provisioned databases; new installs rely on
	// task-server compatibility initialization until the develop adapter owns schema.
	// Application table task_engine_metadata is created via GORM AutoMigrate below.

	if err := migrateComponentSpaceIDToString(mysqlClient.DB()); err != nil {
		fmt.Fprintf(os.Stderr, "component space_id migration failed: %v\n", err)
		os.Exit(1)
	}

	if err := mysqlClient.AutoMigrate(
		&model.Space{},
		&model.Member{},
		&model.Role{},
		&model.SpaceBcsProject{},
		&model.IAMGradeManager{},
		&model.IAMRole{},
		&model.Environment{},
		&model.EnvironmentTemplate{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
		&model.ComponentTemplate{},
		&model.ComponentInstance{},
		&model.ComponentSubResource{},
		&model.ConfigSet{},
		&model.ConfigSetVersion{},
		&model.Variable{},
		&model.VariableHistory{},
		&model.AuditLog{},
		&model.AlertRule{},
		&model.Alert{},
		&model.Credential{},
		&model.CredentialType{},
		&model.CredentialUsageLog{},
		&model.DependencyValidationResult{},
		&model.Plugin{},
		&model.PluginInstance{},
		&model.PluginCallLog{},
		&model.TaskEngineMetadata{},
		&model.HookExecutionLog{},
		&model.UserAccessToken{},
	); err != nil {
		// Error 1050: Table already exists — safe to ignore during idempotent re-runs
		// (e.g. reused containers in E2E). AutoMigrate is additive so existing tables are fine.
		if strings.Contains(err.Error(), "1050") {
			fmt.Println("Tables already exist, skipping creation")
		} else {
			fmt.Fprintf(os.Stderr, "migration failed: %v\n", err)
			os.Exit(1)
		}
	}

	skipped, err := taskengine.BackfillListFields(context.Background(), mysqlClient.DB())
	if err != nil {
		fmt.Fprintf(os.Stderr, "回填任务列表索引失败: %v\n", err)
		os.Exit(1)
	}
	if skipped > 0 {
		fmt.Printf("有 %d 个历史任务无法确认归属，仅支持按任务 ID 查询\n", skipped)
	}

	if err := seedCredentialTypes(mysqlClient.DB()); err != nil {
		fmt.Fprintf(os.Stderr, "seed credential types failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Database migration completed successfully!")
}
