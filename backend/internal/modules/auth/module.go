// Package auth is the authentication module: login/logout/refresh, JWT
// issuing and revocation, the bearer-token and role guards and the login
// rate limits.
package auth

import (
	authhandler "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/handler"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/token"
	authusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/usecase"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/config"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/jwt"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/redis"

	"github.com/gin-gonic/gin"
)

// Store is what the module needs from the cache: the token blacklist and the
// login attempt counters (per IP in the middleware, per account in the use
// case — same Increment/Release contract).
type Store interface {
	token.Repository
	authhandler.RateLimiter
}

// The Redis cache is the store app wires in; checked here so the platform
// package does not have to import this module.
var _ Store = (*redis.Cache)(nil)

// Module holds the auth handler and the guards built on the auth use case.
type Module struct {
	handler        *authhandler.AuthHandler
	authMid        gin.HandlerFunc
	adminMid       gin.HandlerFunc
	loginRateLimit gin.HandlerFunc
}

// New builds the module. users is the user module's repository; photos turns
// a stored photo key into a URL for the /auth/refresh response.
func New(cfg config.JWTConfig, store Store, users userdomain.Repository, photos authusecase.PhotoResolver) *Module {
	tokenSvc := token.NewUseCase(store, jwt.NewJWTService(cfg.Secret))
	authSvc := authusecase.NewUseCase(store, users, tokenSvc, photos, cfg.Expiry, cfg.RefreshExpiry)
	return &Module{
		handler:        authhandler.NewAuthHandler(authSvc),
		authMid:        authhandler.AuthMiddleware(authSvc),
		adminMid:       authhandler.RequireRoleLevelMiddleware(authhandler.RoleLevelAdmin),
		loginRateLimit: authhandler.LoginRateLimitMiddleware(store),
	}
}

// AuthMiddleware verifies the bearer token and stores the caller in the
// gin context (httpx.CtxUserID, CtxUser, CtxRole).
func (m *Module) AuthMiddleware() gin.HandlerFunc { return m.authMid }

// AdminMiddleware rejects callers below the admin role level. Must run after
// AuthMiddleware.
func (m *Module) AdminMiddleware() gin.HandlerFunc { return m.adminMid }

// RegisterRoutes mounts /auth/login, /auth/logout and /auth/refresh behind
// the audit middleware; login also gets the per-IP rate limit.
func (m *Module) RegisterRoutes(api *gin.RouterGroup, g httpx.Guards) {
	authGroup := api.Group("/auth")
	authGroup.Use(g.Audit)
	{
		authGroup.POST("/login", m.loginRateLimit, m.handler.Login)
		authGroup.POST("/logout", m.handler.Logout)
		authGroup.POST("/refresh", m.handler.Refresh)
	}
}
