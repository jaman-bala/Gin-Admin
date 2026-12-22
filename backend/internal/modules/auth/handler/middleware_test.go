package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/usecase"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"

	"github.com/gin-gonic/gin"
	"uuid"
)

func init() { gin.SetMode(gin.TestMode) }

// stubTokenAuth implements authusecase.UseCase; only GetUserInfoFromToken is exercised.
type stubTokenAuth struct {
	authusecase.UseCase
	user      *userdomain.User
	err       error
	gotToken  string
	callCount int
}

func (s *stubTokenAuth) GetUserInfoFromToken(_ context.Context, token string) (*userdomain.User, error) {
	s.callCount++
	s.gotToken = token
	return s.user, s.err
}

// do runs one request through the given middlewares and a terminal handler
// that records whether it was reached and what the middleware put in context.
func do(t *testing.T, header string, mws ...gin.HandlerFunc) (*httptest.ResponseRecorder, *bool, *gin.Context) {
	t.Helper()
	reached := false
	var ctxSeen *gin.Context

	r := gin.New()
	r.GET("/x", append(mws, func(c *gin.Context) {
		reached = true
		ctxSeen = c
		c.Status(http.StatusOK)
	})...)

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w, &reached, ctxSeen
}

func TestAuthMiddleware_RejectsMissingOrMalformedHeader(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{"no header", ""},
		{"empty bearer", "Bearer "},
		{"basic scheme", "Basic dXNlcjpwYXNz"},
		{"lowercase bearer", "bearer abc"},
		{"bare token without scheme", "abc.def.ghi"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubTokenAuth{}
			w, reached, _ := do(t, tc.header, AuthMiddleware(stub))

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", w.Code)
			}
			if *reached {
				t.Error("handler must not run without a valid token")
			}
			if stub.callCount != 0 {
				t.Error("use case must not be consulted for a header that carries no token")
			}
			if got := envelope(t, w).Code; got != "AUTH_TOKEN_MISSING" {
				t.Errorf("code = %q, want AUTH_TOKEN_MISSING", got)
			}
		})
	}
}

func TestAuthMiddleware_InvalidTokenDoesNotLeakInternals(t *testing.T) {
	stub := &stubTokenAuth{err: errors.New("redis: dial tcp 10.0.0.5:6379: connection refused")}
	w, reached, _ := do(t, "Bearer some.jwt.token", AuthMiddleware(stub))

	if w.Code != http.StatusUnauthorized || *reached {
		t.Fatalf("status = %d reached = %v, want 401 and not reached", w.Code, *reached)
	}
	body := w.Body.String()
	if got := envelope(t, w).Code; got != "AUTH_TOKEN_INVALID" {
		t.Errorf("code = %q, want AUTH_TOKEN_INVALID", got)
	}
	for _, leak := range []string{"redis", "10.0.0.5", "connection refused"} {
		if strings.Contains(body, leak) {
			t.Errorf("response leaks internal detail %q: %s", leak, body)
		}
	}
	if stub.gotToken != "some.jwt.token" {
		t.Errorf("token passed to use case = %q, want the bearer value without the prefix", stub.gotToken)
	}
}

func TestAuthMiddleware_ValidTokenPopulatesContext(t *testing.T) {
	u := &userdomain.User{ID: uuid.NewV7(), Role: userdomain.RoleAdmin, IsActive: true}
	w, reached, c := do(t, "Bearer good", AuthMiddleware(&stubTokenAuth{user: u}))

	if w.Code != http.StatusOK || !*reached {
		t.Fatalf("status = %d reached = %v, want 200 and reached", w.Code, *reached)
	}
	if got, _ := c.Get("id"); got != u.ID {
		t.Errorf("ctx id = %v, want %v", got, u.ID)
	}
	if got, _ := c.Get("role"); got != "admin" {
		t.Errorf("ctx role = %v, want admin", got)
	}
	if got, _ := c.Get("user"); got != u {
		t.Errorf("ctx user = %v, want %v", got, u)
	}
}

// TestAuthThenRole_Chain checks the real wiring used by the router:
// AuthMiddleware feeds RequireRoleLevelMiddleware through the "role" context key.
func TestAuthThenRole_Chain(t *testing.T) {
	tests := []struct {
		name     string
		role     userdomain.Role
		minLevel int
		want     int
	}{
		{"user on user route", userdomain.RoleUser, RoleLevelUser, http.StatusOK},
		{"user on admin route", userdomain.RoleUser, RoleLevelAdmin, http.StatusForbidden},
		{"admin on admin route", userdomain.RoleAdmin, RoleLevelAdmin, http.StatusOK},
		{"admin on superuser route", userdomain.RoleAdmin, RoleLevelSuperuser, http.StatusForbidden},
		{"superuser on admin route", userdomain.RoleSuperuser, RoleLevelAdmin, http.StatusOK},
		{"token with unknown role on user route", userdomain.Role("root"), RoleLevelUser, http.StatusForbidden},
		{"token with empty role on user route", userdomain.Role(""), RoleLevelUser, http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubTokenAuth{user: &userdomain.User{ID: uuid.NewV7(), Role: tc.role, IsActive: true}}
			w, reached, _ := do(t, "Bearer t", AuthMiddleware(stub), RequireRoleLevelMiddleware(tc.minLevel))

			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.want, w.Body.String())
			}
			if tc.want == http.StatusForbidden {
				if got := envelope(t, w).Code; got != "AUTH_INSUFFICIENT_PRIVILEGES" {
					t.Errorf("code = %q, want AUTH_INSUFFICIENT_PRIVILEGES", got)
				}
			}
			if *reached != (tc.want == http.StatusOK) {
				t.Errorf("handler reached = %v, want %v", *reached, tc.want == http.StatusOK)
			}
		})
	}
}
