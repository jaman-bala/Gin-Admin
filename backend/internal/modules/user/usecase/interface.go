package usecase

import (
	"context"
	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"

	"uuid"
)

// UseCase handles business scenarios for user management.
type UseCase interface {
	GetAll(ctx context.Context, params userdomain.FilterParams) (*UserListResponse, error)
	Create(ctx context.Context, actor Actor, req UserRequestDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error)
	GetByID(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error)
	GetByPhone(ctx context.Context, phone string) (*UserResponseDTO, error)
	GetMe(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error)
	PatchSelf(ctx context.Context, id uuid.UUID, req UserSelfUpdateDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error)
	Patch(ctx context.Context, actor Actor, id uuid.UUID, req UserUpdateDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error)
	Delete(ctx context.Context, actor Actor, id uuid.UUID) error
}
