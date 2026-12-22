// Package postgres provides the PostgreSQL connection, migrations, the
// transaction manager and the helpers shared by module repositories.
package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/config"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq" // postgres driver
	goose "github.com/pressly/goose/v3"
)

// migrationLockKey is the pg_advisory_lock key that serializes migration runs
// across instances. Any fixed value works as long as every instance uses the
// same one and nothing else in the database uses it.
const migrationLockKey int64 = 7_405_118_302

// InitDB connects to the database and configures the connection pool.
// Migrations and seeding are the caller's job (see cmd/api and cmd/migrate).
func InitDB(cfg *config.Config) (*sqlx.DB, error) {
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.Name,
		cfg.Database.SSLMode,
	)

	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to db: %w", err)
	}

	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	return db, nil
}

// Migrate applies all pending goose migrations from dir.
//
// goose has no locking of its own: with RUN_MIGRATIONS=true and several
// replicas starting together, two instances would apply the same migration
// concurrently. A session-level advisory lock held on one dedicated connection
// makes the other instances wait; once they get the lock, goose finds nothing
// left to apply.
func Migrate(ctx context.Context, db *sqlx.DB, dir string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("failed to get connection for migration lock: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("failed to acquire migration lock: %w", err)
	}
	defer func() {
		// Background context: the lock must be released even if ctx was
		// cancelled, otherwise it lives until the connection is recycled.
		if _, err := conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLockKey); err != nil {
			slog.Error("Failed to release migration lock", "error", err)
		}
	}()

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("failed to set goose dialect: %w", err)
	}

	slog.Info("Applying database migrations...")
	if err := goose.UpContext(ctx, db.DB, dir); err != nil {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}
	slog.Info("Migrations applied successfully.")
	return nil
}
