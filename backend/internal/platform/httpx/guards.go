package httpx

import "github.com/gin-gonic/gin"

// Guards is the set of shared route middlewares app hands to every module's
// RegisterRoutes, so a module can protect its routes without importing the
// auth or audit modules.
type Guards struct {
	// Auth verifies the bearer token and stores the caller in the context.
	Auth gin.HandlerFunc
	// Audit records the request in the audit log.
	Audit gin.HandlerFunc
	// Admin rejects callers below the admin role level. Requires Auth first.
	Admin gin.HandlerFunc
}
