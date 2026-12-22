package handler

import (
	"fmt"

	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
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
			httpx.RespondError(c, authdomain.ErrRoleMissing)
			return
		}

		if roleLevel(fmt.Sprintf("%v", roleValue)) < minLevel {
			httpx.RespondError(c, authdomain.ErrInsufficientPrivileges)
			return
		}

		c.Next()
	}
}
