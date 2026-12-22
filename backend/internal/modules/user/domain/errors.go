package domain

import "github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

// Errors of the user module. Codes are part of the API contract: clients
// branch on them, so never change an existing one.
var (
	ErrUserNotFound = apperr.New(apperr.KindNotFound, "USER_NOT_FOUND", "user not found")
	// ErrPhoneAlreadyExists is returned by Create and Patch when another live
	// account already uses the phone (unique index on live rows).
	ErrPhoneAlreadyExists = apperr.New(apperr.KindConflict, "USER_PHONE_TAKEN", "phone already exists")
	// ErrForbiddenRole: acting on a user above the actor's level, or
	// assigning a role above it (see usecase/policy.go).
	ErrForbiddenRole     = apperr.New(apperr.KindForbidden, "INSUFFICIENT_ROLE", "insufficient privileges for this operation")
	ErrLastSuperuser     = apperr.New(apperr.KindConflict, "LAST_SUPERUSER", "cannot remove, deactivate or demote the last active superuser")
	ErrInvalidPatchField = apperr.New(apperr.KindInvalid, "INVALID_PATCH_FIELD", "invalid patch field")
	// ErrAccountBlocked describes a user state (is_active = false); the auth
	// module returns it on login and refresh.
	ErrAccountBlocked = apperr.New(apperr.KindForbidden, "ACCOUNT_BLOCKED", "account blocked")
)
