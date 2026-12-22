package token

import (
	"context"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/jwt"
	"time"
)

// Repository defines the interface for token storage (usually cache).
// Get is deliberately absent: token lookups only ever check membership
// (Exists, for blacklisting) or write (Set); nothing reads a stored token
// value back, so that method isn't part of this contract.
type Repository interface {
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

// TokenPair holds a generated access/refresh token pair.
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	AccessExpiry time.Time
}

// UseCase provides high-level operations for token management.
type UseCase interface {
	GenerateTokenPair(ctx context.Context, userID, role string, isActive bool, accessExp, refreshExp time.Duration) (*TokenPair, error)
	BlacklistToken(ctx context.Context, tokenString string, expiry time.Time) error
	IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error)
	GetTokenInfo(ctx context.Context, tokenString string) (*jwt.TokenInfo, error)
}
