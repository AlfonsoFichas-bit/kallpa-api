package repositories_test

import (
	"testing"

	"kallpa-api/tests/repositories"
)

func TestSetupRepoDB(t *testing.T) {
	db := repositories.SetupRepoDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB(): %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
}
