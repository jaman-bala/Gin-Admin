package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/gin-gonic/gin"
)

func ctxWithQuery(query string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/x?"+query, nil)
	return c
}

// detailsOf asserts err is a VALIDATION_FAILED error and returns its fields.
func detailsOf(t *testing.T, err error) []string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed {
		t.Fatalf("err = %v, want VALIDATION_FAILED", err)
	}
	fields := make([]string, 0, len(ae.Details))
	for _, d := range ae.Details {
		fields = append(fields, d.Field)
	}
	return fields
}

func TestParseListQuery(t *testing.T) {
	allowed := []string{"created_at", "last_name"}
	ok := []struct {
		name  string
		query string
		want  paging.Query
	}{
		{"defaults", "", paging.Query{Page: 1, Limit: 10}},
		{"empty values count as absent", "page=&limit=&sort=", paging.Query{Page: 1, Limit: 10}},
		{"explicit", "page=3&limit=100", paging.Query{Page: 3, Limit: 100}},
		{"multi-field sort", "sort=last_name,-created_at", paging.Query{Page: 1, Limit: 10, Sort: []paging.Sort{
			{Field: "last_name"}, {Field: "created_at", Desc: true}}}},
		{"spaces around sort fields", "sort=last_name,%20-created_at", paging.Query{Page: 1, Limit: 10, Sort: []paging.Sort{
			{Field: "last_name"}, {Field: "created_at", Desc: true}}}},
	}
	for _, tc := range ok {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseListQuery(ctxWithQuery(tc.query), allowed...)
			if err != nil {
				t.Fatal(err)
			}
			sameSort := len(got.Sort) == len(tc.want.Sort) && (len(got.Sort) == 0 || reflect.DeepEqual(got.Sort, tc.want.Sort))
			if got.Page != tc.want.Page || got.Limit != tc.want.Limit || !sameSort {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}

	bad := []struct {
		name   string
		query  string
		fields []string
	}{
		{"page not a number", "page=abc", []string{"page"}},
		{"page zero", "page=0", []string{"page"}},
		{"page negative", "page=-1", []string{"page"}},
		{"page overflow", "page=99999999999999999999", []string{"page"}},
		{"limit zero", "limit=0", []string{"limit"}},
		{"limit over max", "limit=101", []string{"limit"}},
		{"limit float", "limit=1.5", []string{"limit"}},
		{"unknown sort field", "sort=password", []string{"sort"}},
		{"sql in sort", "sort=id%3B%20DROP%20TABLE%20users", []string{"sort"}},
		{"empty sort element", "sort=last_name,,created_at", []string{"sort"}},
		{"bare minus", "sort=-", []string{"sort"}},
		{"too many sort fields", "sort=created_at,last_name,-created_at,-last_name", []string{"sort"}},
		{"all bad at once", "page=x&limit=500&sort=nope", []string{"page", "limit", "sort"}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseListQuery(ctxWithQuery(tc.query), allowed...)
			if got := detailsOf(t, err); !reflect.DeepEqual(got, tc.fields) {
				t.Errorf("detail fields = %v, want %v", got, tc.fields)
			}
		})
	}
}

func TestParseListQuery_SortMessageNamesAllowedFieldsNotInput(t *testing.T) {
	_, err := ParseListQuery(ctxWithQuery("sort=evil_input_value"), "created_at", "last_name")
	var ae *apperr.Error
	if !errors.As(err, &ae) || len(ae.Details) != 1 {
		t.Fatalf("err = %v", err)
	}
	msg := ae.Details[0].Message
	if !strings.Contains(msg, "created_at, last_name") || strings.Contains(msg, "evil_input_value") {
		t.Errorf("message = %q; must list allowed fields and not echo input", msg)
	}
}

func TestQueryBool(t *testing.T) {
	for query, want := range map[string]*bool{"": nil, "f=true": ptr(true), "f=false": ptr(false)} {
		got, err := QueryBool(ctxWithQuery(query), "f")
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("%q: got %v, want %v", query, got, want)
		}
	}
	for _, query := range []string{"f=maybe", "f=1", "f=0", "f=TRUE", "f=yes"} {
		_, err := QueryBool(ctxWithQuery(query), "f")
		if got := detailsOf(t, err); !reflect.DeepEqual(got, []string{"f"}) {
			t.Errorf("%q: detail fields = %v", query, got)
		}
	}
}

func TestQueryUUID(t *testing.T) {
	got, err := QueryUUID(ctxWithQuery(""), "entity_id")
	if err != nil || got != nil {
		t.Fatalf("absent: got %v, %v", got, err)
	}
	got, err = QueryUUID(ctxWithQuery("entity_id=0198f6c2-7b1e-7a2b-8c3d-1234567890ab"), "entity_id")
	if err != nil || got == nil || got.String() != "0198f6c2-7b1e-7a2b-8c3d-1234567890ab" {
		t.Fatalf("valid: got %v, %v", got, err)
	}
	for _, query := range []string{"entity_id=xyz", "entity_id=0198f6c2", "entity_id=0198f6c2-7b1e-7a2b-8c3d-1234567890abff"} {
		_, err := QueryUUID(ctxWithQuery(query), "entity_id")
		if got := detailsOf(t, err); !reflect.DeepEqual(got, []string{"entity_id"}) {
			t.Errorf("%q: detail fields = %v", query, got)
		}
	}
}

func ptr[T any](v T) *T { return &v }
