package main

import (
	"context"
	"flag"
	"fmt"
	userrepository "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/repository"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/config"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"
	"log"
	"os"

	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"
)

const (
	defaultMigrationDir = "migrations"
)

func main() {
	// 1. Setup flags
	flag.Usage = func() {
		fmt.Printf("Usage: %s [options] <command> [arguments]\n", os.Args[0])
		fmt.Printf("Commands:\n")
		fmt.Printf("  up                   Migrate the database to the most recent version available\n")
		fmt.Printf("  up-by-one            Migrate the database up by 1\n")
		fmt.Printf("  up-to VERSION        Migrate the database to a specific VERSION\n")
		fmt.Printf("  down                 Roll back the version by 1\n")
		fmt.Printf("  down-to VERSION      Roll back to a specific VERSION\n")
		fmt.Printf("  redo                 Re-run the latest migration\n")
		fmt.Printf("  reset                Roll back all migrations\n")
		fmt.Printf("  status               Dump the migration status for the current DB\n")
		fmt.Printf("  version              Print the current version of the database\n")
		fmt.Printf("  create NAME [type]   Creates new migration file with the current timestamp\n")
		fmt.Printf("  fix                  Apply sequential corrections to migrations (fixes existing filenames)\n")
		fmt.Printf("Options:\n")
		flag.PrintDefaults()
	}

	dir := flag.String("dir", defaultMigrationDir, "directory with migration files")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	command := args[0]

	// 2. Load configuration
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	// 3. Connect to database
	db, err := postgres.InitDB(cfg)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()

	// 4. "up" goes through postgres.Migrate (advisory lock, safe to run while
	// app replicas with RUN_MIGRATIONS=true start) and then seeds the
	// superuser, so this command alone prepares a fresh database.
	if command == "up" {
		if err := postgres.Migrate(ctx, db, *dir); err != nil {
			log.Fatalf("migrate up: %v", err)
		}
		if err := userrepository.SeedSuperuser(ctx, db, cfg.Admin.Email, cfg.Admin.Phone, cfg.Admin.Password); err != nil {
			log.Fatalf("seed superuser: %v", err)
		}
		return
	}

	// 5. Every other command goes straight to goose.
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("failed to set goose dialect: %v", err)
	}
	if err := goose.RunContext(ctx, command, db.DB, *dir, args[1:]...); err != nil {
		log.Fatalf("goose run: %v", err)
	}
}
