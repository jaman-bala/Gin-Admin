package handler

import (
	"fmt"
	"net/http"

	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

// Role levels come from the user domain so the middleware and the use-case
// authorization rules can never disagree. Higher level = more privileges.
const (
	RoleLevelNone      = userdomain.LevelNone
	RoleLevelUser      = userdomain.LevelUser
	RoleLevelAdmin     = userdomain.LevelAdmin
	RoleLevelSuperuser = userdomain.LevelSuperuser
)

func roleLevel(role string) int { return userdomain.Role(role).Level() }

// RequireRoleLevelMiddleware rejects requests whose role level is below minLevel.
func RequireRoleLevelMiddleware(minLevel int) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleValue, exists := c.Get(httpx.CtxRole)
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "User role not defined",
				"code":  "AUTH_ROLE_MISSING",
			})
			return
		}

		if roleLevel(fmt.Sprintf("%v", roleValue)) < minLevel {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":          "Insufficient permissions",
				"code":           "AUTH_INSUFFICIENT_PRIVILEGES",
				"required_level": minLevel,
				"user_role":      roleValue,
			})
			return
		}

		c.Next()
	}
}
