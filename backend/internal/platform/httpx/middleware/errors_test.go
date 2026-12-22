package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var resp httpx.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("not an error envelope: %s", w.Body.String())
	}
	return resp.Error.Code
}

func TestBodySizeLimit(t *testing.T) {
	r := gin.New()
	r.Use(BodySizeLimit(16))
	r.POST("/x", func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusTeapot) // the read must fail for a lying client
			return
		}
		c.Status(http.StatusOK)
	})

	t.Run("declared length over the cap is refused up front", func(t *testing.T) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(strings.Repeat("a", 17))))
		if w.Code != http.StatusRequestEntityTooLarge || errorCode(t, w) != "REQUEST_TOO_LARGE" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("undeclared length still fails the read", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(strings.Repeat("a", 17)))
		req.ContentLength = -1
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusTeapot {
			t.Fatalf("status = %d, want the handler's read to fail", w.Code)
		}
	})
	t.Run("small body passes", func(t *testing.T) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("ok")))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
	})
}

func TestMetricsAuth(t *testing.T) {
	send := func(token, header string) *httptest.ResponseRecorder {
		r := gin.New()
		r.GET("/metrics", MetricsAuth(token), func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := send("", "Bearer x"); w.Code != http.StatusNotFound || errorCode(t, w) != "ROUTE_NOT_FOUND" {
		t.Errorf("disabled: status = %d body = %s", w.Code, w.Body.String())
	}
	if w := send("s3cret", "Bearer wrong"); w.Code != http.StatusUnauthorized || errorCode(t, w) != "METRICS_TOKEN_INVALID" {
		t.Errorf("wrong token: status = %d body = %s", w.Code, w.Body.String())
	}
	if w := send("s3cret", "Bearer s3cret"); w.Code != http.StatusOK {
		t.Errorf("right token: status = %d", w.Code)
	}
}
