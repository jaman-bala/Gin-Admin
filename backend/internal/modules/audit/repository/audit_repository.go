package repository

import (
	"context"
	auditdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"
	"time"

	"github.com/jmoiron/sqlx"
	"uuid"
)

// AuditLogDB represents the audit log record in the database.
//
// UserID is a pointer because audit_logs.user_id is nullable and has a foreign
// key to users: the domain's "no user" value (uuid.Nil, used for requests that
// are not authenticated yet, e.g. login) is stored as NULL, never as an
// all-zero UUID that no user row can satisfy.
type AuditLogDB struct {
	ID        uint       `db:"id"`
	UserID    *uuid.UUID `db:"user_id"`
	Action    string     `db:"action"`
	Entity    string     `db:"entity"`
	EntityID  uuid.UUID  `db:"entity_id"`
	ClientIP  string     `db:"client_ip"`
	UserAgent string     `db:"user_agent"`
	Data      string     `db:"data"`
	Status    int        `db:"status"`
	CreatedAt time.Time  `db:"created_at"`
}

func (m *AuditLogDB) ToEntity() auditdomain.AuditLog {
	userID := uuid.Nil()
	if m.UserID != nil {
		userID = *m.UserID
	}
	return auditdomain.AuditLog{
		ID:        m.ID,
		UserID:    userID,
		Action:    m.Action,
		Entity:    m.Entity,
		EntityID:  m.EntityID,
		ClientIP:  m.ClientIP,
		UserAgent: m.UserAgent,
		Data:      m.Data,
		Status:    m.Status,
		CreatedAt: m.CreatedAt,
	}
}

func fromAuditLogEntity(e *auditdomain.AuditLog) *AuditLogDB {
	var userID *uuid.UUID
	if e.UserID != uuid.Nil() {
		id := e.UserID
		userID = &id
	}
	return &AuditLogDB{
		ID:        e.ID,
		UserID:    userID,
		Action:    e.Action,
		Entity:    e.Entity,
		EntityID:  e.EntityID,
		ClientIP:  e.ClientIP,
		UserAgent: e.UserAgent,
		Data:      e.Data,
		Status:    e.Status,
		CreatedAt: e.CreatedAt,
	}
}

// auditSortColumns whitelists the API sort fields. Only these strings ever
// reach ORDER BY.
var auditSortColumns = map[string]string{"created_at": "created_at"}

const (
	auditDefaultOrder = "created_at DESC"
	// id is SERIAL: unique and insertion-ordered, a stable tie-breaker for
	// entries flushed in the same batch with equal timestamps.
	auditTieBreaker = "id DESC"
)

type auditRepository struct {
	postgres.Base
}

// NewAuditRepository creates a new instance of AuditRepository.
func NewAuditRepository(db *sqlx.DB) auditdomain.Repository {
	return &auditRepository{postgres.Base{DB: db}}
}

func (r *auditRepository) Create(ctx context.Context, log *auditdomain.AuditLog) error {
	query := `
		INSERT INTO audit_logs (user_id, action, entity, entity_id, client_ip, user_agent, data, status, created_at)
		VALUES (:user_id, :action, :entity, :entity_id, :client_ip, :user_agent, :data, :status, :created_at)
	`
	dbModel := fromAuditLogEntity(log)
	_, err := sqlx.NamedExecContext(ctx, r.Q(ctx), query, dbModel)
	return err
}

// CreateBatch inserts multiple audit entries in a single multi-row statement.
// Used by the async recorder to keep audit writes off the request hot path.
func (r *auditRepository) CreateBatch(ctx context.Context, logs []auditdomain.AuditLog) error {
	if len(logs) == 0 {
		return nil
	}
	rows := make([]AuditLogDB, 0, len(logs))
	for i := range logs {
		rows = append(rows, *fromAuditLogEntity(&logs[i]))
	}
	query := `
		INSERT INTO audit_logs (user_id, action, entity, entity_id, client_ip, user_agent, data, status, created_at)
		VALUES (:user_id, :action, :entity, :entity_id, :client_ip, :user_agent, :data, :status, :created_at)
	`
	_, err := sqlx.NamedExecContext(ctx, r.Q(ctx), query, rows)
	return err
}

func (r *auditRepository) GetAll(ctx context.Context) ([]auditdomain.AuditLog, error) {
	var logsDB []AuditLogDB
	query := `SELECT * FROM audit_logs ORDER BY created_at DESC`
	err := sqlx.SelectContext(ctx, r.Q(ctx), &logsDB, query)
	if err != nil {
		return nil, err
	}
	return postgres.MapSlice(logsDB, (*AuditLogDB).ToEntity), nil
}

func (r *auditRepository) GetAllPaginated(ctx context.Context, q paging.Query, entityID *uuid.UUID) ([]auditdomain.AuditLog, int64, error) {
	where := ""
	var args []any
	if entityID != nil {
		where = " WHERE entity_id = $1"
		args = append(args, *entityID)
	}

	orderBy := postgres.OrderBy(q.Sort, auditSortColumns, auditDefaultOrder, auditTieBreaker)
	logsDB, total, err := r.SelectPage[AuditLogDB](ctx, "audit_logs", where, orderBy, q.Page, q.Limit, args...)
	if err != nil {
		return nil, 0, err
	}
	return postgres.MapSlice(logsDB, (*AuditLogDB).ToEntity), total, nil
}

func (r *auditRepository) GetByUserID(ctx context.Context, userID uuid.UUID) ([]auditdomain.AuditLog, error) {
	var logsDB []AuditLogDB
	query := `SELECT * FROM audit_logs WHERE user_id = $1 ORDER BY created_at DESC`
	err := sqlx.SelectContext(ctx, r.Q(ctx), &logsDB, query, userID)
	if err != nil {
		return nil, err
	}
	return postgres.MapSlice(logsDB, (*AuditLogDB).ToEntity), nil
}

func (r *auditRepository) GetByEntity(ctx context.Context, entity string) ([]auditdomain.AuditLog, error) {
	var logsDB []AuditLogDB
	query := `SELECT * FROM audit_logs WHERE entity = $1 ORDER BY created_at DESC`
	err := sqlx.SelectContext(ctx, r.Q(ctx), &logsDB, query, entity)
	if err != nil {
		return nil, err
	}
	return postgres.MapSlice(logsDB, (*AuditLogDB).ToEntity), nil
}
