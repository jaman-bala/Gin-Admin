// Package audit is the audit trail module: the request-recording middleware,
// its async writer and the admin read API.
package audit

import (
	"context"
	"time"

	audithandler "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/handler"
	auditrepository "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/repository"
	auditusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

// Module holds the audit handler, the async recorder and its middleware.
type Module struct {
	handler    *audithandler.AuditHandler
	recorder   *auditusecase.AsyncRecorder
	middleware gin.HandlerFunc
}

// New builds the module and starts the background recorder; call Close after
// the HTTP server has stopped.
func New(db *sqlx.DB) *Module {
	repo := auditrepository.NewAuditRepository(db)
	recorder := auditusecase.NewAsyncRecorder(repo, 4096, 256, time.Second)
	return &Module{
		handler:    audithandler.NewAuditHandler(auditusecase.NewUseCase(repo)),
		recorder:   recorder,
		middleware: audithandler.AuditMiddleware(recorder),
	}
}

// Middleware records every request it wraps in the audit log.
func (m *Module) Middleware() gin.HandlerFunc { return m.middleware }

// Close flushes buffered audit entries and stops the recorder.
func (m *Module) Close(ctx context.Context) error { return m.recorder.Close(ctx) }

// RegisterRoutes mounts GET /audit (auth, admin, audit — in that order).
func (m *Module) RegisterRoutes(api *gin.RouterGroup, g httpx.Guards) {
	auditGroup := api.Group("/audit")
	auditGroup.Use(g.Auth, g.Admin, g.Audit)
	{
		auditGroup.GET("", m.handler.GetAllLogs)
	}
}
