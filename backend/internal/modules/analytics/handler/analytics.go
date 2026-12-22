package handler

import (
	analyticsusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
)

// AnalyticsHandler handles analytics and reporting HTTP requests.
type AnalyticsHandler struct {
	usecase analyticsusecase.UseCase
}

// NewAnalyticsHandler creates a new instance of AnalyticsHandler.
func NewAnalyticsHandler(usecase analyticsusecase.UseCase) *AnalyticsHandler {
	return &AnalyticsHandler{
		usecase: usecase,
	}
}

// GetUserStats godoc
// @Summary Get user statistics
// @ID getUserStats
// @Tags analytics
// @Security BearerAuth
// @Produce json
// @Success 200 {object} domain.UserStats
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES"
// @Router /api/v1/users/stats [get]
func (h *AnalyticsHandler) GetUserStats(c *gin.Context) {
	ctx := c.Request.Context()
	stats, err := h.usecase.GetUserStats(ctx)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}
