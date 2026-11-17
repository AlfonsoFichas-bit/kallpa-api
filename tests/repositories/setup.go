package repositories

import (
	"path/filepath"
	"testing"

	"gorm.io/gorm"

	"kallpa-api/internal/platform/db"
)

// SetupRepoDB creates an isolated SQLite database in a temp file, runs AutoMigrate
// for the given models and returns the *gorm.DB. The database is closed via t.Cleanup.
func SetupRepoDB(t *testing.T, models ...interface{}) *gorm.DB {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	gormDB, err := db.Init(path)
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	if err := gormDB.AutoMigrate(models...); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		t.Fatalf("gorm.DB(): %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return gormDB
}
