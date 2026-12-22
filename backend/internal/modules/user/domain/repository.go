package domain

import (
	"context"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"uuid"
)

// FilterParams holds pagination, sort and filter options for user queries.
// Sort uses API field names (created_at, last_name, first_name, phone, email); the
// repository maps them to columns through a whitelist. Empty Sort means the
// default order (newest first).
type FilterParams struct {
	Page     int
	Limit    int
	Sort     []paging.Sort
	Search   string
	IsActive *bool
}

// Repository defines the interface for user persistence.
type Repository interface {
	Create(ctx context.Context, user *User) error
	GetWithFilters(ctx context.Context, params FilterParams) ([]*User, int64, error)
	GetID(ctx context.Context, id uuid.UUID) (*User, error)
	Patch(ctx context.Context, user *User) error
	PatchFields(ctx context.Context, id uuid.UUID, fields PatchData) error
	Delete(ctx context.Context, id uuid.UUID) error
	// FindByPhone and FindByEmail look up a live account by its normalized
	// identifier and return ErrUserNotFound when there is none.
	FindByPhone(ctx context.Context, phone string) (*User, error)
	FindByEmail(ctx context.Context, email string) (*User, error)
	// LockActiveSuperusers locks every active superuser row until the
	// surrounding transaction ends and returns how many there are. It must be
	// called inside tx.Manager.WithinTx; concurrent callers serialize on it,
	// which is what keeps "never remove the last superuser" race-free.
	LockActiveSuperusers(ctx context.Context) (int, error)
}
