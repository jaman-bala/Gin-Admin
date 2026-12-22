package httpx

import (
	"github.com/gin-gonic/gin"
	"uuid"
)

// Keys under which the auth middleware stores the authenticated caller in the
// gin context. Everything that reads the caller (handlers, the role guard, the
// audit middleware) uses these constants instead of string literals.
const (
	// CtxUserID holds the caller's uuid.UUID.
	CtxUserID = "id"
	// CtxUser holds the caller as *userdomain.User (identity from the token).
	CtxUser = "user"
	// CtxRole holds the caller's role as a plain string.
	CtxRole = "role"
	// CtxRequestID holds the request id (string) set by the RequestID
	// middleware; error responses and the audit log read it from here.
	CtxRequestID = "request_id"
)

// UserID returns the authenticated caller's id. It reports false when the
// auth middleware did not run (or stored something else), so a mis-wired route
// fails closed.
func UserID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(CtxUserID)
	if !ok {
		return uuid.UUID{}, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// RequestID returns the current request id, or "" outside the RequestID
// middleware.
func RequestID(c *gin.Context) string {
	return c.GetString(CtxRequestID)
}
