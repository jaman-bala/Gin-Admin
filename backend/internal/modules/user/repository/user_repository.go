package repository

import (
	"context"
	"database/sql"
	stdErrors "errors"
	"fmt"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"uuid"
)

var patchableUserColumns = map[string]struct{}{
	"first_name":  {},
	"last_name":   {},
	"middle_name": {},
	"email":       {},
	"phone":       {},
	"password":    {},
	"role":        {},
	"photo":       {},
	"telegram":    {},
	"is_active":   {},
}

// userSortColumns whitelists the API sort fields (see
// userdomain.FilterParams) and maps them to columns. Only these strings ever
// reach ORDER BY.
var userSortColumns = map[string]string{
	"created_at": "created_at",
	"last_name":  "last_name",
	"first_name": "first_name",
	"phone":      "phone",
	"email":      "email",
}

const (
	// The default listing matches ix_users_live_created_at. id is UUIDv7
	// (time-ordered), so "id DESC" as the tie-breaker keeps newest-first
	// among equal timestamps and makes paging stable for every sort.
	userDefaultOrder = "created_at DESC"
	userTieBreaker   = "id DESC"
)

// UserDB represents the user record in the database.
type UserDB struct {
	ID         uuid.UUID  `db:"id"`
	FirstName  string     `db:"first_name"`
	LastName   string     `db:"last_name"`
	MiddleName string     `db:"middle_name"`
	Email      string     `db:"email"`
	Phone      string     `db:"phone"`
	Password   string     `db:"password"`
	Role       string     `db:"role"`
	Photo      string     `db:"photo"`
	Telegram   string     `db:"telegram"`
	IsActive   bool       `db:"is_active"`
	CreatedAt  time.Time  `db:"created_at"`
	UpdatedAt  time.Time  `db:"updated_at"`
	DeletedAt  *time.Time `db:"deleted_at"`
	Version    int        `db:"version"`
}

func (m *UserDB) ToEntity() *userdomain.User {
	return &userdomain.User{
		ID:         m.ID,
		FirstName:  m.FirstName,
		LastName:   m.LastName,
		MiddleName: m.MiddleName,
		Email:      m.Email,
		Phone:      m.Phone,
		Password:   m.Password,
		Role:       userdomain.Role(m.Role),
		Photo:      m.Photo,
		Telegram:   m.Telegram,
		IsActive:   m.IsActive,
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
		DeletedAt:  m.DeletedAt,
		Version:    m.Version,
	}
}

func fromUserEntity(e *userdomain.User) *UserDB {
	return &UserDB{
		ID:         e.ID,
		FirstName:  e.FirstName,
		LastName:   e.LastName,
		MiddleName: e.MiddleName,
		Email:      e.Email,
		Phone:      e.Phone,
		Password:   e.Password,
		Role:       string(e.Role),
		Photo:      e.Photo,
		Telegram:   e.Telegram,
		IsActive:   e.IsActive,
		CreatedAt:  e.CreatedAt,
		UpdatedAt:  e.UpdatedAt,
		DeletedAt:  e.DeletedAt,
		Version:    e.Version,
	}
}

type userRepository struct {
	postgres.Base
}

// Constraint names from the migrations that map to domain errors.
const (
	uxUsersPhoneActive    = "ux_users_phone_active"
	uxUsersEmailActive    = "ux_users_email_active"
	ckUsersContactPresent = "ck_users_contact_present"
)

// mapWriteError turns constraint violations of a users INSERT/UPDATE into
// domain errors. users has two unique indexes besides the PK, so the
// constraint name decides which value is taken. Any other violation is a bug
// (or a schema the code does not know yet): it is returned wrapped as-is and
// surfaces as a logged 500 rather than being mislabelled for the client.
func mapWriteError(err error) error {
	if constraint, ok := postgres.UniqueViolationConstraint(err); ok {
		switch constraint {
		case uxUsersEmailActive:
			return userdomain.ErrEmailAlreadyExists
		case uxUsersPhoneActive:
			return userdomain.ErrPhoneAlreadyExists
		}
		return fmt.Errorf("unexpected unique violation on %q: %w", constraint, err)
	}
	if constraint, ok := postgres.CheckViolationConstraint(err); ok && constraint == ckUsersContactPresent {
		// The use cases reject this before writing; reaching the CHECK means
		// a path skipped that rule.
		return userdomain.ContactRequiredError()
	}
	return err
}

// NewUserRepository creates a new instance of UserRepository.
func NewUserRepository(db *sqlx.DB) userdomain.Repository {
	return &userRepository{postgres.Base{DB: db}}
}

func (r *userRepository) Create(ctx context.Context, u *userdomain.User) error {
	query := `
		INSERT INTO users (id, first_name, last_name, middle_name, email, phone, password, role, photo, telegram, is_active, created_at, updated_at)
		VALUES (:id, :first_name, :last_name, :middle_name, :email, :phone, :password, :role, :photo, :telegram, :is_active, :created_at, :updated_at)
	`
	dbModel := fromUserEntity(u)
	if _, err := sqlx.NamedExecContext(ctx, r.Q(ctx), query, dbModel); err != nil {
		return mapWriteError(err)
	}
	return nil
}

