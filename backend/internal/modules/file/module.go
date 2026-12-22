// Package file is the file storage module: uploads and presigned URLs on top
// of an object store. It has no routes; other modules use Service().
package file

import (
	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
	fileusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/seaweedfs"
)

// The SeaweedFS storage is the object store app wires in; checked here so the
// platform package does not have to import this module.
var _ filedomain.Repository = (*seaweedfs.Storage)(nil)

// Module holds the file use case.
type Module struct {
	service fileusecase.UseCase
}

// New builds the module on top of storage. An empty bucket means "uploads".
func New(storage filedomain.Repository, bucket string) *Module {
	return &Module{service: fileusecase.NewUseCase(storage, bucket)}
}

// Service exposes the file use case to other modules (photo upload, URLs).
func (m *Module) Service() fileusecase.UseCase { return m.service }
