package db_test

import (
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/glebarez/sqlite"

	"kallpa-api/internal/platform/db"
)

func TestDBInit_ValidSQLiteInMemory(t *testing.T) {
	gormDB, err := db.Init(":memory:")
	if err != nil {
		t.Fatalf("db.Init should not return error for valid SQLite in-memory, got: %v", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		t.Fatalf("db.DB() should not return error, got: %v", err)
	}
	defer sqlDB.Close()

	// Verify the database is open and usable
	if err := sqlDB.Ping(); err != nil {
		t.Errorf("Expected db to be pingable, got error connecting: %v", err)
	}

	var fkEnabled int
	if err := gormDB.Raw("PRAGMA foreign_keys;").Scan(&fkEnabled).Error; err != nil {
		t.Fatalf("failed querying PRAGMA foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Errorf("Expected foreign_keys=1 in :memory:, got %d", fkEnabled)
	}
}

func TestDBInit_FilePragmasConfigured(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "pragmas.db")
	gormDB, err := db.Init(dbPath)
	if err != nil {
		t.Fatalf("db.Init failed for temp file: %v", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		t.Fatalf("db.DB() failed: %v", err)
	}
	defer sqlDB.Close()

	var fkEnabled int
	if err := gormDB.Raw("PRAGMA foreign_keys;").Scan(&fkEnabled).Error; err != nil {
		t.Fatalf("failed querying PRAGMA foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Errorf("Expected PRAGMA foreign_keys=1, got %d", fkEnabled)
	}

	var busyTimeout int
	if err := gormDB.Raw("PRAGMA busy_timeout;").Scan(&busyTimeout).Error; err != nil {
		t.Fatalf("failed querying PRAGMA busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Errorf("Expected PRAGMA busy_timeout=5000, got %d", busyTimeout)
	}

	var journalMode string
	if err := gormDB.Raw("PRAGMA journal_mode;").Scan(&journalMode).Error; err != nil {
		t.Fatalf("failed querying PRAGMA journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Errorf("Expected PRAGMA journal_mode=wal, got %q", journalMode)
	}
}

func TestDBInit_InvalidPath(t *testing.T) {
	_, err := db.Init("/nonexistent/path/db.sqlite")
	if err == nil {
		t.Error("db.Init should return error for invalid path")
	}

	_, err = db.Init("   ")
	if err == nil {
		t.Error("db.Init should return error for empty database name")
	}
}
