package usecase

import (
	"context"
	auditdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"uuid"
)

type usecase struct {
	repo auditdomain.Repository
}

// NewUseCase creates a new instance of UseCase.
func NewUseCase(repo auditdomain.Repository) UseCase {
	return &usecase{
		repo: repo,
	}
}

func (uc *usecase) GetAll(ctx context.Context, q paging.Query, entityID *uuid.UUID) (AuditLogListResponse, error) {
	logs, total, err := uc.repo.GetAllPaginated(ctx, q, entityID)
	if err != nil {
		return AuditLogListResponse{}, err
	}

	dtos := make([]ResponseDTO, 0, len(logs))
	for _, l := range logs {
		var dto ResponseDTO
		dto.FromModel(l)
		dtos = append(dtos, dto)
	}

	return AuditLogListResponse{
		Items: dtos,
		Total: total,
		Page:  q.Page,
		Limit: q.Limit,
	}, nil
}

func (uc *usecase) GetByUserID(ctx context.Context, userID uuid.UUID) ([]ResponseDTO, error) {
	logs, err := uc.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	response := make([]ResponseDTO, 0, len(logs))
	for _, log := range logs {
		var dto ResponseDTO
		dto.FromModel(log)
		response = append(response, dto)
	}
	return response, nil
}
