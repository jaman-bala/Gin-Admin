// Package apperr is the application's error model: a transport-agnostic kind,
// a stable machine-readable code and a human message. Modules declare their
// errors as package-level sentinels (see modules/*/domain/errors.go) and
// return them, wrapped or not; the HTTP layer (httpx.RespondError) turns the
// kind into a status code. It imports only the standard library so domain and
// use-case packages can depend on it.
package apperr

// Kind classifies an error independently of the transport. httpx maps each
// kind to exactly one HTTP status.
type Kind int

const (
	// KindInternal is the zero value on purpose: an Error built without a
	// kind is treated as a server fault, never as a client error.
	KindInternal Kind = iota
	KindInvalid
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindTooManyRequests
	KindTooLarge
	KindMethodNotAllowed
)

// FieldError describes one rejected input field (request body field or query
// parameter).
type FieldError struct {
	// Field is the JSON field or query parameter name.
	Field string `json:"field" example:"phone"`
	// Code is the rule that failed (validator tag such as "required", or
	// "invalid" / "type").
	Code string `json:"code" example:"required"`
	// Message is a short human-readable explanation.
	Message string `json:"message" example:"is required"`
} // @name FieldError

// Error is an application error with a stable code. Sentinels are compared by
// pointer identity with errors.Is and extracted with errors.As, so both keep
// working through fmt.Errorf("...: %w", err).
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Details []FieldError
}

// Error returns the human message (never the code), so wrapping keeps logs
// readable.
func (e *Error) Error() string { return e.Message }

// New creates an error. Use it for package-level sentinels; never mutate a
// sentinel afterwards (it is shared by every request).
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// CodeValidationFailed is the code of every error built by Validation.
const CodeValidationFailed = "VALIDATION_FAILED"

// Validation returns a fresh input-validation error carrying details. It is a
// new value on every call because details differ per request; compare it by
// code, not with errors.Is.
func Validation(details ...FieldError) *Error {
	return &Error{
		Kind:    KindInvalid,
		Code:    CodeValidationFailed,
		Message: "request validation failed",
		Details: details,
	}
}

// Generic errors that belong to no particular module.
var (
	ErrInvalidID        = New(KindInvalid, "INVALID_ID", "invalid id")
	ErrUnauthenticated  = New(KindUnauthorized, "UNAUTHENTICATED", "authentication required") // handler found no caller in the context: auth middleware missing, fail closed
	ErrInvalidJSON      = New(KindInvalid, "INVALID_JSON", "request body is not valid JSON")
	ErrRequestTooLarge  = New(KindTooLarge, "REQUEST_TOO_LARGE", "request body is too large")
	ErrStaleWrite       = New(KindConflict, "STALE_WRITE", "resource was modified by another request, please reload and retry")
	ErrRouteNotFound    = New(KindNotFound, "ROUTE_NOT_FOUND", "route not found")
	ErrMethodNotAllowed = New(KindMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed for this route")
	ErrInternal         = New(KindInternal, "INTERNAL_ERROR", "internal server error")
)
