package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
)

func TestParseLogin(t *testing.T) {
	// 64-char local part + "@" + domain = exactly 254 / 255 characters.
	email254 := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 185) + ".com"
	email255 := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 186) + ".com"
	if len(email254) != 254 || len(email255) != 255 {
		t.Fatalf("test data lengths %d/%d", len(email254), len(email255))
	}

	tests := []struct {
		name      string
		raw       string
		wantKind  LoginKind
		wantValue string
		wantErr   bool
	}{
		{"email", "user@example.com", LoginEmail, "user@example.com", false},
		{"mixed-case email is lower-cased", "Admin@Example.COM", LoginEmail, "admin@example.com", false},
		{"spaces around an email are trimmed", "  user@example.com\t", LoginEmail, "user@example.com", false},
		{"254-char email is accepted", email254, LoginEmail, email254, false},
		{"255-char email is rejected", email255, "", "", true},
		{"display-name form is rejected", "Bob <b@x.y>", "", "", true},
		{"angle-bracket form is rejected", "<b@x.y>", "", "", true},
		{"quoted local part is rejected", `"a b"@x.y`, "", "", true},
		{"missing domain is rejected", "a@", "", "", true},
		{"missing local part is rejected", "@example.com", "", "", true},
		{"two at signs are rejected", "a@b@c.d", "", "", true},
		{"space inside an email is rejected", "a b@x.y", "", "", true},

		{"e164 phone", "+996500500500", LoginPhone, "+996500500500", false},
		{"phone with spaces and dashes", "+996 500-500 500", LoginPhone, "+996500500500", false},
		{"phone without plus", "996500500500", LoginPhone, "+996500500500", false},
		{"phone with spaces around", "  996 500 500 500 ", LoginPhone, "+996500500500", false},
		{"shortest phone (7 digits)", "+1234567", LoginPhone, "+1234567", false},
		{"longest phone (15 digits)", "+123456789012345", LoginPhone, "+123456789012345", false},
		{"too short phone", "+123456", "", "", true},
		{"too long phone", "+1234567890123456", "", "", true},
		{"country code cannot start with 0", "+0996500500", "", "", true},
		{"letters are rejected", "not-an-identifier", "", "", true},
		{"digits with letters are rejected", "+99650050050a", "", "", true},
		{"empty", "", "", "", true},
		{"blank", "   ", "", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			kind, value, err := ParseLogin(tc.raw)
			if tc.wantErr {
				var ae *apperr.Error
				if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed || ae.Kind != apperr.KindInvalid {
					t.Fatalf("err = %v, want VALIDATION_FAILED", err)
				}
				if len(ae.Details) != 1 || ae.Details[0].Field != "login" || ae.Details[0].Code != "invalid" {
					t.Errorf("details = %+v, want one login/invalid detail", ae.Details)
				}
				if kind != "" || value != "" {
					t.Errorf("got %q %q alongside an error", kind, value)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error %v", err)
			}
			if kind != tc.wantKind || value != tc.wantValue {
				t.Errorf("ParseLogin(%q) = %q, %q; want %q, %q", tc.raw, kind, value, tc.wantKind, tc.wantValue)
			}
		})
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail("  Admin@Example.COM "); got != "admin@example.com" {
		t.Errorf("NormalizeEmail = %q", got)
	}
	if got := NormalizeEmail(""); got != "" {
		t.Errorf("NormalizeEmail(\"\") = %q, want empty (not set)", got)
	}
}
