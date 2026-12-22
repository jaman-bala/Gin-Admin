package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
	authusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/usecase"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	appValidator "github.com/jaman-bala/Gin-Admin/backend/internal/platform/validator"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
	// Same call main.go makes: switches Gin's validator to the `validate` tag.
	// Without it the DTO rules below would silently not be enforced, so these
	// tests also guard the validator wiring across library upgrades.
	appValidator.InitCustomValidators()
}

// stubAuth implements authusecase.UseCase with per-method hooks.
type stubAuth struct {
	authusecase.UseCase
	login   func(authusecase.LoginRequestDTO) (*authusecase.LoginResponseDTO, error)
	refresh func(string) (*authusecase.TokenResponseDTO, error)
	logout  func(access, refresh string) error
	calls   int
}

func (s *stubAuth) Login(_ context.Context, req authusecase.LoginRequestDTO) (*authusecase.LoginResponseDTO, error) {
	s.calls++
	return s.login(req)
}
func (s *stubAuth) RefreshToken(_ context.Context, rt string) (*authusecase.TokenResponseDTO, error) {
	s.calls++
	return s.refresh(rt)
}
func (s *stubAuth) Logout(_ context.Context, a, r string) error {
	s.calls++
	return s.logout(a, r)
}

func newRouter(h *AuthHandler) *gin.Engine {
	r := gin.New()
	r.POST("/login", h.Login)
	r.POST("/refresh", h.Refresh)
	r.POST("/logout", h.Logout)
	return r
}

func post(r *gin.Engine, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func jsonField(t *testing.T, w *httptest.ResponseRecorder, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, w.Body.String())
	}
	s, _ := m[key].(string)
	return s
}

// envelope decodes an error response; it fails the test if the body is not
// the standard {"error": {...}} shape.
func envelope(t *testing.T, w *httptest.ResponseRecorder) httpx.ErrorBody {
	t.Helper()
	var resp httpx.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Error.Code == "" || resp.Error.Message == "" {
		t.Fatalf("not an error envelope (%v): %s", err, w.Body.String())
	}
	return resp.Error
}

func detailFields(b httpx.ErrorBody) map[string]string {
	out := map[string]string{}
	for _, d := range b.Details {
		out[d.Field] = d.Code
	}
	return out
}

// --- Login: request validation ------------------------------------------

func TestLogin_RejectsInvalidBodyBeforeCallingUseCase(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantCode   string
		wantFields map[string]string // JSON field -> detail code
	}{
		{"empty body", ``, "INVALID_JSON", nil},
		{"malformed json", `{"login": `, "INVALID_JSON", nil},
		{"empty object", `{}`, "VALIDATION_FAILED", map[string]string{"login": "required", "password": "required"}},
		{"missing password", `{"login":"+996500500500"}`, "VALIDATION_FAILED", map[string]string{"password": "required"}},
		{"missing login", `{"password":"Password123"}`, "VALIDATION_FAILED", map[string]string{"login": "required"}},
		// The pre-email body: "phone" is now an unknown field (ignored), so
		// the request lacks "login".
		{"old phone body", `{"phone":"+996500500500","password":"Password123"}`, "VALIDATION_FAILED", map[string]string{"login": "required"}},
		{"login too long", `{"login":"` + strings.Repeat("a", 250) + `@x.yz","password":"Password123"}`, "VALIDATION_FAILED", map[string]string{"login": "max"}},
		{"wrong field types", `{"login":123,"password":true}`, "VALIDATION_FAILED", map[string]string{"login": "type"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubAuth{}
			w := post(newRouter(NewAuthHandler(stub)), "/login", tc.body, nil)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", w.Code, w.Body.String())
			}
			if stub.calls != 0 {
				t.Error("use case must not be called with an invalid request")
			}
			body := envelope(t, w)
			if body.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tc.wantCode)
			}
			got := detailFields(body)
			for field, code := range tc.wantFields {
				if got[field] != code {
					t.Errorf("detail for %q = %q, want %q (details %+v)", field, got[field], code, body.Details)
				}
			}
			if len(tc.wantFields) == 0 && len(body.Details) != 0 {
				t.Errorf("unexpected details %+v", body.Details)
			}
		})
	}
}

