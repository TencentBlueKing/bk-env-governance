// Package testutil provides package functionality.
package testutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type testModel struct {
	gorm.Model
	Name  string
	Value string
}

func TestSetupTestDB(t *testing.T) {
	t.Run("returns usable gorm.DB instance", func(t *testing.T) {
		db := SetupTestDB(t)
		require.NotNil(t, db)

		sqlDB, err := db.DB()
		require.NoError(t, err)
		assert.NoError(t, sqlDB.Ping())
	})

	t.Run("auto-migrates provided models", func(t *testing.T) {
		db := SetupTestDB(t, &testModel{})
		require.NotNil(t, db)

		assert.True(t, db.Migrator().HasTable(&testModel{}))
	})

	t.Run("supports basic CRUD", func(t *testing.T) {
		db := SetupTestDB(t, &testModel{})

		record := &testModel{Name: "test", Value: "hello"}
		err := db.Create(record).Error
		require.NoError(t, err)
		assert.NotZero(t, record.ID)

		var found testModel
		err = db.First(&found, record.ID).Error
		require.NoError(t, err)
		assert.Equal(t, "test", found.Name)
		assert.Equal(t, "hello", found.Value)

		err = db.Model(&found).Update("value", "updated").Error
		require.NoError(t, err)

		err = db.Delete(&found).Error
		require.NoError(t, err)
	})

	t.Run("each call returns isolated database", func(t *testing.T) {
		db1 := SetupTestDB(t, &testModel{})
		db2 := SetupTestDB(t, &testModel{})

		db1.Create(&testModel{Name: "only-in-db1"})

		var count int64
		db2.Model(&testModel{}).Count(&count)
		assert.Equal(t, int64(0), count, "db2 should be empty")
	})
}
