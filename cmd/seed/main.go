package main

import (
	"context"
	"fmt"
	"log"

	"kallpa-api/internal/config"
	"kallpa-api/internal/platform/db"
	"kallpa-api/internal/seed"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Seeder failed: %v", err)
	}
}

func run() error {
	cfg := config.Load()

	database, err := db.Init(cfg.DBName)
	if err != nil {
		return fmt.Errorf("database initialization failed: %w", err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		return fmt.Errorf("failed to access database connection: %w", err)
	}
	defer func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			log.Printf("Failed to close database: %v", closeErr)
		}
	}()

	if err := db.Migrate(database); err != nil {
		return fmt.Errorf("database migration failed: %w", err)
	}

	opts := seed.DefaultOptions()
	opts.StoreName = config.GetEnv("SEED_STORE_NAME", opts.StoreName)
	opts.StoreSlug = config.GetEnv("SEED_STORE_SLUG", opts.StoreSlug)
	opts.UserName = config.GetEnv("SEED_ADMIN_NAME", opts.UserName)
	opts.UserEmail = config.GetEnv("SEED_ADMIN_EMAIL", opts.UserEmail)
	opts.UserPassword = config.GetEnv("SEED_ADMIN_PASSWORD", opts.UserPassword)
	opts.UserPhone = config.GetEnv("SEED_ADMIN_PHONE", opts.UserPhone)

	result, err := seed.Run(context.Background(), database, &opts)
	if err != nil {
		return err
	}

	log.Printf("Seeder completed: store=%q (id=%d, created=%t), user=%q (id=%d, created=%t, role=%s)",
		result.Store.Name, result.Store.ID, result.StoreCreated,
		result.User.Email, result.User.ID, result.UserCreated, result.User.Role,
	)
	if result.UserCreated {
		log.Printf("Test login account: email=%s password=%s", result.User.Email, opts.UserPassword)
	} else {
		log.Printf("User %s already existed; existing password and profile were preserved", result.User.Email)
	}
	return nil
}
