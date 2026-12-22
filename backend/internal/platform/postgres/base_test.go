package postgres

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/lib/pq"
)

func TestOrderBy(t *testing.T) {
	columns := map[string]string{
		"created_at": "created_at",
		"last_name":  "last_name",
		"name":       "first_name", // API name differs from the column
	}
	const fallback, tie = "created_at DESC", "id DESC"

	tests := []struct {
		name string
		sort []paging.Sort
		want string
	}{
		{"no sort uses the default", nil, "created_at DESC, id DESC"},
		{"single ascending", []paging.Sort{{Field: "last_name"}}, "last_name ASC, id DESC"},
		{"multi field", []paging.Sort{{Field: "last_name"}, {Field: "created_at", Desc: true}}, "last_name ASC, created_at DESC, id DESC"},
		{"whitelist maps API name to column", []paging.Sort{{Field: "name", Desc: true}}, "first_name DESC, id DESC"},
		{"unknown field is skipped", []paging.Sort{{Field: "password"}, {Field: "last_name"}}, "last_name ASC, id DESC"},
		{"only unknown fields fall back", []paging.Sort{{Field: "password"}}, "created_at DESC, id DESC"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := OrderBy(tc.sort, columns, fallback, tie)
			if got != tc.want {
				t.Errorf("OrderBy = %q, want %q", got, tc.want)
			}
			if !strings.HasSuffix(got, tie) {
				t.Errorf("tie-breaker must always be last: %q", got)
			}
		})
	}
}

func TestOrderBy_InjectionNeverReachesSQL(t *testing.T) {
	columns := map[string]string{"created_at": "created_at"}
	for _, evil := range []string{"id; DROP TABLE users", "created_at; DROP TABLE users", "created_at DESC--", "1=1"} {
		got := OrderBy([]paging.Sort{{Field: evil}, {Field: evil, Desc: true}}, columns, "created_at DESC", "id DESC")
		if got != "created_at DESC, id DESC" {
			t.Errorf("OrderBy(%q) = %q", evil, got)
		}
		if strings.Contains(got, "DROP") || strings.Contains(got, ";") {
			t.Errorf("client input reached the SQL text: %q", got)
		}
	}
}

func TestViolatedConstraint(t *testing.T) {
	unique := &pq.Error{Code: "23505", Constraint: "ux_users_email_active"}
	check := &pq.Error{Code: "23514", Constraint: "ck_users_contact_present"}
	other := &pq.Error{Code: "23503", Constraint: "fk_audit_logs_user_id"}

	tests := []struct {
		name       string
		err        error
		wantUnique string
		wantUOK    bool
		wantCheck  string
		wantCOK    bool
	}{
		{"unique violation", unique, "ux_users_email_active", true, "", false},
		{"wrapped unique violation", fmt.Errorf("create user: %w", unique), "ux_users_email_active", true, "", false},
		{"check violation", check, "", false, "ck_users_contact_present", true},
		{"foreign key violation is neither", other, "", false, "", false},
		{"non-pq error", errors.New("boom"), "", false, "", false},
		{"nil", nil, "", false, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if c, ok := UniqueViolationConstraint(tc.err); c != tc.wantUnique || ok != tc.wantUOK {
				t.Errorf("UniqueViolationConstraint = %q, %v; want %q, %v", c, ok, tc.wantUnique, tc.wantUOK)
			}
			if got := IsUniqueViolation(tc.err); got != tc.wantUOK {
				t.Errorf("IsUniqueViolation = %v, want %v", got, tc.wantUOK)
			}
			if c, ok := CheckViolationConstraint(tc.err); c != tc.wantCheck || ok != tc.wantCOK {
				t.Errorf("CheckViolationConstraint = %q, %v; want %q, %v", c, ok, tc.wantCheck, tc.wantCOK)
			}
		})
	}
}
