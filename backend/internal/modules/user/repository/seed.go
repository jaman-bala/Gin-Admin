package repository

import (
	"context"
	"fmt"
	"log/slog"

	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/hash"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/phone"

	"github.com/jmoiron/sqlx"
)

// SeedSuperuser creates the initial superuser unless a live account already
// uses its email or phone. It needs the password and at least one of email
// and phone; otherwise it is a no-op with a warning. There are deliberately no
// built-in defaults, since a public default login is a known target.
func SeedSuperuser(ctx context.Context, db *sqlx.DB, adminEmail, adminPhone, password string) error {
	// Store both identifiers in the form the login path normalizes to,
	// otherwise the seeded account could never log in.
	adminEmail = userdomain.NormalizeEmail(adminEmail)
	adminPhone = phone.Normalize(adminPhone)

	if password == "" || (adminEmail == "" && adminPhone == "") {
		slog.Warn("ADMIN_DEFAULT_PASSWORD and at least one of ADMIN_DEFAULT_EMAIL / ADMIN_DEFAULT_PHONE must be set — skipping superuser seeding")
		return nil
	}

	hashedPassword, err := hash.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash superuser password: %w", err)
	}

	// No conflict target: a clash on either unique index (live email or live
	// phone) means the account, or someone holding one of its identifiers,
	// already exists, and seeding must leave it alone.
	const query = `
		INSERT INTO users (email, phone, password, role, is_active)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING
	`
	result, err := db.ExecContext(ctx, query, adminEmail, adminPhone, hashedPassword, "superuser", true)
	if err != nil {
		return fmt.Errorf("failed to seed superuser: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read seeded rows: %w", err)
	}
	if rows > 0 {
		slog.Info("Superuser created", "email", adminEmail, "phone", adminPhone)
	} else {
		slog.Info("Superuser not created: a live account already uses this email or phone", "email", adminEmail, "phone", adminPhone)
	}
	return nil
}
