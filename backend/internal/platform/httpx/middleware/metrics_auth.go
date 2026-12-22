package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

// errMetricsUnauthorized is the answer to a missing or wrong metrics token.
var errMetricsUnauthorized = apperr.New(apperr.KindUnauthorized, "METRICS_TOKEN_INVALID", "valid metrics bearer token required")

// MetricsAuth guards the Prometheus endpoint with a static bearer token
// (Prometheus supports this natively via bearer_token in the scrape config).
// If no token is configured, access is denied — expose metrics consciously.
// Without a token the endpoint answers exactly like an unknown route, so its
// existence is not advertised.
func MetricsAuth(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token == "" {
			httpx.RespondError(c, apperr.ErrRouteNotFound)
			return
		}
		got := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			httpx.RespondError(c, errMetricsUnauthorized)
			return
		}
		c.Next()
	}
}
