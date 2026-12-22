package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Pinger is satisfied by any dependency that can report its own liveness.
type Pinger interface {
	Ping(ctx context.Context) error
}

// PingerFunc adapts a plain ping function (e.g. (*sqlx.DB).PingContext) to Pinger.
type PingerFunc func(ctx context.Context) error

// Ping calls f(ctx).
func (f PingerFunc) Ping(ctx context.Context) error { return f(ctx) }

// HealthHandler checks liveness of all infrastructure dependencies.
type HealthHandler struct {
	db      Pinger
	redis   Pinger
	storage Pinger
}

func NewHealthHandler(db, redis, storage Pinger) *HealthHandler {
	return &HealthHandler{db: db, redis: redis, storage: storage}
}

// Check godoc
// @Summary Health check
// @ID healthCheck
// @Tags health
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Failure 503 {object} map[string]interface{}
// @Router /health [get]
func (h *HealthHandler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	checks := make(map[string]string, 3)
	healthy := true

	check := func(name string, ping func() error) {
		if err := ping(); err != nil {
			// The endpoint is unauthenticated and raw driver errors leak
			// hostnames and ports, so clients only see a generic status;
			// the real error goes to the log.
			slog.Warn("health check failed", "dependency", name, "error", err)
			checks[name] = "unavailable"
			healthy = false
		} else {
			checks[name] = "ok"
		}
	}

	check("database", func() error { return h.db.Ping(ctx) })
	check("redis", func() error { return h.redis.Ping(ctx) })
	check("storage", func() error { return h.storage.Ping(ctx) })

	status := "ok"
	httpStatus := http.StatusOK
	if !healthy {
		status = "degraded"
		httpStatus = http.StatusServiceUnavailable
	}

	c.JSON(httpStatus, gin.H{"status": status, "checks": checks})
}
