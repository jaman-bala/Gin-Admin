package usecase

import (
	"context"
	"time"

	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
)

// UseCase provides high-level operations for file management.
type UseCase interface {
	UploadFile(ctx context.Context, input *filedomain.FileUpload, folder string) (string, error)
	DeleteFile(ctx context.Context, bucket, objectName string) error
	GetFileURL(ctx context.Context, bucket, objectName string, expiry time.Duration) (string, error)
	GetFullURL(ctx context.Context, objectName string) (string, error)
}
