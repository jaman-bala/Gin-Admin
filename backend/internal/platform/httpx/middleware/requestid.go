package middleware

import (
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"uuid"
)

// RequestIDHeader carries the request id in both directions.
const RequestIDHeader = "X-Request-ID"

const maxRequestIDLen = 64

// validRequestID reports whether a client-supplied ID is safe to propagate
// into logs, response headers and the audit trail: short and made only of
// [A-Za-z0-9._-]. Anything else (spaces, newlines, non-ASCII, megabyte-long
// values) would allow log forging and unbounded storage by an anonymous client.
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9',
			ch == '-', ch == '_', ch == '.':
		default:
			return false
		}
	}
	return true
}

// RequestIDMiddleware generates a unique request ID for each request and adds
// it to the context (httpx.CtxRequestID) and the response header. A
// client-supplied ID is reused only if it passes validRequestID; otherwise a
// new one is generated. It must run first so every later error response
// (including 404/405/panics) can carry the id.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(RequestIDHeader)
		if !validRequestID(requestID) {
			requestID = uuid.NewV7().String()
		}

		c.Set(httpx.CtxRequestID, requestID)
		c.Header(RequestIDHeader, requestID)

		c.Next()
	}
}
