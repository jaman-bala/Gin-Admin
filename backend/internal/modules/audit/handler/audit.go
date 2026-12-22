package handler

import (
	auditusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// auditSortFields are the API fields GET /audit accepts in ?sort=.
var auditSortFields = []string{"created_at"}

// AuditHandler handles audit log HTTP requests.
type AuditHandler struct {
	usecase auditusecase.UseCase
}

// NewAuditHandler creates a new instance of AuditHandler.
func NewAuditHandler(usecase auditusecase.UseCase) *AuditHandler {
	return &AuditHandler{
		usecase: usecase,
	}
}

// GetAllLogs godoc
// @Summary List audit log entries (paginated)
// @ID getAuditLogs
// @Tags audit
// @Security BearerAuth
// @Produce json
// @Param page query int false "Page number (>= 1)" default(1) minimum(1)
// @Param limit query int false "Items per page (1..100)" default(10) minimum(1) maximum(100)
// @Param sort query string false "Allowed: created_at, '-' prefix = descending. Default: -created_at" example(-created_at)
// @Param entity_id query string false "Filter by entity ID" format(uuid)
// @Success 200 {object} usecase.AuditLogListResponse
// @Failure 400 {object} httpx.ErrorResponse "VALIDATION_FAILED (bad page, limit, sort or entity_id)"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES"
// @Router /api/v1/audit [get]
func (h *AuditHandler) GetAllLogs(c *gin.Context) {
	q, err := httpx.ParseListQuery(c, auditSortFields...)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	entityID, err := httpx.QueryUUID(c, "entity_id")
	if err != nil {
		httpx.RespondError(c, err)
		return
	}

	result, err := h.usecase.GetAll(c.Request.Context(), q, entityID)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
