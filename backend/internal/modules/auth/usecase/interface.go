package usecase

import (
	"context"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
)

// UseCase provides authentication logic.
type UseCase interface {
	Login(ctx context.Context, req LoginRequestDTO) (*LoginResponseDTO, error)
	Logout(ctx context.Context, accessToken, refreshToken string) error
	RefreshToken(ctx context.Context, refreshToken string) (*TokenResponseDTO, error)
	GetUserInfoFromToken(ctx context.Context, tokenString string) (*userdomain.User, error)
}
