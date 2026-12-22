package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	userusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	appValidator "github.com/jaman-bala/Gin-Admin/backend/internal/platform/validator"

	"github.com/gin-gonic/gin"
	"uuid"
)

func init() {
	gin.SetMode(gin.TestMode)
	// Same call main.go makes: switches Gin's validator to the `validate` tag.
	appValidator.InitCustomValidators()
}

func post(r *gin.Engine, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doJSON(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// stubUsers implements userusecase.UseCase for the three admin mutations and
// records the actor each one received.
type stubUsers struct {
	userusecase.UseCase
	err       error
	actor     userusecase.Actor
	called    bool
	createReq userusecase.UserRequestDTO
	patchReq  userusecase.UserUpdateDTO
}

func (s *stubUsers) Create(_ context.Context, a userusecase.Actor, req userusecase.UserRequestDTO, _ *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	s.called, s.actor, s.createReq = true, a, req
	return &userusecase.UserResponseDTO{}, s.err
}
func (s *stubUsers) Patch(_ context.Context, a userusecase.Actor, _ uuid.UUID, req userusecase.UserUpdateDTO, _ *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	s.called, s.actor, s.patchReq = true, a, req
	return &userusecase.UserResponseDTO{}, s.err
}
func (s *stubUsers) Delete(_ context.Context, a userusecase.Actor, _ uuid.UUID) error {
	s.called, s.actor = true, a
	return s.err
}

// usersRouter mounts the admin mutations. caller, when non-nil, plays the
// part of AuthMiddleware by putting the authenticated user into the context.
func usersRouter(h *UserHandler, caller *userdomain.User) *gin.Engine {
	r := gin.New()
	if caller != nil {
		r.Use(func(c *gin.Context) { c.Set("user", caller); c.Next() })
	}
	r.POST("/users", h.Create)
	r.PATCH("/users/:id", h.Patch)
	r.DELETE("/users/:id", h.Delete)
	return r
}

const (
	createBody = `{"first_name":"A","last_name":"B","password":"Password123","phone":"+996500111222","role":"user"}`
	patchBody  = `{"first_name":"New"}`
)

func adminCaller() *userdomain.User {
	return &userdomain.User{ID: uuid.NewV7(), Role: userdomain.RoleAdmin, IsActive: true}
}

func TestUserMutations_FailClosedWithoutAuthenticatedActor(t *testing.T) {
	id := uuid.NewV7().String()
	requests := map[string]func(*gin.Engine) int{
		"create": func(r *gin.Engine) int { return post(r, "/users", createBody, nil).Code },
		"patch": func(r *gin.Engine) int {
			return doJSON(r, http.MethodPatch, "/users/"+id, patchBody).Code
		},
		"delete": func(r *gin.Engine) int { return doJSON(r, http.MethodDelete, "/users/"+id, "").Code },
	}
	for name, send := range requests {
		t.Run(name, func(t *testing.T) {
			stub := &stubUsers{}
			code := send(usersRouter(NewUserHandler(stub), nil)) // AuthMiddleware missing

			if code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", code)
			}
			if stub.called {
				t.Error("the use case must not run without an authenticated actor")
			}
		})
	}
}

func TestUserMutations_PassTheAuthenticatedActor(t *testing.T) {
	caller := adminCaller()
	id := uuid.NewV7().String()

	t.Run("create", func(t *testing.T) {
		stub := &stubUsers{}
		if code := post(usersRouter(NewUserHandler(stub), caller), "/users", createBody, nil).Code; code != http.StatusCreated {
			t.Fatalf("status = %d", code)
		}
		if stub.actor.ID != caller.ID || stub.actor.Role != userdomain.RoleAdmin {
			t.Errorf("actor = %+v, want the authenticated caller", stub.actor)
		}
	})
	t.Run("patch", func(t *testing.T) {
		stub := &stubUsers{}
		if code := doJSON(usersRouter(NewUserHandler(stub), caller), http.MethodPatch, "/users/"+id, patchBody).Code; code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		if stub.actor.ID != caller.ID || stub.actor.Role != userdomain.RoleAdmin {
			t.Errorf("actor = %+v, want the authenticated caller", stub.actor)
		}
	})
	t.Run("delete", func(t *testing.T) {
		stub := &stubUsers{}
		w := doJSON(usersRouter(NewUserHandler(stub), caller), http.MethodDelete, "/users/"+id, "")
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("status = %d body = %q, want 204 and no body", w.Code, w.Body.String())
		}
		if stub.actor.ID != caller.ID || stub.actor.Role != userdomain.RoleAdmin {
			t.Errorf("actor = %+v, want the authenticated caller", stub.actor)
		}
	})
}

