// Package app is the composition root of the HTTP API: it builds the Gin
// engine, the global middleware, the platform clients and every feature
// module, and mounts the modules' routes.
package app

import (
	"context"
	"io"
	"log/slog"
	netpprof "net/http/pprof"
	"runtime/debug"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/analytics"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/file"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/user"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/config"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx/middleware"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/redis"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/seaweedfs"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	scalar "github.com/MarceloPetrucio/go-scalar-api-reference"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/swaggo/swag"
)

// modules holds the built feature modules plus what app itself needs
// (health handler, guards, shutdown hook).
type modules struct {
	health    *HealthHandler
	auth      *auth.Module
	user      *user.Module
	audit     *audit.Module
	analytics *analytics.Module
	guards    httpx.Guards
}

// buildModules connects the platform clients and builds every module in
// dependency order (file -> user -> auth; audit and analytics stand alone).
// Panics on fatal infrastructure errors (Redis, SeaweedFS) — fail fast rather
// than serving requests against a broken dependency graph.
func buildModules(db *sqlx.DB, cfg *config.Config) *modules {
	redisCache, err := redis.NewCache(cfg)
	if err != nil {
		panic("failed to connect to Redis: " + err.Error())
	}

	storageEndpoint := cfg.SeaweedFS.Host
	if !strings.Contains(storageEndpoint, ":") {
		storageEndpoint += ":" + cfg.SeaweedFS.Port
	}
	storage, err := seaweedfs.NewStorage(
		storageEndpoint,
		cfg.SeaweedFS.AccessKey,
		cfg.SeaweedFS.SecretKey,
		cfg.SeaweedFS.SSL,
		cfg.SeaweedFS.PublicHost,
	)
	if err != nil {
		panic("failed to init SeaweedFS storage: " + err.Error())
	}

	fileMod := file.New(storage, cfg.SeaweedFS.Bucket)
	userMod := user.New(db, redisCache, fileMod.Service())
	authMod := auth.New(cfg.JWT, redisCache, userMod.Repository(), fileMod.Service())
	auditMod := audit.New(db)
	analyticsMod := analytics.New(db, redisCache)

	return &modules{
		health:    NewHealthHandler(PingerFunc(db.PingContext), redisCache, storage),
		auth:      authMod,
		user:      userMod,
		audit:     auditMod,
		analytics: analyticsMod,
		guards: httpx.Guards{
			Auth:  authMod.AuthMiddleware(),
			Audit: auditMod.Middleware(),
			Admin: authMod.AdminMiddleware(),
		},
	}
}

// newEngine creates the Gin engine with the API-wide error behaviour, so every
// response that is not produced by a handler still uses the error envelope:
// unknown route -> 404 ROUTE_NOT_FOUND, known route with another method ->
// 405 METHOD_NOT_ALLOWED, panic -> 500 INTERNAL_ERROR. RequestID runs first so
// all of these (and the access log) carry the request id. Kept free of
// infrastructure so it can be tested without Redis or a database.
func newEngine() *gin.Engine {
	server := gin.New()
	// Without this Gin answers a wrong method with 404, which hides that the
	// route exists and confuses clients.
	server.HandleMethodNotAllowed = true

	server.Use(middleware.RequestIDMiddleware())
	server.Use(gin.Logger())
	// The writer is discarded because recoverPanic logs through slog (JSON in
	// production) with the request id; Gin's own text dump would duplicate it.
	server.Use(gin.CustomRecoveryWithWriter(io.Discard, recoverPanic))

	server.NoRoute(func(c *gin.Context) { httpx.RespondError(c, apperr.ErrRouteNotFound) })
	server.NoMethod(func(c *gin.Context) { httpx.RespondError(c, apperr.ErrMethodNotAllowed) })
	return server
}

