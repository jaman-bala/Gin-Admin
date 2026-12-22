package postgres

import (
	"context"
	stdErrors "errors"
	"fmt"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Base provides shared query helpers for concrete repositories.
// Repositories embed it to get access to the db handle and to the
// generic pagination helper below.
type Base struct {
	DB *sqlx.DB
}

// Q returns the active transaction from ctx when running inside
// TxManager.WithinTx, otherwise the pooled DB handle.
func (b Base) Q(ctx context.Context) sqlx.ExtContext {
	if dbtx, ok := txFromContext(ctx); ok {
		return dbtx
	}
	return b.DB
}

// SelectPage runs a COUNT query and a LIMIT/OFFSET data query over the same
// table and WHERE clause, returning the rows and the total match count.
//
// Row is the db-tagged struct to scan rows into and must be instantiated
// explicitly at the call site (e.g. r.SelectPage[UserDB](...)), since it only
// appears in the return type. This is a Go 1.27 generic method: the type
// parameter belongs to the method itself, not to the receiver.
//
// where must be either empty or start with " WHERE" and use $1..$n
// placeholders matching args; LIMIT and OFFSET are appended as the next two
// placeholders. orderBy must come from OrderBy (whitelisted columns only).
//
// httpx.ParseListQuery already rejects out-of-range page/limit; the bounds
// below are only the last line of defence for callers that skip it (a
// negative OFFSET is an SQL error, an unbounded LIMIT a memory problem).
func (b Base) SelectPage[Row any](ctx context.Context, table, where, orderBy string, page, limit int, args ...any) ([]Row, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > paging.MaxLimit {
		limit = paging.MaxLimit
	}

	q := b.Q(ctx)

	var total int64
	if err := sqlx.GetContext(ctx, q, &total, "SELECT COUNT(*) FROM "+table+where, args...); err != nil {
		return nil, 0, err
	}

	n := len(args)
	dataQuery := fmt.Sprintf(
		"SELECT * FROM %s%s ORDER BY %s LIMIT $%d OFFSET $%d",
		table, where, orderBy, n+1, n+2,
	)
	var rows []Row
	if err := sqlx.SelectContext(ctx, q, &rows, dataQuery, append(args, limit, (page-1)*limit)...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// OrderBy builds an ORDER BY body (without the keywords) from sort keys.
// Only columns from the whitelist (API field -> SQL column) ever reach the
// SQL text; unknown fields are skipped as defence in depth (the handler has
// already rejected them), so client input can never be interpolated. An empty
// result falls back to fallback. tieBreaker (a unique column such as
// "id DESC") is always appended last so rows with equal sort values keep a
// stable order across pages; without it LIMIT/OFFSET may repeat or skip rows.
func OrderBy(sort []paging.Sort, columns map[string]string, fallback, tieBreaker string) string {
	parts := make([]string, 0, len(sort)+2)
	for _, s := range sort {
		col, ok := columns[s.Field]
		if !ok {
			continue
		}
		if s.Desc {
			parts = append(parts, col+" DESC")
		} else {
			parts = append(parts, col+" ASC")
		}
	}
	if len(parts) == 0 && fallback != "" {
		parts = append(parts, fallback)
	}
	if tieBreaker != "" {
		parts = append(parts, tieBreaker)
	}
	return strings.Join(parts, ", ")
}

// MapSlice converts a slice of DB rows into domain values, typically using a
// method expression like (*AuditLogDB).ToEntity as fn.
func MapSlice[S, D any](src []S, fn func(*S) D) []D {
	out := make([]D, 0, len(src))
	for i := range src {
		out = append(out, fn(&src[i]))
	}
	return out
}

// IsUniqueViolation reports whether err is a PostgreSQL unique-constraint error.
func IsUniqueViolation(err error) bool {
	_, ok := UniqueViolationConstraint(err)
	return ok
}

// UniqueViolationConstraint reports whether err is a unique-constraint error
// and, if so, which constraint or unique index was violated. A table with
// several unique indexes needs the name to tell the client which value is
// taken.
func UniqueViolationConstraint(err error) (constraint string, ok bool) {
	return violatedConstraint(err, "23505")
}

// CheckViolationConstraint reports whether err is a CHECK-constraint error
// and, if so, the name of the violated constraint.
func CheckViolationConstraint(err error) (constraint string, ok bool) {
	return violatedConstraint(err, "23514")
}

func violatedConstraint(err error, code pq.ErrorCode) (string, bool) {
	var pqErr *pq.Error
	if stdErrors.As(err, &pqErr) && pqErr.Code == code {
		return pqErr.Constraint, true
	}
	return "", false
}
