package handler

import (
	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
	authusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	AuthorizationHeaderKey = "Authorization"
	BearerSchema           = "Bearer "
)

// AuthMiddleware validates the JWT token and sets user info in context.
// Tokens are accepted from the Authorization header only: cookie-based auth
// would require CSRF protection, which this template intentionally avoids.
func AuthMiddleware(authUseCase authusecase.UseCase) gin.HandlerFunc {
	return func(c *gin.Context) {
		var tokenString string
		authHeader := c.GetHeader(AuthorizationHeaderKey)
		if after, ok := strings.CutPrefix(authHeader, BearerSchema); ok {
			tokenString = after
		}

		if tokenString == "" {
			httpx.RespondError(c, authdomain.ErrTokenMissing)
			return
		}

		user, err := authUseCase.GetUserInfoFromToken(c.Request.Context(), tokenString)
		if err != nil {
			// Do not echo err.Error() to the client — it may contain
			// infrastructure details (Redis, parser internals).
			httpx.RespondError(c, authdomain.ErrTokenInvalid)
			return
		}

		c.Set(httpx.CtxUserID, user.ID)
		c.Set(httpx.CtxUser, user)
		c.Set(httpx.CtxRole, string(user.Role))

		c.Next()
	}
}