// recoverPanic logs a recovered handler panic and answers the generic
// INTERNAL_ERROR envelope: the panic value may contain anything (SQL, tokens),
// so it never reaches the client.
func recoverPanic(c *gin.Context, rec any) {
	slog.Error("panic recovered",
		"panic", rec,
		"path", c.Request.URL.Path,
		"method", c.Request.Method,
		"request_id", httpx.RequestID(c),
		"stack", string(debug.Stack()),
	)
	httpx.RespondError(c, apperr.ErrInternal)
}

// New initializes the Gin engine, wires all dependencies, and registers
// routes. The returned shutdown function flushes background workers (audit
// recorder) and must be called after the HTTP server has stopped.
func New(db *sqlx.DB, cfg *config.Config) (*gin.Engine, func(context.Context) error) {
	server := newEngine()

	// No reverse proxy in front of this service by default, so no X-Forwarded-*
	// header should be trusted — otherwise c.ClientIP() (used by the login
	// rate limiter and audit logging) can be spoofed by any client, trivially
	// defeating brute-force protection. Set TRUSTED_PROXIES to the real
	// proxy's IP/CIDR when one is actually in front of this service.
	if err := server.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		panic("invalid TRUSTED_PROXIES: " + err.Error())
	}

	server.Use(middleware.MetricsMiddleware())
	server.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.Server.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", middleware.RequestIDHeader},
		AllowCredentials: true,
	}))
	server.Use(middleware.BodySizeLimit(cfg.Server.MaxBodyBytes))

	// Registered after the global middleware above so /docs also goes through
	// RequestID/Metrics/CORS/BodySizeLimit — Gin snapshots a route's middleware
	// chain at registration time, so this must come after the server.Use calls.
	server.GET("/docs", func(c *gin.Context) {
		specJSON, err := swag.ReadDoc()
		if err != nil {
			c.String(500, "failed to read swagger spec: %s", err.Error())
			return
		}
		html, err := scalar.ApiReferenceHTML(&scalar.Options{
			SpecContent: specJSON,
			DarkMode:    true,
			Theme:       scalar.ThemeDeepSpace,
			PageTitle:   "AUTH SERVICE API",
		})
		if err != nil {
			c.String(500, err.Error())
			return
		}
		c.Header("Content-Type", "text/html")
		c.String(200, html)
	})

	server.GET("/metrics", middleware.MetricsAuth(cfg.Server.MetricsToken), gin.WrapH(promhttp.Handler()))

	mods := buildModules(db, cfg)
	server.GET("/health", mods.health.Check)
	registerRoutes(server, mods)

	return server, mods.audit.Close
}

// registerRoutes mounts every module's routes under /api/v1 plus the
// admin-only profiling endpoints. It has no infrastructure concerns — only
// Gin group/route wiring using pre-built modules and guards.
func registerRoutes(server *gin.Engine, mods *modules) {
	api := server.Group("/api/v1")

	mods.auth.RegisterRoutes(api, mods.guards)
	mods.user.RegisterRoutes(api, mods.guards)
	mods.analytics.RegisterRoutes(api, mods.guards)
	mods.audit.RegisterRoutes(api, mods.guards)

	// Runtime profiling (net/http/pprof), admin-only. Includes the
	// goroutineleak profile introduced in Go 1.27 for detecting
	// permanently blocked goroutines.
	debug := server.Group("/debug/pprof")
	debug.Use(mods.guards.Auth, mods.guards.Admin)
	{
		debug.GET("/", gin.WrapF(netpprof.Index))
		debug.GET("/cmdline", gin.WrapF(netpprof.Cmdline))
		debug.GET("/profile", gin.WrapF(netpprof.Profile))
		debug.GET("/symbol", gin.WrapF(netpprof.Symbol))
		debug.POST("/symbol", gin.WrapF(netpprof.Symbol))
		debug.GET("/trace", gin.WrapF(netpprof.Trace))
		for _, p := range []string{"allocs", "block", "goroutine", "goroutineleak", "heap", "mutex", "threadcreate"} {
			debug.GET("/"+p, gin.WrapH(netpprof.Handler(p)))
		}
	}
}
