package db

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const sqliteDefaultPragmas = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=journal_mode(WAL)"

// Init connects to the SQLite database, configures concurrency and integrity pragmas, and returns the GORM DB instance.
func Init(dbName string) (*gorm.DB, error) {
	trimmed := strings.TrimSpace(dbName)
	if trimmed == "" {
		return nil, fmt.Errorf("database name cannot be empty")
	}

	isBareMemory := trimmed == ":memory:"
	dsn := buildSQLiteDSN(trimmed, isBareMemory)

	gormDB, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		slog.Error("Failed to connect to database", "error", err)
		return nil, err
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		slog.Error("Failed to retrieve underlying sql.DB", "error", err)
		return nil, err
	}

	if isBareMemory {
		// Bare :memory: opens a distinct database per pooled connection unless capped to 1.
		sqlDB.SetMaxOpenConns(1)
	}

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		slog.Error("Failed to ping database", "error", err)
		return nil, err
	}

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA journal_mode = WAL;",
	}
	for _, pragma := range pragmas {
		if err := gormDB.Exec(pragma).Error; err != nil {
			_ = sqlDB.Close()
			slog.Error("Failed to apply SQLite pragma", "pragma", pragma, "error", err)
			return nil, err
		}
	}

	return gormDB, nil
}

func buildSQLiteDSN(dbName string, isBareMemory bool) string {
	if isBareMemory || strings.Contains(dbName, "_pragma=") {
		return dbName
	}
	if strings.Contains(dbName, "?") {
		return dbName + "&" + sqliteDefaultPragmas
	}
	return dbName + "?" + sqliteDefaultPragmas
}
