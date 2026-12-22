package middleware

import (
	"net/http"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"

	"github.com/gin-gonic/gin"
)

// BodySizeLimit caps the request body size. A declared Content-Length over
// the cap is refused up front with 413 REQUEST_TOO_LARGE; otherwise the body
// is wrapped so a chunked or lying client fails the read with
// http.MaxBytesError, which httpx.BindJSON also turns into 413, instead of
// letting a client exhaust server memory.
func BodySizeLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			httpx.RespondError(c, apperr.ErrRequestTooLarge)
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}
