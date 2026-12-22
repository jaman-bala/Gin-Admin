package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// respond runs RespondError in a fresh context; requestID, when set, plays
// the RequestID middleware.
func respond(t *testing.T, err error, requestID string) (*httptest.ResponseRecorder, ErrorBody) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/x", nil)
	if requestID != "" {
		c.Set(CtxRequestID, requestID)
	}
	RespondError(c, err)
	if !c.IsAborted() {
		t.Error("RespondError must abort the chain")
	}
	var resp ErrorResponse
	if e := json.Unmarshal(w.Body.Bytes(), &resp); e != nil {
		t.Fatalf("body is not JSON: %v (%s)", e, w.Body.String())
	}
	return w, resp.Error
}

func TestRespondError_KindToStatus(t *testing.T) {
	tests := []struct {
		kind apperr.Kind
		want int
	}{
		{apperr.KindInvalid, http.StatusBadRequest},
		{apperr.KindUnauthorized, http.StatusUnauthorized},
		{apperr.KindForbidden, http.StatusForbidden},
		{apperr.KindNotFound, http.StatusNotFound},
		{apperr.KindConflict, http.StatusConflict},
		{apperr.KindTooLarge, http.StatusRequestEntityTooLarge},
		{apperr.KindMethodNotAllowed, http.StatusMethodNotAllowed},
		{apperr.KindTooManyRequests, http.StatusTooManyRequests},
		{apperr.KindInternal, http.StatusInternalServerError},
		{apperr.Kind(99), http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.kind), func(t *testing.T) {
			sentinel := apperr.New(tc.kind, "SOME_CODE", "some message")
			for name, err := range map[string]error{
				"bare":    sentinel,
				"wrapped": fmt.Errorf("layer: %w", sentinel),
			} {
				w, body := respond(t, err, "")
				if w.Code != tc.want {
					t.Errorf("%s: status = %d, want %d", name, w.Code, tc.want)
				}
				if body.Code != "SOME_CODE" || body.Message != "some message" {
					t.Errorf("%s: body = %+v (the wrapping text must not leak into the message)", name, body)
				}
			}
		})
	}
}

func TestRespondError_UnknownErrorIsGeneric500(t *testing.T) {
	const secret = `pq: password authentication failed for user "gin_admin" at 10.0.0.7`
	w, body := respond(t, errors.New(secret), "req-1")

	if w.Code != http.StatusInternalServerError || body.Code != "INTERNAL_ERROR" {
		t.Fatalf("status = %d body = %+v, want 500 INTERNAL_ERROR", w.Code, body)
	}
	for _, leak := range []string{"pq:", "gin_admin", "10.0.0.7"} {
		if strings.Contains(w.Body.String(), leak) {
			t.Errorf("500 response leaks %q: %s", leak, w.Body.String())
		}
	}
	if body.RequestID != "req-1" {
		t.Errorf("request_id = %q, want req-1", body.RequestID)
	}
}

func TestRespondError_EnvelopeFields(t *testing.T) {
	t.Run("request id and details are included", func(t *testing.T) {
		err := apperr.Validation(apperr.FieldError{Field: "phone", Code: "required", Message: "is required"})
		_, body := respond(t, err, "abc-123")
		if body.RequestID != "abc-123" {
			t.Errorf("request_id = %q", body.RequestID)
		}
		if len(body.Details) != 1 || body.Details[0].Field != "phone" {
			t.Errorf("details = %+v", body.Details)
		}
	})
	t.Run("empty details and request id are omitted", func(t *testing.T) {
		w, _ := respond(t, apperr.ErrInvalidID, "")
		var raw map[string]map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"details", "request_id"} {
			if _, ok := raw["error"][k]; ok {
				t.Errorf("%q must be omitted when empty: %s", k, w.Body.String())
			}
		}
	})
}

func TestUserID(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if _, ok := UserID(c); ok {
		t.Error("no id in context must report false")
	}
	c.Set(CtxUserID, "not-a-uuid-value")
	if _, ok := UserID(c); ok {
		t.Error("a value of the wrong type must report false")
	}
}
