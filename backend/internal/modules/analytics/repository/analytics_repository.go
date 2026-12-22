package repository

import (
	"context"
	analyticsdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"

	"github.com/jmoiron/sqlx"
)

// analyticsRepository implements analyticsdomain.UserStatsRepository
type analyticsRepository struct {
	postgres.Base
}

// NewAnalyticsRepository creates a new instance of analytics repository.
func NewAnalyticsRepository(db *sqlx.DB) analyticsdomain.UserStatsRepository {
	return &analyticsRepository{postgres.Base{DB: db}}
}

// GetUserStats returns aggregated user statistics for dashboard.
func (r *analyticsRepository) GetUserStats(ctx context.Context) (*analyticsdomain.UserStats, error) {
	query := `
		SELECT 
			COUNT(*) as total,
			COUNT(*) FILTER (WHERE is_active = true) as active,
			COUNT(*) FILTER (WHERE is_active = false) as inactive,
			COUNT(*) FILTER (WHERE role IN ('admin', 'superuser')) as admins,
			COUNT(*) FILTER (WHERE created_at >= DATE_TRUNC('month', NOW())) as new_this_month
		FROM users 
		WHERE deleted_at IS NULL
	`

	var stats analyticsdomain.UserStats
	err := r.Q(ctx).QueryRowxContext(ctx, query).Scan(
		&stats.Total,
		&stats.Active,
		&stats.Inactive,
		&stats.Admins,
		&stats.NewThisMonth,
	)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}
