// Package httpx holds the HTTP helpers shared by every module's handlers:
// the error envelope, request binding, list query parsing, gin context keys
// and the route guard set.
package httpx

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

	"github.com/gin-gonic/gin"
)

// ErrorBody is the content of every API error response.
type ErrorBody struct {
	// Code is stable and machine-readable; clients branch on it.
	Code string `json:"code" example:"VALIDATION_FAILED"`
	// Message is human-readable and may change; do not parse it.
	Message string `json:"message" example:"request validation failed"`
	// Details lists the rejected fields; present only for input errors.
	Details []apperr.FieldError `json:"details,omitempty"`
	// RequestID matches the X-Request-ID response header; quote it in bug reports.
	RequestID string `json:"request_id,omitempty" example:"0198f6c2-7b1e-7a2b-8c3d-1234567890ab"`
} // @name ErrorBody

// ErrorResponse is the envelope of every API error response.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
} // @name ErrorResponse

// StatusOf maps an error kind to its HTTP status. Unknown kinds are server
// faults.
func StatusOf(kind apperr.Kind) int {
	switch kind {
	case apperr.KindInvalid:
		return http.StatusBadRequest
	case apperr.KindUnauthorized:
		return http.StatusUnauthorized
	case apperr.KindForbidden:
		return http.StatusForbidden
	case apperr.KindNotFound:
		return http.StatusNotFound
	case apperr.KindConflict:
		return http.StatusConflict
	case apperr.KindTooLarge:
		return http.StatusRequestEntityTooLarge
	case apperr.KindMethodNotAllowed:
		return http.StatusMethodNotAllowed
	case apperr.KindTooManyRequests:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// RespondError writes err as the error envelope and aborts the chain. An
// *apperr.Error (wrapped or not) gives its own status, code and message;
// anything else is an unexpected failure: it is logged and the client gets a
// generic INTERNAL_ERROR, never the error text (it may name hosts, tables or
// credentials).
func RespondError(c *gin.Context, err error) {
	requestID := RequestID(c)

	var ae *apperr.Error
	if !errors.As(err, &ae) {
		slog.Error("unhandled error",
			"error", err,
			"path", c.Request.URL.Path,
			"method", c.Request.Method,
			"request_id", requestID,
		)
		ae = apperr.ErrInternal
	} else if ae.Kind == apperr.KindInternal && err != error(apperr.ErrInternal) {
		// Identity check on purpose: a bare ErrInternal was already logged by
		// whoever chose it (e.g. the panic handler); a wrapped one carries
		// context worth logging.
		slog.Error("internal error",
			"error", err,
			"path", c.Request.URL.Path,
			"method", c.Request.Method,
			"request_id", requestID,
		)
	}

	c.AbortWithStatusJSON(StatusOf(ae.Kind), ErrorResponse{Error: ErrorBody{
		Code:      ae.Code,
		Message:   ae.Message,
		Details:   ae.Details,
		RequestID: requestID,
	}})
}
