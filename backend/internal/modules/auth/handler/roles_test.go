package handler

import (
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRoleLevel(t *testing.T) {
	tests := []struct {
		role string
		want int
	}{
		{"superuser", RoleLevelSuperuser},
		{"admin", RoleLevelAdmin},
		{"user", RoleLevelUser},
		{"", RoleLevelNone},
		{"root", RoleLevelNone},
		{"Admin", RoleLevelNone}, // roles are case-sensitive; no accidental privilege via casing
		{"admin ", RoleLevelNone},
	}
	for _, tc := range tests {
		if got := roleLevel(tc.role); got != tc.want {
			t.Errorf("roleLevel(%q) = %d, want %d", tc.role, got, tc.want)
		}
	}
	if RoleLevelUser >= RoleLevelAdmin || RoleLevelAdmin >= RoleLevelSuperuser {
		t.Error("role levels must be strictly ordered user < admin < superuser")
	}
}

func TestRequireRoleLevel_MissingRoleInContext(t *testing.T) {
	// No AuthMiddleware in front: the role key was never set.
	w, reached, _ := do(t, "", RequireRoleLevelMiddleware(RoleLevelUser))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if *reached {
		t.Error("handler must not run when the role is missing")
	}
	if got := envelope(t, w).Code; got != "AUTH_ROLE_MISSING" {
		t.Errorf("code = %q, want AUTH_ROLE_MISSING", got)
	}
}

func TestRequireRoleLevel_ForbiddenBody(t *testing.T) {
	r := gin.New()
	r.GET("/x",
		func(c *gin.Context) { c.Set("role", "user") },
		RequireRoleLevelMiddleware(RoleLevelAdmin),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	body := envelope(t, w)
	if body.Code != "AUTH_INSUFFICIENT_PRIVILEGES" {
		t.Errorf("code = %q, want AUTH_INSUFFICIENT_PRIVILEGES", body.Code)
	}
	// The old body echoed required_level and user_role; the envelope keeps
	// the role hierarchy out of responses.
	if strings.Contains(w.Body.String(), "required_level") || strings.Contains(w.Body.String(), "user_role") {
		t.Errorf("body leaks role details: %s", w.Body.String())
	}
}

// The router passes these constants to RequireRoleLevelMiddleware, while the
// use cases authorize with domain Role.Level(). They must be the same numbers.
func TestRoleLevelConstantsMatchDomain(t *testing.T) {
	pairs := []struct{ mw, domain int }{
		{RoleLevelNone, userdomain.LevelNone},
		{RoleLevelUser, userdomain.LevelUser},
		{RoleLevelAdmin, userdomain.LevelAdmin},
		{RoleLevelSuperuser, userdomain.LevelSuperuser},
	}
	for _, p := range pairs {
		if p.mw != p.domain {
			t.Errorf("middleware level %d != domain level %d", p.mw, p.domain)
		}
	}
}
