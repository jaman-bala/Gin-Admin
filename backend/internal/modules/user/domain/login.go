package domain

import (
	"net/mail"
	"regexp"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/phone"
)

// LoginKind says which identifier a login string is.
type LoginKind string

const (
	LoginEmail LoginKind = "email"
	LoginPhone LoginKind = "phone"
)

// maxEmailLen is the practical limit of an address (RFC 5321 path length)
// and the width of users.email.
const maxEmailLen = 254

// e164 is the stored phone form after phone.Normalize: "+", a non-zero
// country digit, 7..15 digits in total.
var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

// NormalizeEmail returns the single form emails are stored and compared in.
// Lower-casing the whole address (local part included) is a deliberate
// simplification: practically no provider treats the local part as
// case-sensitive, and one canonical form is what keeps the unique index and
// the login lookup consistent.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ValidEmail reports whether a normalized email is acceptable as a login
// identifier. The check is conservative on purpose: net/mail accepts forms
// such as `Bob <b@x.y>` or quoted local parts, which are not identifiers a
// user types to log in, so the parsed address must equal the input exactly.
// Every stored email passes it, so every stored email can be used to log in.
func ValidEmail(normalized string) bool {
	if normalized == "" || len(normalized) > maxEmailLen {
		return false
	}
	// ASCII only: Go's ToLower and PostgreSQL's lower() can disagree on
	// non-ASCII letters (it depends on the database locale), and a mismatch
	// would break the ck_users_email_lower check with a 500. Internationalized
	// addresses are rare enough to leave out of a login identifier.
	for i := 0; i < len(normalized); i++ {
		if normalized[i] >= 0x80 {
			return false
		}
	}
	addr, err := mail.ParseAddress(normalized)
	return err == nil && addr.Address == normalized
}

// ValidPhone reports whether a normalized phone (phone.Normalize) is in
// E.164 form. It runs on the normalized value, so the "+" is required here
// (the validator's e164 tag makes it optional since v10.30).
func ValidPhone(normalized string) bool {
	return e164.MatchString(normalized)
}

// ParseLogin classifies the login field and returns the normalized value.
// Input containing "@" is an email (ValidEmail), anything else a phone
// (ValidPhone).
//
// The error is a validation error on "login" and reveals nothing about
// accounts: it depends only on the syntax of the input.
func ParseLogin(raw string) (LoginKind, string, error) {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "@") {
		email := NormalizeEmail(s)
		if !ValidEmail(email) {
			return "", "", errInvalidLogin()
		}
		return LoginEmail, email, nil
	}

	number := phone.Normalize(s)
	if !ValidPhone(number) {
		return "", "", errInvalidLogin()
	}
	return LoginPhone, number, nil
}

func errInvalidLogin() error {
	return apperr.Validation(apperr.FieldError{
		Field:   "login",
		Code:    "invalid",
		Message: "must be an email address or a phone number in E.164 format",
	})
}
