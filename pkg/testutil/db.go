// Package testutil provides shared helpers for tests.
package testutil

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbCounter atomic.Uint64

// SetupTestDB creates an isolated SQLite in-memory database for testing.
// It auto-migrates the provided models and registers cleanup on test completion.
func SetupTestDB(t *testing.T, models ...interface{}) *gorm.DB {
	t.Helper()

	// Sanitize test name for use as SQLite identifier (slashes not allowed in file path)
	dbName := strings.ReplaceAll(t.Name(), "/", "_")
	seq := dbCounter.Add(1)
	dsn := fmt.Sprintf("file:%s_%d?mode=memory&cache=shared", dbName, seq)
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}

	if len(models) > 0 {
		if err := db.AutoMigrate(models...); err != nil {
			t.Fatalf("failed to auto-migrate: %v", err)
		}
	}

	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err != nil {
			t.Logf("failed to get underlying DB for cleanup: %v", err)
			return
		}
		if sqlDB != nil {
			_ = sqlDB.Close()
		}
	})

	return db
}
