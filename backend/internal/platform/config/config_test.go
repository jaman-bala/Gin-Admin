package config

import (
	"strings"
	"testing"
)

// baseEnv sets every variable validate() looks at, so the result does not
// depend on a .env file on disk (godotenv never overrides variables that are
// already set, even to an empty string). Secrets are read from
// /run/secrets/* first, which does not exist on dev machines or in CI.
func baseEnv(t *testing.T, overrides map[string]string) {
	t.Helper()
	env := map[string]string{
		"GIN_MODE":               "debug",
		"DB_HOST":                "localhost",
		"DB_USER":                "ginadmin",
		"DB_PASSWORD":            "change-me-db-password",
		"DB_NAME":                "ginadmin",
		"SECRET_KEY":             "change-me-to-a-long-random-secret-at-least-32-chars",
		"REDIS_HOST":             "localhost",
		"REDIS_PASSWORD":         "change-me-redis-password",
		"SEAWEEDFS_HOST":         "localhost",
		"SEAWEEDFS_ACCESS_KEY":   "seaweedfs",
		"SEAWEEDFS_SECRET_KEY":   "change-me-seaweedfs-secret",
		"ADMIN_DEFAULT_PHONE":    "+996500500500",
		"ADMIN_DEFAULT_PASSWORD": "change-me-admin-password",
	}
	for k, v := range overrides {
		env[k] = v
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

func TestLoadConfig(t *testing.T) {
	realSecrets := map[string]string{
		"GIN_MODE":               "release",
		"DB_PASSWORD":            "9f1c2e7a5b3d4c6e8a0b1c2d3e4f5a6b",
		"SECRET_KEY":             "3a7d9c1e5b2f4a6c8e0d1b3f5a7c9e1d3b5f7a9c",
		"REDIS_PASSWORD":         "b6e4c2a0f8d6b4a2c0e8f6d4b2a0c8e6",
		"SEAWEEDFS_SECRET_KEY":   "d1f3b5a7c9e1d3f5b7a9c1e3d5f7b9a1",
		"ADMIN_DEFAULT_PASSWORD": "Xq7-unique-admin-password",
	}

	tests := []struct {
		name      string
		overrides map[string]string
		wantErr   string // empty = expect success
	}{
		{name: "dev with placeholders", overrides: nil},
		{name: "release rejects placeholders", overrides: map[string]string{"GIN_MODE": "release"}, wantErr: "SECRET_KEY"},
		{
			name:      "release rejects placeholder in upper case",
			overrides: mergeMaps(realSecrets, map[string]string{"REDIS_PASSWORD": "CHANGE-ME-redis"}),
			wantErr:   "REDIS_PASSWORD",
		},
		{name: "release with real secrets", overrides: realSecrets},
		{name: "short SECRET_KEY", overrides: map[string]string{"SECRET_KEY": "too-short"}, wantErr: "SECRET_KEY must be at least 32"},
		{name: "missing DB_HOST", overrides: map[string]string{"DB_HOST": ""}, wantErr: "DB_HOST is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseEnv(t, tt.overrides)

			cfg, err := LoadConfig()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if cfg.Server.Production != (tt.overrides["GIN_MODE"] == "release") {
					t.Errorf("Production = %v, want GIN_MODE-derived value", cfg.Server.Production)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not mention %q", err, tt.wantErr)
			}
			// The error names the variable but must never echo the value.
			if strings.Contains(err.Error(), "change-me-") {
				t.Errorf("error leaks the secret value: %q", err)
			}
		})
	}
}

func mergeMaps(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
