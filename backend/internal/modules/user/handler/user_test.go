package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	userusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/usecase"
	appValidator "github.com/jaman-bala/Gin-Admin/backend/internal/platform/validator"
	appErrors "github.com/jaman-bala/Gin-Admin/backend/pkg/errors"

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
	err    error
	actor  userusecase.Actor
	called bool
}

func (s *stubUsers) Create(_ context.Context, a userusecase.Actor, _ userusecase.UserRequestDTO, _ *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	s.called, s.actor = true, a
	return &userusecase.UserResponseDTO{}, s.err
}
func (s *stubUsers) Patch(_ context.Context, a userusecase.Actor, _ uuid.UUID, _ userusecase.UserUpdateDTO, _ *filedomain.FileUpload) (*userusecase.UserResponseDTO, error) {
	s.called, s.actor = true, a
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
		if code := doJSON(usersRouter(NewUserHandler(stub), caller), http.MethodDelete, "/users/"+id, "").Code; code != http.StatusOK {
			t.Fatalf("status = %d", code)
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
		{appErrors.ErrForbiddenRole, http.StatusForbidden},
		{appErrors.ErrLastSuperuser, http.StatusConflict},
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
