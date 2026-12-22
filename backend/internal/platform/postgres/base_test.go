package postgres

import (
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"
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
