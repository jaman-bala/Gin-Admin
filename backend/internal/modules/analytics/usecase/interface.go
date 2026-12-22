// Package usecase provides the analytics application layer for reporting and statistics.
package usecase

import (
	"context"
	analyticsdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/domain"
)

// UseCase provides methods for retrieving aggregated statistics.
type UseCase interface {
	GetUserStats(ctx context.Context) (*analyticsdomain.UserStats, error)
}
