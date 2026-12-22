package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	auditdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/domain"
	auditusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/audit/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/gin-gonic/gin"
	"uuid"
)

// memAuditRepo serves fixed entries; only GetAllPaginated is used.
type memAuditRepo struct {
	auditdomain.Repository
	logs   []auditdomain.AuditLog
	gotQ   paging.Query
	gotEID *uuid.UUID
	called bool
}

func (r *memAuditRepo) GetAllPaginated(_ context.Context, q paging.Query, eid *uuid.UUID) ([]auditdomain.AuditLog, int64, error) {
	r.called, r.gotQ, r.gotEID = true, q, eid
	return r.logs, int64(len(r.logs)), nil
}

func listAudit(t *testing.T, repo *memAuditRepo, query string) *httptest.ResponseRecorder {
	t.Helper()
	r := gin.New()
	r.GET("/audit", NewAuditHandler(auditusecase.NewUseCase(repo)).GetAllLogs)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/audit?"+query, nil))
	return w
}

func TestGetAllLogs_ListShapeAndNullIDs(t *testing.T) {
	user, entity := uuid.NewV7(), uuid.NewV7()
	repo := &memAuditRepo{logs: []auditdomain.AuditLog{
		{ID: 1, UserID: uuid.Nil(), EntityID: uuid.Nil(), Action: "POST", Entity: "Auth"}, // anonymous login
		{ID: 2, UserID: user, EntityID: entity, Action: "PATCH", Entity: "User"},
	}}
	w := listAudit(t, repo, "page=2&limit=5&sort=-created_at&entity_id="+entity.String())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	var resp struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
		Page  int              `json:"page"`
		Limit int              `json:"limit"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 2 || resp.Total != 2 || resp.Page != 2 || resp.Limit != 5 {
		t.Fatalf("unexpected list %s", w.Body.String())
	}
	anon := resp.Items[0]
	for _, k := range []string{"user_id", "entity_id"} {
		v, present := anon[k]
		if !present || v != nil {
			t.Errorf("anonymous entry %s = %v (present %v), want null", k, v, present)
		}
	}
	if resp.Items[1]["user_id"] != user.String() || resp.Items[1]["entity_id"] != entity.String() {
		t.Errorf("real ids lost: %v", resp.Items[1])
	}
	if repo.gotEID == nil || *repo.gotEID != entity || len(repo.gotQ.Sort) != 1 || !repo.gotQ.Sort[0].Desc {
		t.Errorf("handler passed q=%+v entity=%v", repo.gotQ, repo.gotEID)
	}
}

func TestGetAllLogs_RejectsBadQuery(t *testing.T) {
	for query, field := range map[string]string{
		"entity_id=xyz":   "entity_id",
		"sort=user_agent": "sort",
		"limit=101":       "limit",
		"page=abc":        "page",
	} {
		t.Run(query, func(t *testing.T) {
			repo := &memAuditRepo{}
			w := listAudit(t, repo, query)
			if w.Code != http.StatusBadRequest || repo.called {
				t.Fatalf("status = %d called = %v, want 400 and no query", w.Code, repo.called)
			}
			var resp httpx.ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.Error.Code != "VALIDATION_FAILED" || len(resp.Error.Details) != 1 || resp.Error.Details[0].Field != field {
				t.Errorf("unexpected body %s", w.Body.String())
			}
		})
	}
}
