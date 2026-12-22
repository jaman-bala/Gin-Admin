package domain

import (
	"context"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"uuid"
)

// Repository defines the interface for audit log persistence.
type Repository interface {
	Create(ctx context.Context, log *AuditLog) error
	CreateBatch(ctx context.Context, logs []AuditLog) error
	GetAll(ctx context.Context) ([]AuditLog, error)
	// GetAllPaginated returns one page; q.Sort uses API field names
	// (created_at), empty means newest first.
	GetAllPaginated(ctx context.Context, q paging.Query, entityID *uuid.UUID) ([]AuditLog, int64, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]AuditLog, error)
	GetByEntity(ctx context.Context, entity string) ([]AuditLog, error)
}
