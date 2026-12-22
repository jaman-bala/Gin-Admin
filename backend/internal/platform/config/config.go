// Package config handles the loading and validation of application configuration.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Server    ServerConfig
	Database  DatabaseConfig
	JWT       JWTConfig
	Redis     RedisConfig
	SeaweedFS SeaweedFSConfig
	Admin     AdminConfig
}

type ServerConfig struct {
	Port            string
	Production      bool // GIN_MODE=release
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
	RunMigrations   bool
	CORSOrigins     []string
	MetricsToken    string
	TrustedProxies  []string
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type JWTConfig struct {
	Secret        string
	Expiry        time.Duration
	RefreshExpiry time.Duration
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
}

// AdminConfig holds the optional credentials of the superuser seeded after
// migrations. Seeding needs the password and at least one of Email/Phone.
type AdminConfig struct {
	Email    string
	Phone    string
	Password string
}

// SeaweedFSConfig configures the SeaweedFS S3 gateway used for file storage.
type SeaweedFSConfig struct {
	Host       string // Host reachable from the backend (e.g. "seaweedfs" in Docker)
	PublicHost string // host:port visible to the browser, used for presigned URLs
	Bucket     string
	Port       string
	AccessKey  string
	SecretKey  string
	SSL        bool
}

func LoadConfig() (*Config, error) {
	// The single .env lives in the repo root, while `make run` executes from
	// backend/, so look in both places. godotenv never overrides variables
	// that are already set: real environment > ./.env > ../.env. Two separate
	// calls because one call with both files stops at the first missing one.
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")

	config := &Config{
		Server: ServerConfig{
			Port:        getEnv("SERVER_PORT", "8080"),
			Production:  os.Getenv("GIN_MODE") == "release",
			ReadTimeout: time.Second * time.Duration(getEnvAsInt("SERVER_READ_TIMEOUT", 60)),
			// WriteTimeout must stay above the pprof CPU-profile window
			// (/debug/pprof/profile?seconds=30 by default).
			WriteTimeout:    time.Second * time.Duration(getEnvAsInt("SERVER_WRITE_TIMEOUT", 60)),
			ShutdownTimeout: time.Second * time.Duration(getEnvAsInt("SERVER_SHUTDOWN_TIMEOUT", 30)),
			MaxBodyBytes:    int64(getEnvAsInt("SERVER_MAX_BODY_MB", 10)) << 20,
			RunMigrations:   getEnvAsBool("RUN_MIGRATIONS", false),
			CORSOrigins:     splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000,http://localhost:8085")),
			MetricsToken:    readSecret("METRICS_TOKEN", ""),
			TrustedProxies:  splitCSV(getEnv("TRUSTED_PROXIES", "")),
		},
		Database: DatabaseConfig{
			Host:            getEnv("DB_HOST", ""),
			Port:            getEnv("DB_PORT", "5432"),
			User:            getEnv("DB_USER", ""),
			Password:        readSecret("DB_PASSWORD", ""),
			Name:            getEnv("DB_NAME", ""),
			SSLMode:         getEnv("DB_SSLMODE", "disable"),
			MaxOpenConns:    getEnvAsInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvAsInt("DB_MAX_IDLE_CONNS", 25),
			ConnMaxLifetime: time.Hour * time.Duration(getEnvAsInt("DB_CONN_MAX_LIFETIME_HOURS", 1)),
		},
		JWT: JWTConfig{
			Secret: readSecret("SECRET_KEY", ""),
			// Access tokens are short-lived; clients refresh them via
			// /auth/refresh. JWT_EXPIRY_HOURS is kept for backward compat.
			Expiry:        jwtAccessExpiry(),
			RefreshExpiry: time.Hour * time.Duration(getEnvAsInt("JWT_REFRESH_EXPIRY_HOURS", 168)),
		},
		Redis: RedisConfig{
			Host:     getEnv("REDIS_HOST", ""),
			Port:     getEnv("REDIS_PORT", "6379"),
			Password: readSecret("REDIS_PASSWORD", ""),
			DB:       getEnvAsInt("REDIS_DB", 0),
		},
		SeaweedFS: SeaweedFSConfig{
			Host:       getEnv("SEAWEEDFS_HOST", ""),
			PublicHost: getEnv("SEAWEEDFS_PUBLIC_HOST", "localhost:8333"),
			Bucket:     getEnv("SEAWEEDFS_BUCKET_NAME", ""),
			Port:       getEnv("SEAWEEDFS_PORT", "8333"),
			AccessKey:  readSecret("SEAWEEDFS_ACCESS_KEY", ""),
			SecretKey:  readSecret("SEAWEEDFS_SECRET_KEY", ""),
			SSL:        getEnvAsBool("SEAWEEDFS_SSL", false),
		},
		Admin: AdminConfig{
			Email:    getEnv("ADMIN_DEFAULT_EMAIL", ""),
			Phone:    getEnv("ADMIN_DEFAULT_PHONE", ""),
			Password: readSecret("ADMIN_DEFAULT_PASSWORD", ""),
		},
	}

	if err := config.validate(); err != nil {
		return nil, err
	}

	return config, nil
}

func (c *Config) validate() error {
	if c.Database.Host == "" {
		return fmt.Errorf("DB_HOST is required")
	}
	if c.Database.User == "" {
		return fmt.Errorf("DB_USER is required")
	}
	if c.Database.Password == "" {
		return fmt.Errorf("DB_PASSWORD is required")
	}
	if c.Database.Name == "" {
		return fmt.Errorf("DB_NAME is required")
	}
	if c.JWT.Secret == "" {
		return fmt.Errorf("SECRET_KEY is required")
	}
	// HS256 signing keys shorter than 32 bytes are brute-forceable; fail
	// startup rather than serve tokens signed with a weak key.
	if len(c.JWT.Secret) < 32 {
		return fmt.Errorf("SECRET_KEY must be at least 32 characters")
	}
	if c.SeaweedFS.Host == "" {
		return fmt.Errorf("SEAWEEDFS_HOST is required")
	}
	if c.SeaweedFS.AccessKey == "" {
		return fmt.Errorf("SEAWEEDFS_ACCESS_KEY is required")
	}
	if c.SeaweedFS.SecretKey == "" {
		return fmt.Errorf("SEAWEEDFS_SECRET_KEY is required")
	}
	if c.Redis.Host == "" {
		return fmt.Errorf("REDIS_HOST is required")
	}
	return c.checkPlaceholders()
}

// placeholderPrefix marks the example values shipped in .env.example. They
// make local development work out of the box but are public, so a release
// build must never run with them.
const placeholderPrefix = "change-me"

func isPlaceholder(value string) bool {
	return len(value) >= len(placeholderPrefix) &&
		strings.EqualFold(value[:len(placeholderPrefix)], placeholderPrefix)
}

// checkPlaceholders rejects example secrets in production and warns about
// them otherwise. Only variable names are reported, never the values.
func (c *Config) checkPlaceholders() error {
	secrets := []struct {
		name  string
		value string
	}{
		{"SECRET_KEY", c.JWT.Secret},
		{"DB_PASSWORD", c.Database.Password},
		{"REDIS_PASSWORD", c.Redis.Password},
		{"SEAWEEDFS_SECRET_KEY", c.SeaweedFS.SecretKey},
		{"ADMIN_DEFAULT_PASSWORD", c.Admin.Password},
	}
	for _, s := range secrets {
		if !isPlaceholder(s.value) {
			continue
		}
		if c.Server.Production {
			return fmt.Errorf("%s still has a %s* placeholder value; set a real secret for GIN_MODE=release", s.name, placeholderPrefix)
		}
		slog.Warn("placeholder secret in use; acceptable for local development only", "variable", s.name)
	}
	return nil
}

// readSecret reads a sensitive value from a Docker secret file if available,
// then falls back to the environment variable, then to the default.
// Secret path: /run/secrets/<lowercase_key> (e.g. DB_PASSWORD → /run/secrets/db_password)
func readSecret(key, fallback string) string {
	secretPath := "/run/secrets/" + strings.ToLower(key)
	if data, err := os.ReadFile(secretPath); err == nil {
		return strings.TrimSpace(string(data))
	}
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

// jwtAccessExpiry prefers JWT_EXPIRY_MINUTES; falls back to the legacy
// JWT_EXPIRY_HOURS if set, then to 15 minutes.
func jwtAccessExpiry() time.Duration {
	if m := getEnvAsInt("JWT_EXPIRY_MINUTES", 0); m > 0 {
		return time.Minute * time.Duration(m)
	}
	if h := getEnvAsInt("JWT_EXPIRY_HOURS", 0); h > 0 {
		return time.Hour * time.Duration(h)
	}
	return 15 * time.Minute
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return fallback
}

func getEnvAsBool(key string, fallback bool) bool {
	if value, exists := os.LookupEnv(key); exists {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return fallback
}