// The handler forwards the login untouched: telling email from phone,
// checking the syntax and normalizing are the use case's job
// (domain.ParseLogin), so one rule set serves every caller.
func TestLogin_LoginIsForwardedRaw(t *testing.T) {
	for _, raw := range []string{"996 500-500 500", " Admin@Example.com ", "not-an-identifier"} {
		var got string
		stub := &stubAuth{login: func(req authusecase.LoginRequestDTO) (*authusecase.LoginResponseDTO, error) {
			got = req.Login
			return &authusecase.LoginResponseDTO{}, nil
		}}
		body, _ := json.Marshal(map[string]string{"login": raw, "password": "Password123"})
		w := post(newRouter(NewAuthHandler(stub)), "/login", string(body), nil)

		if w.Code != http.StatusOK || got != raw {
			t.Fatalf("status = %d login = %q; want 200 and %q forwarded", w.Code, got, raw)
		}
	}
}

// --- Login: error mapping ------------------------------------------------

func TestLogin_MapsUseCaseResults(t *testing.T) {
	const body = `{"login":"+996500500500","password":"Password123"}`

	t.Run("success", func(t *testing.T) {
		stub := &stubAuth{login: func(req authusecase.LoginRequestDTO) (*authusecase.LoginResponseDTO, error) {
			if req.Login != "+996500500500" || req.Password != "Password123" {
				t.Errorf("use case got %+v", req)
			}
			return &authusecase.LoginResponseDTO{AccessToken: "a", RefreshToken: "r"}, nil
		}}
		w := post(newRouter(NewAuthHandler(stub)), "/login", body, nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if jsonField(t, w, "access_token") != "a" || jsonField(t, w, "refresh_token") != "r" {
			t.Errorf("unexpected body %s", w.Body.String())
		}
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		if _, ok := m["message"]; ok {
			t.Errorf("login response must not carry a message field: %s", w.Body.String())
		}
	})

	tests := []struct {
		name     string
		err      error
		want     int
		wantCode string
	}{
		{"wrong credentials", authdomain.ErrInvalidCredentials, http.StatusUnauthorized, "INVALID_CREDENTIALS"},
		{"blocked", userdomain.ErrAccountBlocked, http.StatusForbidden, "ACCOUNT_BLOCKED"},
		{"throttled account", authdomain.ErrTooManyAttempts, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS"},
		{"malformed login", apperr.Validation(apperr.FieldError{Field: "login", Code: "invalid", Message: "x"}), http.StatusBadRequest, "VALIDATION_FAILED"},
		{"wrapped sentinel is still mapped", fmt.Errorf("login: %w", authdomain.ErrInvalidCredentials), http.StatusUnauthorized, "INVALID_CREDENTIALS"},
		{"unexpected error", errors.New("pq: connection reset"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubAuth{login: func(authusecase.LoginRequestDTO) (*authusecase.LoginResponseDTO, error) { return nil, tc.err }}
			w := post(newRouter(NewAuthHandler(stub)), "/login", body, nil)

			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if got := envelope(t, w).Code; got != tc.wantCode {
				t.Errorf("code = %q, want %q", got, tc.wantCode)
			}
		})
	}
}

// --- Refresh -------------------------------------------------------------

func TestRefresh(t *testing.T) {
	t.Run("malformed json", func(t *testing.T) {
		stub := &stubAuth{}
		w := post(newRouter(NewAuthHandler(stub)), "/refresh", `{`, nil)
		if w.Code != http.StatusBadRequest || stub.calls != 0 {
			t.Errorf("status = %d calls = %d, want 400 and 0", w.Code, stub.calls)
		}
		if got := envelope(t, w).Code; got != "INVALID_JSON" {
			t.Errorf("code = %q, want INVALID_JSON", got)
		}
	})
	t.Run("success forwards the token", func(t *testing.T) {
		stub := &stubAuth{refresh: func(rt string) (*authusecase.TokenResponseDTO, error) {
			if rt != "old-refresh" {
				t.Errorf("use case got %q", rt)
			}
			return &authusecase.TokenResponseDTO{AccessToken: "a2", RefreshToken: "r2"}, nil
		}}
		w := post(newRouter(NewAuthHandler(stub)), "/refresh", `{"refresh_token":"old-refresh"}`, nil)
		if w.Code != http.StatusOK || jsonField(t, w, "access_token") != "a2" {
			t.Errorf("status = %d body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("invalid token is 401", func(t *testing.T) {
		stub := &stubAuth{refresh: func(string) (*authusecase.TokenResponseDTO, error) { return nil, authdomain.ErrInvalidToken }}
		w := post(newRouter(NewAuthHandler(stub)), "/refresh", `{"refresh_token":"x"}`, nil)
		if w.Code != http.StatusUnauthorized || envelope(t, w).Code != "INVALID_TOKEN" {
			t.Errorf("status = %d body = %s, want 401 INVALID_TOKEN", w.Code, w.Body.String())
		}
	})
	t.Run("blocked user is 403", func(t *testing.T) {
		stub := &stubAuth{refresh: func(string) (*authusecase.TokenResponseDTO, error) { return nil, userdomain.ErrAccountBlocked }}
		w := post(newRouter(NewAuthHandler(stub)), "/refresh", `{"refresh_token":"x"}`, nil)
		if w.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", w.Code)
		}
	})
}

// --- Logout --------------------------------------------------------------

func TestLogout(t *testing.T) {
	t.Run("missing authorization header", func(t *testing.T) {
		stub := &stubAuth{}
		w := post(newRouter(NewAuthHandler(stub)), "/logout", ``, nil)
		if w.Code != http.StatusUnauthorized || stub.calls != 0 {
			t.Errorf("status = %d calls = %d, want 401 and 0", w.Code, stub.calls)
		}
		if got := envelope(t, w).Code; got != "AUTH_TOKEN_MISSING" {
			t.Errorf("code = %q, want AUTH_TOKEN_MISSING", got)
		}
	})
	t.Run("success with optional refresh token", func(t *testing.T) {
		stub := &stubAuth{logout: func(access, refresh string) error {
			if access != "acc" || refresh != "ref" {
				t.Errorf("use case got access=%q refresh=%q", access, refresh)
			}
			return nil
		}}
		w := post(newRouter(NewAuthHandler(stub)), "/logout", `{"refresh_token":"ref"}`,
			map[string]string{"Authorization": "Bearer acc"})
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Errorf("status = %d body = %q, want 204 and no body", w.Code, w.Body.String())
		}
	})
	t.Run("success without body", func(t *testing.T) {
		stub := &stubAuth{logout: func(access, refresh string) error {
			if access != "acc" || refresh != "" {
				t.Errorf("use case got access=%q refresh=%q", access, refresh)
			}
			return nil
		}}
		w := post(newRouter(NewAuthHandler(stub)), "/logout", ``, map[string]string{"Authorization": "Bearer acc"})
		if w.Code != http.StatusNoContent {
			t.Errorf("status = %d, want 204", w.Code)
		}
	})
	t.Run("invalid token is 401", func(t *testing.T) {
		stub := &stubAuth{logout: func(string, string) error { return authdomain.ErrInvalidToken }}
		w := post(newRouter(NewAuthHandler(stub)), "/logout", ``, map[string]string{"Authorization": "Bearer bad"})
		if w.Code != http.StatusUnauthorized || envelope(t, w).Code != "INVALID_TOKEN" {
			t.Errorf("status = %d body = %s, want 401 INVALID_TOKEN", w.Code, w.Body.String())
		}
	})
}
