package domain

import "github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

// Errors of the user module. Codes are part of the API contract: clients
// branch on them, so never change an existing one.
var (
	ErrUserNotFound = apperr.New(apperr.KindNotFound, "USER_NOT_FOUND", "user not found")
	// ErrPhoneAlreadyExists is returned by Create and Patch when another live
	// account already uses the phone (unique index on live rows).
	ErrPhoneAlreadyExists = apperr.New(apperr.KindConflict, "USER_PHONE_TAKEN", "phone already exists")
	// ErrEmailAlreadyExists is the email counterpart of ErrPhoneAlreadyExists.
	ErrEmailAlreadyExists = apperr.New(apperr.KindConflict, "USER_EMAIL_TAKEN", "email already exists")
	// ErrForbiddenRole: acting on a user above the actor's level, or
	// assigning a role above it (see usecase/policy.go).
	ErrForbiddenRole     = apperr.New(apperr.KindForbidden, "INSUFFICIENT_ROLE", "insufficient privileges for this operation")
	ErrLastSuperuser     = apperr.New(apperr.KindConflict, "LAST_SUPERUSER", "cannot remove, deactivate or demote the last active superuser")
	ErrInvalidPatchField = apperr.New(apperr.KindInvalid, "INVALID_PATCH_FIELD", "invalid patch field")
	// ErrAccountBlocked describes a user state (is_active = false); the auth
	// module returns it on login and refresh.
	ErrAccountBlocked = apperr.New(apperr.KindForbidden, "ACCOUNT_BLOCKED", "account blocked")
)

// ContactRequiredError is returned when a user would end up with neither an
// email nor a phone, i.e. with nothing to log in with. The use cases check it
// first; the repository maps the database CHECK (ck_users_contact_present) to
// the same error as a last line of defence. A fresh value per call, like
// every validation error.
func ContactRequiredError() error {
	const msg = "email or phone is required"
	return apperr.Validation(
		apperr.FieldError{Field: "email", Code: "required", Message: msg},
		apperr.FieldError{Field: "phone", Code: "required", Message: msg},
	)
}
