// Package user is the user management module: profiles, admin CRUD and the
// role-hierarchy rules.
package user

import (
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	userhandler "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/handler"
	userrepository "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/repository"
	userusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/postgres"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

// Module holds the user repository and HTTP handler.
type Module struct {
	repo    userdomain.Repository
	handler *userhandler.UserHandler
}

// New builds the module. cache may be nil (no list caching); files stores
// profile photos.
func New(db *sqlx.DB, cache userusecase.Cache, files userusecase.FileService) *Module {
	repo := userrepository.NewUserRepository(db)
	svc := userusecase.NewUseCase(repo, postgres.NewTxManager(db), files, cache)
	return &Module{repo: repo, handler: userhandler.NewUserHandler(svc)}
}

// Repository exposes user persistence to other modules (auth reads users by
// phone and id).
func (m *Module) Repository() userdomain.Repository { return m.repo }

// RegisterRoutes mounts /users and the /auth/me profile alias.
func (m *Module) RegisterRoutes(api *gin.RouterGroup, g httpx.Guards) {
	// /auth/me returns the same profile as /users/me. It is registered here,
	// not in the auth module, so auth does not depend on the user handler;
	// the chain is the auth group's one (audit) plus auth, as before.
	api.Group("/auth").GET("/me", g.Audit, g.Auth, m.handler.GetMe)

	users := api.Group("/users")
	users.Use(g.Auth, g.Audit)
	{
		users.GET("/me", m.handler.GetMe)
		// PATCH only: UpdateMe never resets an omitted field (only non-nil
		// pointer fields in UserSelfUpdateDTO are applied), which is PATCH's
		// contract, not PUT's (idempotent full replacement). A PUT alias
		// used to be registered here pointing at the same partial-update
		// handler, which is a false promise to any client that takes PUT's
		// semantics at face value.
		users.PATCH("/me", m.handler.UpdateMe)

		adminUsers := users.Group("")
		adminUsers.Use(g.Admin)
		{
			adminUsers.POST("", m.handler.Create)
			adminUsers.GET("", m.handler.GetAll)
			// GET /users/stats is served by the analytics module under the
			// same chain (auth, audit, admin).
			adminUsers.GET("/:id", m.handler.GetByID)
			adminUsers.GET("/phone/:phone", m.handler.GetByPhone)
			// PATCH only — see the /me comment above; Patch() has the same
			// partial-update contract.
			adminUsers.PATCH("/:id", m.handler.Patch)
			adminUsers.DELETE("/:id", m.handler.Delete)
		}
	}
}