func (r *userRepository) GetWithFilters(ctx context.Context, params userdomain.FilterParams) ([]*userdomain.User, int64, error) {
	// Build dynamic WHERE clause
	where := " WHERE deleted_at IS NULL"
	args := []any{}
	argIdx := 1

	if params.Search != "" {
		where += ` AND (
			first_name ILIKE $` + fmt.Sprintf("%d", argIdx) + ` OR
			last_name  ILIKE $` + fmt.Sprintf("%d", argIdx) + ` OR
			phone      ILIKE $` + fmt.Sprintf("%d", argIdx) + ` OR
			email      ILIKE $` + fmt.Sprintf("%d", argIdx) + `
		)`
		args = append(args, "%"+params.Search+"%")
		argIdx++
	}

	if params.IsActive != nil {
		where += ` AND is_active = $` + fmt.Sprintf("%d", argIdx)
		args = append(args, *params.IsActive)
	}

	orderBy := postgres.OrderBy(params.Sort, userSortColumns, userDefaultOrder, userTieBreaker)
	usersDB, total, err := r.SelectPage[UserDB](ctx, "users", where, orderBy, params.Page, params.Limit, args...)
	if err != nil {
		return nil, 0, err
	}
	return postgres.MapSlice(usersDB, (*UserDB).ToEntity), total, nil
}

func (r *userRepository) GetID(ctx context.Context, id uuid.UUID) (*userdomain.User, error) {
	var uDB UserDB
	query := `SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL`
	err := sqlx.GetContext(ctx, r.Q(ctx), &uDB, query, id)
	if err != nil {
		if stdErrors.Is(err, sql.ErrNoRows) {
			return nil, userdomain.ErrUserNotFound
		}
		return nil, err
	}
	return uDB.ToEntity(), nil
}

// Patch performs an optimistic-locked update: u.Version must match the
// value last read (via GetID/FindByPhone/FindByEmail/GetWithFilters). If another write
// changed the row in between, version no longer matches, zero rows are
// affected, and this returns ErrStaleWrite instead of silently overwriting
// the concurrent change.
func (r *userRepository) Patch(ctx context.Context, u *userdomain.User) error {
	query := `
		UPDATE users
		SET first_name=:first_name,
			last_name=:last_name,
			middle_name=:middle_name,
			email=:email,
			phone=:phone,
			password=:password,
			role=:role,
			photo=:photo,
			telegram=:telegram,
			is_active=:is_active,
			updated_at=:updated_at,
			version=version + 1
		WHERE id=:id AND version=:version AND deleted_at IS NULL
	`
	dbModel := fromUserEntity(u)
	result, err := sqlx.NamedExecContext(ctx, r.Q(ctx), query, dbModel)
	if err != nil {
		return mapWriteError(err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return apperr.ErrStaleWrite
	}
	return nil
}

func (r *userRepository) PatchFields(ctx context.Context, id uuid.UUID, fields userdomain.PatchData) error {
	if len(fields) == 0 {
		return nil
	}

	cols := make([]string, 0, len(fields))
	for col := range fields {
		if _, ok := patchableUserColumns[col]; !ok {
			return fmt.Errorf("%w: %q", userdomain.ErrInvalidPatchField, col)
		}
		cols = append(cols, col)
	}
	sort.Strings(cols)

	setClauses := make([]string, 0, len(cols)+1)
	args := make([]any, 0, len(cols)+2)
	idx := 1
	for _, col := range cols {
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", col, idx))
		args = append(args, fields[col])
		idx++
	}
	setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", idx))
	args = append(args, time.Now())
	idx++
	args = append(args, id)

	query := fmt.Sprintf(
		"UPDATE users SET %s WHERE id = $%d AND deleted_at IS NULL",
		strings.Join(setClauses, ", "), idx,
	)

	if _, err := r.Q(ctx).ExecContext(ctx, query, args...); err != nil {
		return mapWriteError(err)
	}
	return nil
}

// LockActiveSuperusers takes row locks on all active superusers (FOR UPDATE).
// A concurrent transaction running the same statement waits for ours to
// finish and then re-evaluates the WHERE clause against the committed result,
// so two superusers cannot demote each other at the same time and leave none.
func (r *userRepository) LockActiveSuperusers(ctx context.Context) (int, error) {
	var ids []uuid.UUID
	const query = `SELECT id FROM users WHERE role = 'superuser' AND is_active AND deleted_at IS NULL ORDER BY id FOR UPDATE`
	if err := sqlx.SelectContext(ctx, r.Q(ctx), &ids, query); err != nil {
		return 0, err
	}
	return len(ids), nil
}

func (r *userRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE users SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	_, err := r.Q(ctx).ExecContext(ctx, query, id)
	return err
}

func (r *userRepository) FindByPhone(ctx context.Context, phone string) (*userdomain.User, error) {
	return r.findLiveBy(ctx, "phone", phone)
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*userdomain.User, error) {
	return r.findLiveBy(ctx, "email", email)
}

// findLiveBy loads the live account whose column equals value. column is
// always a constant from the callers above, never client input. An empty
// value matches nothing on purpose: the empty string means "not set", and
// many accounts share it.
func (r *userRepository) findLiveBy(ctx context.Context, column, value string) (*userdomain.User, error) {
	if value == "" {
		return nil, userdomain.ErrUserNotFound
	}
	var uDB UserDB
	query := `SELECT * FROM users WHERE ` + column + ` = $1 AND deleted_at IS NULL`
	err := sqlx.GetContext(ctx, r.Q(ctx), &uDB, query, value)
	if err != nil {
		if stdErrors.Is(err, sql.ErrNoRows) {
			return nil, userdomain.ErrUserNotFound
		}
		return nil, err
	}
	return uDB.ToEntity(), nil
}
