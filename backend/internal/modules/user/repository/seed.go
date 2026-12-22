package repository

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/hash"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/phone"

	"github.com/jmoiron/sqlx"
)

// SeedSuperuser creates the initial superuser if no live account with that
// phone exists. It is a no-op (with a warning) when phone or password is
// empty: there is deliberately no built-in default phone, since a public
// default is a known login target.
func SeedSuperuser(ctx context.Context, db *sqlx.DB, adminPhone, password string) error {
	if adminPhone == "" || password == "" {
		slog.Warn("ADMIN_DEFAULT_PHONE or ADMIN_DEFAULT_PASSWORD not set — skipping superuser seeding")
		return nil
	}

	// Store the phone in the same form the login path normalizes to,
	// otherwise the seeded account could never log in.
	adminPhone = phone.Normalize(adminPhone)

	hashedPassword, err := hash.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash superuser password: %w", err)
	}

	const query = `
		INSERT INTO users (phone, password, role, is_active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (phone) WHERE deleted_at IS NULL DO NOTHING
	`
	result, err := db.ExecContext(ctx, query, adminPhone, hashedPassword, "superuser", true)
	if err != nil {
		return fmt.Errorf("failed to seed superuser: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read seeded rows: %w", err)
	}
	if rows > 0 {
		slog.Info("Superuser created", "phone", adminPhone)
	} else {
		slog.Info("Superuser already exists, skipping", "phone", adminPhone)
	}
	return nil
}
