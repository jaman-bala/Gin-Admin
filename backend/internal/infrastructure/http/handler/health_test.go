package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func okPing(context.Context) error { return nil }

func TestHealthCheck(t *testing.T) {
	const leak = "dial tcp 10.0.0.7:5432: connect: connection refused"
	failPing := func(context.Context) error { return errors.New(leak) }

	tests := []struct {
		name       string
		db         PingerFunc
		wantStatus int
		wantBody   string
		wantChecks map[string]string
	}{
		{
			name:       "all dependencies up",
			db:         okPing,
			wantStatus: http.StatusOK,
			wantBody:   "ok",
			wantChecks: map[string]string{"database": "ok", "redis": "ok", "storage": "ok"},
		},
		{
			name:       "database down",
			db:         failPing,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "degraded",
			wantChecks: map[string]string{"database": "unavailable", "redis": "ok", "storage": "ok"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHealthHandler(tt.db, PingerFunc(okPing), PingerFunc(okPing))
			r := gin.New()
			r.GET("/health", h.Check)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if strings.Contains(w.Body.String(), "10.0.0.7") || strings.Contains(w.Body.String(), "refused") {
				t.Fatalf("response leaks the dependency error: %s", w.Body.String())
			}

			var body struct {
				Status string            `json:"status"`
				Checks map[string]string `json:"checks"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Status != tt.wantBody {
				t.Errorf("status field = %q, want %q", body.Status, tt.wantBody)
			}
			for dep, want := range tt.wantChecks {
				if body.Checks[dep] != want {
					t.Errorf("checks[%s] = %q, want %q", dep, body.Checks[dep], want)
				}
			}
		})
	}
}
