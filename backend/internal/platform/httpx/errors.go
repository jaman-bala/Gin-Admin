// Package httpx holds the HTTP helpers shared by every module's handlers:
// error mapping, pagination, gin context keys and the route guard set.
package httpx

import (
	"errors"
	"log/slog"
	"net/http"

	appErrors "github.com/jaman-bala/Gin-Admin/backend/pkg/errors"

	"github.com/gin-gonic/gin"
)

// RespondError maps a domain error to the appropriate HTTP status and aborts the chain.
func RespondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, appErrors.ErrUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrConflict),
		errors.Is(err, appErrors.ErrLastSuperuser),
		errors.Is(err, appErrors.ErrPhoneAlreadyExists),
		errors.Is(err, appErrors.ErrStaleWrite):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrInvalidCredentials),
		errors.Is(err, appErrors.ErrInvalidToken):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrAccountBlocked),
		errors.Is(err, appErrors.ErrForbiddenRole):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrTooManyAttempts):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
	case errors.Is(err, appErrors.ErrInvalidUUID),
		errors.Is(err, appErrors.ErrInvalidPatchField):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		slog.Error("unhandled use case error", "error", err, "path", c.Request.URL.Path, "method", c.Request.Method)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