func TestUserMutations_MapAuthorizationErrors(t *testing.T) {
	id := uuid.NewV7().String()
	for _, tc := range []struct {
		err  error
		want int
	}{
		{userdomain.ErrForbiddenRole, http.StatusForbidden},
		{userdomain.ErrLastSuperuser, http.StatusConflict},
		{userdomain.ErrEmailAlreadyExists, http.StatusConflict},
		{userdomain.ErrPhoneAlreadyExists, http.StatusConflict},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			r := usersRouter(NewUserHandler(&stubUsers{err: tc.err}), adminCaller())
			for name, code := range map[string]int{
				"create": post(r, "/users", createBody, nil).Code,
				"patch":  doJSON(r, http.MethodPatch, "/users/"+id, patchBody).Code,
				"delete": doJSON(r, http.MethodDelete, "/users/"+id, "").Code,
			} {
				if code != tc.want {
					t.Errorf("%s: status = %d, want %d", name, code, tc.want)
				}
			}
		})
	}
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) httpx.ErrorBody {
	t.Helper()
	var resp httpx.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Error.Code == "" {
		t.Fatalf("not an error envelope (%v): %s", err, w.Body.String())
	}
	return resp.Error
}

func TestUserByID_MalformedIDIsInvalidID(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			stub := &stubUsers{}
			w := doJSON(usersRouter(NewUserHandler(stub), adminCaller()), method, "/users/not-a-uuid", patchBody)
			if w.Code != http.StatusBadRequest || errorBody(t, w).Code != "INVALID_ID" {
				t.Fatalf("status = %d body = %s, want 400 INVALID_ID", w.Code, w.Body.String())
			}
			if stub.called {
				t.Error("use case must not run with a malformed id")
			}
		})
	}
}

func TestCreate_ValidationDetailsUseJSONNames(t *testing.T) {
	stub := &stubUsers{}
	w := post(usersRouter(NewUserHandler(stub), adminCaller()), "/users",
		`{"first_name":"A","last_name":"B","password":"weak","phone":"+996500111222","role":"root"}`, nil)

	if w.Code != http.StatusBadRequest || stub.called {
		t.Fatalf("status = %d called = %v, want 400 and no call", w.Code, stub.called)
	}
	body := errorBody(t, w)
	got := map[string]string{}
	for _, d := range body.Details {
		got[d.Field] = d.Code
	}
	if body.Code != "VALIDATION_FAILED" || got["password"] != "strong_password" || got["role"] != "oneof" || len(got) != 2 {
		t.Errorf("unexpected error body %+v", body)
	}
}

// listStub records the filter the handler built.
type listStub struct {
	userusecase.UseCase
	got    userdomain.FilterParams
	called bool
}

func (s *listStub) GetAll(_ context.Context, p userdomain.FilterParams) (*userusecase.UserListResponse, error) {
	s.called, s.got = true, p
	return &userusecase.UserListResponse{Items: []*userusecase.UserResponseDTO{{}}, Total: 1, Page: p.Page, Limit: p.Limit}, nil
}

func listRouter(stub *listStub) *gin.Engine {
	r := gin.New()
	r.GET("/users", NewUserHandler(stub).GetAll)
	return r
}

func TestGetAll_ParsesListQuery(t *testing.T) {
	stub := &listStub{}
	w := doJSON(listRouter(stub), http.MethodGet, "/users?page=2&limit=5&sort=last_name,-created_at&search=ann&is_active=false", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "total", "page", "limit"} {
		if _, ok := resp[k]; !ok {
			t.Errorf("list response lacks %q: %s", k, w.Body.String())
		}
	}
	p := stub.got
	if p.Page != 2 || p.Limit != 5 || p.Search != "ann" || p.IsActive == nil || *p.IsActive {
		t.Errorf("unexpected params %+v", p)
	}
	if len(p.Sort) != 2 || p.Sort[0].Field != "last_name" || p.Sort[0].Desc || p.Sort[1].Field != "created_at" || !p.Sort[1].Desc {
		t.Errorf("unexpected sort %+v", p.Sort)
	}
}

