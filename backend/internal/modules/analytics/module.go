// Package analytics is the reporting module: aggregated user statistics for
// the dashboard.
package analytics

import (
	analyticshandler "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/handler"
	analyticsrepository "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/repository"
	analyticsusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

// Module holds the analytics HTTP handler.
type Module struct {
	handler *analyticshandler.AnalyticsHandler
}

// New builds the module. cache may be nil (no stats caching).
func New(db *sqlx.DB, cache analyticsusecase.Cache) *Module {
	svc := analyticsusecase.NewUseCase(analyticsrepository.NewAnalyticsRepository(db), cache)
	return &Module{handler: analyticshandler.NewAnalyticsHandler(svc)}
}

// RegisterRoutes mounts GET /users/stats with the same chain as the user
// module's admin routes: auth, audit, admin.
func (m *Module) RegisterRoutes(api *gin.RouterGroup, g httpx.Guards) {
	stats := api.Group("/users")
	stats.Use(g.Auth, g.Audit, g.Admin)
	{
		stats.GET("/stats", m.handler.GetUserStats)
	}
}
