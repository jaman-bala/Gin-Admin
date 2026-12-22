package httpx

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
)
