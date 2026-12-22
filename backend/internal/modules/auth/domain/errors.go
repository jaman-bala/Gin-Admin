// Package domain holds the auth module's errors. Auth has no entities of its
// own: it authenticates the user module's users.
package domain

import "github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

// Errors returned by the auth use cases. Codes are part of the API contract.
var (
	// ErrInvalidCredentials is deliberately the same for an unknown email or
	// phone and a wrong password, so login does not reveal which accounts exist.
	ErrInvalidCredentials = apperr.New(apperr.KindUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
	ErrInvalidToken       = apperr.New(apperr.KindUnauthorized, "INVALID_TOKEN", "invalid token")
	ErrTooManyAttempts    = apperr.New(apperr.KindTooManyRequests, "TOO_MANY_ATTEMPTS", "too many failed login attempts for this account, try again later")
)

// Errors returned by the auth guards (bearer-token middleware, role guard,
// per-IP login limit). Same codes and messages as before the error envelope
// was introduced, so clients that branch on them keep working.
var (
	ErrTokenMissing = apperr.New(apperr.KindUnauthorized, "AUTH_TOKEN_MISSING", "Missing authorization token")
	// ErrTokenInvalid is the only answer for any token failure, including a
	// Redis outage during the blacklist check: the real error is never echoed.
	ErrTokenInvalid           = apperr.New(apperr.KindUnauthorized, "AUTH_TOKEN_INVALID", "Invalid or expired token")
	ErrRoleMissing            = apperr.New(apperr.KindUnauthorized, "AUTH_ROLE_MISSING", "User role not defined")
	ErrInsufficientPrivileges = apperr.New(apperr.KindForbidden, "AUTH_INSUFFICIENT_PRIVILEGES", "Insufficient permissions")
	ErrLoginRateLimited       = apperr.New(apperr.KindTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many login attempts. Please try again later.")
)
