package usecase

import (
	auditdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/domain"
	"time"

	"uuid"
)

// ResponseDTO represents an audit log entry in a response.
//
// UserID and EntityID are null when there is none: anonymous requests
// (login, refresh, logout) have no user, and list/collection routes have no
// entity. The domain uses uuid.Nil for "none"; the all-zero UUID must never
// reach clients, who would take it for a real id.
type ResponseDTO struct {
	ID        uint       `json:"id"`
	UserID    *uuid.UUID `json:"user_id"`
	Action    string     `json:"action"`
	Entity    string     `json:"entity"`
	EntityID  *uuid.UUID `json:"entity_id"`
	Data      string     `json:"description"`
	Status    int        `json:"status"`
	ClientIP  string     `json:"client_ip"`
	UserAgent string     `json:"user_agent"`
	CreatedAt string     `json:"created_at"`
} // @name AuditLog

// optionalID maps the domain's "no id" (uuid.Nil) to nil.
func optionalID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil() {
		return nil
	}
	return &id
}

// FromModel maps an audit log entity to a response DTO.
func (dto *ResponseDTO) FromModel(log auditdomain.AuditLog) {
	dto.ID = log.ID
	dto.UserID = optionalID(log.UserID)
	dto.Action = log.Action
	dto.Entity = log.Entity
	dto.EntityID = optionalID(log.EntityID)
	dto.Data = log.Data
	dto.Status = log.Status
	dto.ClientIP = log.ClientIP
	dto.UserAgent = log.UserAgent
	dto.CreatedAt = log.CreatedAt.Format(time.RFC3339)
}

// AuditLogListResponse represents a paginated list of audit logs (same shape
// as every list: items, total, page, limit).
type AuditLogListResponse struct {
	Items []ResponseDTO `json:"items"`
	Total int64         `json:"total"`
	Page  int           `json:"page"`
	Limit int           `json:"limit"`
} // @name AuditLogList
