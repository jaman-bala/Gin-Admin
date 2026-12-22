// Package postgres provides the implementation of the database repositories.
package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jaman-bala/Gin-Admin/backend/config"
	"github.com/jaman-bala/Gin-Admin/backend/internal/pkg/hash"
	"github.com/jaman-bala/Gin-Admin/backend/internal/pkg/utils"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq" // postgres driver
	goose "github.com/pressly/goose/v3"
)

// migrationLockKey is the pg_advisory_lock key that serializes migration runs
// across instances. Any fixed value works as long as every instance uses the
// same one and nothing else in the database uses it.
const migrationLockKey int64 = 7_405_118_302

// startupTimeout bounds the migrate + seed step at startup. Generous because a
// replica may wait on the advisory lock while another one migrates.
const startupTimeout = 2 * time.Minute

// InitDB initializes the database connection and optionally applies migrations
// and seeds the initial superuser.
func InitDB(cfg *config.Config, runMigrations bool) (*sqlx.DB, error) {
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

	if runMigrations {
		ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
		defer cancel()

		if err := Migrate(ctx, db, "migrations"); err != nil {
			_ = db.Close()
			return nil, err
		}
		if err := SeedSuperuser(ctx, db, cfg.Admin.Phone, cfg.Admin.Password); err != nil {
			_ = db.Close()
			return nil, err
		}
	}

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

// SeedSuperuser creates the initial superuser if no live account with that
// phone exists. It is a no-op (with a warning) when phone or password is
// empty: there is deliberately no built-in default phone, since a public
// default is a known login target.
func SeedSuperuser(ctx context.Context, db *sqlx.DB, phone, password string) error {
	if phone == "" || password == "" {
		slog.Warn("ADMIN_DEFAULT_PHONE or ADMIN_DEFAULT_PASSWORD not set — skipping superuser seeding")
		return nil
	}

	// Store the phone in the same form the login path normalizes to,
	// otherwise the seeded account could never log in.
	phone = utils.NormalizePhone(phone)

	hashedPassword, err := hash.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash superuser password: %w", err)
	}

	const query = `
		INSERT INTO users (phone, password, role, is_active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (phone) WHERE deleted_at IS NULL DO NOTHING
	`
	result, err := db.ExecContext(ctx, query, phone, hashedPassword, "superuser", true)
	if err != nil {
		return fmt.Errorf("failed to seed superuser: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read seeded rows: %w", err)
	}
	if rows > 0 {
		slog.Info("Superuser created", "phone", phone)
	} else {
		slog.Info("Superuser already exists, skipping", "phone", phone)
	}
	return nil
}
