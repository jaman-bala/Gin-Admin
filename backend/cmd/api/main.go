// Package main is the entry point for the server application.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jaman-bala/Gin-Admin/backend/internal/app"
	userrepository "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/repository"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/config"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/logger"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/validator"

	"github.com/jmoiron/sqlx"

	_ "github.com/jaman-bala/Gin-Admin/backend/docs"
)

// @title AUTH SERVICE API
// @version 1.0
// @description API for managing users and authentication in the Auth Service application.
// @host localhost:8080
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter: Bearer {your_jwt_token} (e.g., Bearer eyJhbGciOiJIUzI1NiIs...)
func main() {
	// Initialize logger
	isProd := os.Getenv("GIN_MODE") == "release"
	logger.InitLogger(isProd)

	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	// Connect to Database. Migrations run here only when RUN_MIGRATIONS=true
	// (single-instance/dev convenience); in multi-replica deployments run
	// cmd/migrate as a separate deploy step instead.
	db, err := postgres.InitDB(cfg)
	if err != nil {
		slog.Error("Error connecting to database", "error", err)
		os.Exit(1)
	}
	if cfg.Server.RunMigrations {
		if err := prepareDatabase(db, cfg); err != nil {
			_ = db.Close()
			slog.Error("Error preparing database (migrations or superuser seed)", "error", err)
			os.Exit(1)
		}
	}
	defer func() {
		slog.Info("Closing database connection")
		_ = db.Close()
	}()

	// Init custom validators
	validator.InitCustomValidators()

	// Setup HTTP routing
	router, stopWorkers := app.New(db, cfg)

	srv := &http.Server{
		Addr:              ":" + cfg.Server.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       120 * time.Second,
	}

	// Run server in a goroutine
	go func() {
		slog.Info("Server starting", "port", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Server listen error", "error", err)
		}
	}()

	// Wait for interrupt signal to gracefully shut down the server
	quit := make(chan os.Signal, 1)
	// kill (no param) default send syscall.SIGTERM
	// kill -2 is syscall.SIGINT
	// kill -9 is syscall.SIGKILL but can't be caught, so don't need add it
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("Shutting down server gracefully...")

	// Give in-flight requests time to finish before forcing the shutdown.
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("Server forced to shutdown", "error", err)
	}

	// Flush background workers (audit recorder) after the server stopped
	// accepting requests.
	if err := stopWorkers(ctx); err != nil {
		slog.Error("Failed to flush background workers", "error", err)
	}

	slog.Info("Server exiting")
}

// startupTimeout bounds the migrate + seed step at startup. Generous because a
// replica may wait on the advisory lock while another one migrates.
const startupTimeout = 2 * time.Minute

// prepareDatabase applies pending migrations and seeds the initial superuser.
func prepareDatabase(db *sqlx.DB, cfg *config.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	if err := postgres.Migrate(ctx, db, "migrations"); err != nil {
		return err
	}
	return userrepository.SeedSuperuser(ctx, db, cfg.Admin.Email, cfg.Admin.Phone, cfg.Admin.Password)
}