func TestGetAll_RejectsBadQuery(t *testing.T) {
	tests := []struct {
		name, query, field string
	}{
		{"is_active not a bool", "is_active=maybe", "is_active"},
		{"is_active numeric", "is_active=1", "is_active"},
		{"sort on a hidden column", "sort=password", "sort"},
		{"page not a number", "page=abc", "page"},
		{"limit too large", "limit=101", "limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &listStub{}
			w := doJSON(listRouter(stub), http.MethodGet, "/users?"+tc.query, "")
			if w.Code != http.StatusBadRequest || stub.called {
				t.Fatalf("status = %d called = %v, want 400 and no call", w.Code, stub.called)
			}
			body := errorBody(t, w)
			if body.Code != apperr.CodeValidationFailed || len(body.Details) != 1 || body.Details[0].Field != tc.field {
				t.Errorf("unexpected error body %+v", body)
			}
		})
	}
}

// selfStub returns err from PatchSelf.
type selfStub struct {
	userusecase.UseCase
	err error
}

func (s *selfStub) PatchSelf(context.Context, uuid.UUID, userusecase.UserSelfUpdateDTO, *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	return nil, s.err
}

// A wrong current password must be a 400 on the field, not a 401: clients
// treat 401 as an expired session and would log the user out.
func TestUpdateMe_WrongCurrentPasswordIs400OnTheField(t *testing.T) {
	stub := &selfStub{err: apperr.Validation(apperr.FieldError{Field: "current_password", Code: "invalid", Message: "current password is incorrect"})}
	r := gin.New()
	r.PATCH("/users/me", func(c *gin.Context) { c.Set(httpx.CtxUserID, uuid.NewV7()); c.Next() }, NewUserHandler(stub).UpdateMe)

	w := doJSON(r, http.MethodPatch, "/users/me", `{"password":"NewPassword1","current_password":"wrong"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	body := errorBody(t, w)
	if body.Code != "VALIDATION_FAILED" || len(body.Details) != 1 || body.Details[0].Field != "current_password" {
		t.Errorf("unexpected error body %+v", body)
	}
}

func TestUpdateMe_WithoutAuthenticatedUserFailsClosed(t *testing.T) {
	r := gin.New()
	r.PATCH("/users/me", NewUserHandler(&selfStub{}).UpdateMe)
	w := doJSON(r, http.MethodPatch, "/users/me", `{"first_name":"x"}`)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

// --- email / phone ---------------------------------------------------------

func TestCreate_ContactValidation(t *testing.T) {
	const base = `"first_name":"A","last_name":"B","password":"Password123","role":"user"`
	tests := []struct {
		name       string
		contacts   string
		wantStatus int
		wantFields map[string]string // detail field -> code
	}{
		{"email only", `"email":"only@example.com"`, http.StatusCreated, nil},
		{"phone only", `"phone":"+996500111222"`, http.StatusCreated, nil},
		{"both", `"email":"both@example.com","phone":"+996500111222"`, http.StatusCreated, nil},
		{"neither", ``, http.StatusBadRequest, map[string]string{"email": "required_without", "phone": "required_without"}},
		{"both empty strings", `"email":"","phone":""`, http.StatusBadRequest, map[string]string{"email": "required_without", "phone": "required_without"}},
		// Syntax of email/phone is checked by the use case after
		// normalization (one rule for create, update and login), so those
		// cases live in usecase.TestCreate_InvalidContactsAreRejected.
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := "{" + base
			if tc.contacts != "" {
				body += "," + tc.contacts
			}
			body += "}"
			stub := &stubUsers{}
			w := post(usersRouter(NewUserHandler(stub), adminCaller()), "/users", body, nil)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.wantStatus == http.StatusCreated {
				var resp map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
					t.Fatal(err)
				}
				if _, ok := resp["email"]; !ok {
					t.Errorf("response lacks email: %s", w.Body.String())
				}
				return
			}
			if stub.called {
				t.Error("use case must not run with an invalid body")
			}
			eb := errorBody(t, w)
			got := map[string]string{}
			for _, d := range eb.Details {
				got[d.Field] = d.Code
			}
			if eb.Code != apperr.CodeValidationFailed || len(got) != len(tc.wantFields) {
				t.Fatalf("unexpected error body %+v", eb)
			}
			for f, code := range tc.wantFields {
				if got[f] != code {
					t.Errorf("detail %q = %q, want %q (all %v)", f, got[f], code, got)
				}
			}
		})
	}
}

func TestCreate_DuplicateContactCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{userdomain.ErrEmailAlreadyExists, "USER_EMAIL_TAKEN"},
		{userdomain.ErrPhoneAlreadyExists, "USER_PHONE_TAKEN"},
	} {
		w := post(usersRouter(NewUserHandler(&stubUsers{err: tc.err}), adminCaller()), "/users", createBody, nil)
		if w.Code != http.StatusConflict || errorBody(t, w).Code != tc.code {
			t.Errorf("status = %d body = %s, want 409 %s", w.Code, w.Body.String(), tc.code)
		}
	}
}

// The update DTOs carry no validate tags on email/phone (validator's
// omitempty would not let a pointer to "" through, see
// TestValidator_OmitemptyChecksPointerToEmpty): binding passes "" as "clear"
// and forwards non-empty values to the use case, which validates them.
func TestPatch_ContactsAreForwardedToUseCase(t *testing.T) {
	id := uuid.NewV7().String()
	tests := []struct {
		name  string
		body  string
		check func(t *testing.T, req userusecase.UserUpdateDTO)
	}{
		{"empty phone means clear", `{"phone":""}`, func(t *testing.T, req userusecase.UserUpdateDTO) {
			if req.Phone == nil || *req.Phone != "" || req.Email != nil {
				t.Errorf("phone = %v email = %v, want pointer to \"\" and nil", req.Phone, req.Email)
			}
		}},
		{"empty email means clear", `{"email":""}`, func(t *testing.T, req userusecase.UserUpdateDTO) {
			if req.Email == nil || *req.Email != "" || req.Phone != nil {
				t.Errorf("email = %v phone = %v, want pointer to \"\" and nil", req.Email, req.Phone)
			}
		}},
		{"null keeps the value", `{"email":null,"first_name":"x"}`, func(t *testing.T, req userusecase.UserUpdateDTO) {
			if req.Email != nil {
				t.Errorf("email = %v, want nil", req.Email)
			}
		}},
		{"non-empty value is forwarded raw", `{"email":" Bad ","phone":"abc"}`, func(t *testing.T, req userusecase.UserUpdateDTO) {
			if req.Email == nil || *req.Email != " Bad " || req.Phone == nil || *req.Phone != "abc" {
				t.Errorf("email = %v phone = %v", req.Email, req.Phone)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubUsers{}
			w := doJSON(usersRouter(NewUserHandler(stub), adminCaller()), http.MethodPatch, "/users/"+id, tc.body)
			if w.Code != http.StatusOK || !stub.called {
				t.Fatalf("status = %d body = %s, want 200", w.Code, w.Body.String())
			}
			tc.check(t, stub.patchReq)
		})
	}
}

// The use case's contact errors reach the client as 400 with field details.
func TestPatch_ContactValidationErrorIs400(t *testing.T) {
	stub := &stubUsers{err: userdomain.ContactRequiredError()}
	w := doJSON(usersRouter(NewUserHandler(stub), adminCaller()), http.MethodPatch, "/users/"+uuid.NewV7().String(), `{"phone":""}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	eb := errorBody(t, w)
	if eb.Code != apperr.CodeValidationFailed || len(eb.Details) != 2 {
		t.Errorf("unexpected error body %+v", eb)
	}
}

// selfCapture records the request PatchSelf received.
type selfCapture struct {
	userusecase.UseCase
	req userusecase.UserSelfUpdateDTO
}

func (s *selfCapture) PatchSelf(_ context.Context, _ uuid.UUID, req userusecase.UserSelfUpdateDTO, _ *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	s.req = req
	return &userusecase.UserResponseDTO{}, nil
}

func TestUpdateMe_EmptyEmailPassesAsClear(t *testing.T) {
	stub := &selfCapture{}
	r := gin.New()
	r.PATCH("/users/me", func(c *gin.Context) { c.Set(httpx.CtxUserID, uuid.NewV7()); c.Next() }, NewUserHandler(stub).UpdateMe)

	w := doJSON(r, http.MethodPatch, "/users/me", `{"email":"","phone":"+996500111222"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	if stub.req.Email == nil || *stub.req.Email != "" {
		t.Errorf("email = %v, want pointer to empty string", stub.req.Email)
	}
}

func TestGetAll_SortByEmailIsAllowed(t *testing.T) {
	stub := &listStub{}
	w := doJSON(listRouter(stub), http.MethodGet, "/users?sort=-email", "")
	if w.Code != http.StatusOK || len(stub.got.Sort) != 1 || stub.got.Sort[0].Field != "email" || !stub.got.Sort[0].Desc {
		t.Fatalf("status = %d sort = %+v", w.Code, stub.got.Sort)
	}
}
