package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx/middleware"

	"github.com/gin-gonic/gin"
)

func testEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	e := newEngine()
	e.GET("/known", func(c *gin.Context) { c.Status(http.StatusOK) })
	e.GET("/boom", func(*gin.Context) { panic("pq: secret connection string host=10.0.0.7") })
	return e
}

func TestEngine_ErrorsUseTheEnvelope(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   string
	}{
		{"unknown route", http.MethodGet, "/nope", http.StatusNotFound, "ROUTE_NOT_FOUND"},
		{"known route, wrong method", http.MethodDelete, "/known", http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED"},
		{"panic", http.MethodGet, "/boom", http.StatusInternalServerError, "INTERNAL_ERROR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set(middleware.RequestIDHeader, "trace-42")
			testEngine().ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.wantStatus, w.Body.String())
			}
			var resp httpx.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("not JSON: %s", w.Body.String())
			}
			if resp.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", resp.Error.Code, tc.wantCode)
			}
			if resp.Error.RequestID != "trace-42" {
				t.Errorf("request_id = %q, want trace-42 (RequestID must run before everything else)", resp.Error.RequestID)
			}
			if strings.Contains(w.Body.String(), "10.0.0.7") {
				t.Errorf("panic value leaked: %s", w.Body.String())
			}
		})
	}
}

func TestEngine_KnownRouteStillWorks(t *testing.T) {
	w := httptest.NewRecorder()
	testEngine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/known", nil))
	if w.Code != http.StatusOK || w.Header().Get(middleware.RequestIDHeader) == "" {
		t.Fatalf("status = %d request id = %q", w.Code, w.Header().Get(middleware.RequestIDHeader))
	}
}
