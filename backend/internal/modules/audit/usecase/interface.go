package usecase

import (
	"context"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"uuid"
)

// UseCase handles business scenarios for audit logging.
type UseCase interface {
	GetAll(ctx context.Context, q paging.Query, entityID *uuid.UUID) (AuditLogListResponse, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]ResponseDTO, error)
}
