package db_test

import (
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
}

func TestDBInit_InvalidPath(t *testing.T) {
	_, err := db.Init("/nonexistent/path/db.sqlite")
	if err == nil {
		t.Error("db.Init should return error for invalid path")
	}
}
