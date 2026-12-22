package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appValidator "github.com/jaman-bala/Gin-Admin/backend/internal/platform/validator"

	"github.com/gin-gonic/gin"
)

func init() {
	// Same call main.go makes: `validate` tag, JSON field names, strong_password.
	appValidator.InitCustomValidators()
}

type bindDTO struct {
	FirstName string `json:"first_name" validate:"required"`
	Phone     string `json:"phone,omitempty" validate:"required,e164"`
	Password  string `json:"password" validate:"required,strong_password"`
	Role      string `json:"role" validate:"required,oneof=user admin superuser"`
	Age       int    `json:"age"`
}

const validBind = `{"first_name":"A","phone":"+996500500500","password":"Password123","role":"user"}`

// bind posts body through BindJSON behind a body limit of maxBytes (0 = none).
func bind(t *testing.T, body string, maxBytes int64) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	r := gin.New()
	ok := false
	r.POST("/x", func(c *gin.Context) {
		if maxBytes > 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		var dst bindDTO
		if ok = BindJSON(c, &dst); ok {
			c.Status(http.StatusOK)
		}
	})
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w, ok
}

func TestBindJSON(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		maxBytes   int64
		wantStatus int
		wantCode   string
		wantField  string // first detail field, "" = no details expected
		wantDetail string // first detail code
		wantMsgHas string
	}{
		{name: "valid body", body: validBind, wantStatus: http.StatusOK},
		{name: "unknown fields are accepted", body: `{"first_name":"A","phone":"+996500500500","password":"Password123","role":"user","extra":1}`, wantStatus: http.StatusOK},
		{name: "missing required field uses the JSON name", body: `{"phone":"+996500500500","password":"Password123","role":"user"}`,
			wantStatus: 400, wantCode: "VALIDATION_FAILED", wantField: "first_name", wantDetail: "required", wantMsgHas: "required"},
		{name: "json options are stripped from the name", body: `{"first_name":"A","phone":"x","password":"Password123","role":"user"}`,
			wantStatus: 400, wantCode: "VALIDATION_FAILED", wantField: "phone", wantDetail: "e164"},
		{name: "wrong enum lists allowed values", body: `{"first_name":"A","phone":"+996500500500","password":"Password123","role":"root"}`,
			wantStatus: 400, wantCode: "VALIDATION_FAILED", wantField: "role", wantDetail: "oneof", wantMsgHas: "user, admin, superuser"},
		{name: "weak password", body: `{"first_name":"A","phone":"+996500500500","password":"password","role":"user"}`,
			wantStatus: 400, wantCode: "VALIDATION_FAILED", wantField: "password", wantDetail: "strong_password", wantMsgHas: "upper-case"},
		{name: "wrong JSON type", body: `{"first_name":"A","phone":"+996500500500","password":"Password123","role":"user","age":"old"}`,
			wantStatus: 400, wantCode: "VALIDATION_FAILED", wantField: "age", wantDetail: "type", wantMsgHas: "expected number"},
		{name: "malformed JSON", body: `{"first_name": `, wantStatus: 400, wantCode: "INVALID_JSON"},
		{name: "not an object", body: `[1,2]`, wantStatus: 400, wantCode: "VALIDATION_FAILED", wantDetail: "type"},
		{name: "empty body", body: ``, wantStatus: 400, wantCode: "INVALID_JSON"},
		{name: "oversized body", body: `{"first_name":"` + strings.Repeat("a", 4096) + `"}`, maxBytes: 512,
			wantStatus: http.StatusRequestEntityTooLarge, wantCode: "REQUEST_TOO_LARGE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, ok := bind(t, tc.body, tc.maxBytes)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.wantStatus == http.StatusOK {
				if !ok {
					t.Error("BindJSON returned false for a valid body")
				}
				return
			}
			if ok {
				t.Error("BindJSON returned true for an invalid body")
			}
			var resp ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("not JSON: %s", w.Body.String())
			}
			b := resp.Error
			if b.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", b.Code, tc.wantCode)
			}
			if tc.wantDetail != "" {
				if len(b.Details) == 0 || b.Details[0].Code != tc.wantDetail || (tc.wantField != "" && b.Details[0].Field != tc.wantField) {
					t.Fatalf("details = %+v, want field %q code %q", b.Details, tc.wantField, tc.wantDetail)
				}
				if !strings.Contains(b.Details[0].Message, tc.wantMsgHas) {
					t.Errorf("message %q does not mention %q", b.Details[0].Message, tc.wantMsgHas)
				}
			}
			// Library texts (Go type names, "Key: 'bindDTO.FirstName' Error:...")
			// must never reach the client.
			for _, leak := range []string{"bindDTO", "Key:", "json:", "invalid character", "unexpected EOF"} {
				if strings.Contains(w.Body.String(), leak) {
					t.Errorf("response leaks library text %q: %s", leak, w.Body.String())
				}
			}
		})
	}
}

func TestBindJSON_ReportsEveryFailedField(t *testing.T) {
	w, _ := bind(t, `{"password":"weak","role":"root"}`, 0)
	var resp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range resp.Error.Details {
		got[d.Field] = d.Code
	}
	want := map[string]string{"first_name": "required", "phone": "required", "password": "strong_password", "role": "oneof"}
	for f, code := range want {
		if got[f] != code {
			t.Errorf("detail %q = %q, want %q (all: %v)", f, got[f], code, got)
		}
	}
}

// Pins a go-playground/validator behaviour the user update DTOs depend on:
// on a pointer field `omitempty` only skips nil. A non-nil pointer to ""
// is still checked by the following rules and rejected, so "" cannot mean
// "clear this field" through tags; such fields are validated in the use case.
func TestValidator_OmitemptyChecksPointerToEmpty(t *testing.T) {
	type dto struct {
		Phone *string `json:"phone" validate:"omitempty,e164"`
		Email *string `json:"email" validate:"omitempty,email"`
	}
	tests := []struct {
		body   string
		wantOK bool
	}{
		{`{}`, true},
		{`{"phone":null,"email":null}`, true},
		{`{"phone":"+996500500500","email":"a@b.cd"}`, true},
		{`{"phone":""}`, false},
		{`{"email":""}`, false},
	}
	for _, tc := range tests {
		r := gin.New()
		ok := false
		r.POST("/x", func(c *gin.Context) {
			var dst dto
			ok = BindJSON(c, &dst)
		})
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(httptest.NewRecorder(), req)
		if ok != tc.wantOK {
			t.Errorf("%s: bind ok = %v, want %v", tc.body, ok, tc.wantOK)
		}
	}
}
