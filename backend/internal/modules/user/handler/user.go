package handler

import (
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	userusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
	"uuid"
)

// userSortFields are the API fields GET /users accepts in ?sort=; the
// repository whitelists the same names.
var userSortFields = []string{"created_at", "last_name", "first_name", "phone", "email"}

// UserHandler handles user-related HTTP requests.
type UserHandler struct {
	usecase userusecase.UseCase
}

func NewUserHandler(usecase userusecase.UseCase) *UserHandler {
	return &UserHandler{usecase: usecase}
}

// actorFromContext returns the authenticated caller set by AuthMiddleware. It
// reports false when the middleware did not run, so a mis-wired route fails
// closed instead of acting as an anonymous or default-privileged user.
func actorFromContext(c *gin.Context) (userusecase.Actor, bool) {
	v, exists := c.Get(httpx.CtxUser)
	if !exists {
		return userusecase.Actor{}, false
	}
	u, ok := v.(*userdomain.User)
	if !ok || u == nil {
		return userusecase.Actor{}, false
	}
	return userusecase.Actor{ID: u.ID, Role: u.Role}, true
}

// pathID parses the :id path parameter; on failure it answers INVALID_ID.
func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.RespondError(c, apperr.ErrInvalidID)
		return uuid.UUID{}, false
	}
	return id, true
}

// GetMe godoc
// @Summary Get current user profile
// @ID getMe
// @Tags users
// @Security BearerAuth
// @Produce json
// @Success 200 {object} usecase.UserResponseDTO
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND (account deleted after the token was issued)"
// @Router /api/v1/users/me [get]
func (h *UserHandler) GetMe(c *gin.Context) {
	id, ok := httpx.UserID(c)
	if !ok {
		httpx.RespondError(c, apperr.ErrUnauthenticated)
		return
	}
	dto, err := h.usecase.GetMe(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto)
}

// GetAll godoc
// @Summary List users (paginated, sortable, filterable)
// @ID listUsers
// @Tags users
// @Security BearerAuth
// @Produce json
// @Param page query int false "Page number (>= 1)" default(1) minimum(1)
// @Param limit query int false "Items per page (1..100)" default(10) minimum(1) maximum(100)
// @Param sort query string false "Comma-separated fields, '-' prefix = descending, max 3. Allowed: created_at, last_name, first_name, phone, email. Default: -created_at" example(last_name,-created_at)
// @Param search query string false "Search by first name, last name, phone or email (substring, case-insensitive)"
// @Param is_active query bool false "Filter by active status (true or false only)"
// @Success 200 {object} usecase.UserListResponse
// @Failure 400 {object} httpx.ErrorResponse "VALIDATION_FAILED (bad page, limit, sort or is_active)"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES"
// @Router /api/v1/users [get]
func (h *UserHandler) GetAll(c *gin.Context) {
	q, err := httpx.ParseListQuery(c, userSortFields...)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	isActive, err := httpx.QueryBool(c, "is_active")
	if err != nil {
		httpx.RespondError(c, err)
		return
	}

	result, err := h.usecase.GetAll(c.Request.Context(), userdomain.FilterParams{
		Page:     q.Page,
		Limit:    q.Limit,
		Sort:     q.Sort,
		Search:   c.Query("search"),
		IsActive: isActive,
	})
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetByID godoc
// @Summary Get user by ID
// @ID getUser
// @Tags users
// @Security BearerAuth
// @Param id path string true "User ID" format(uuid)
// @Produce json
// @Success 200 {object} usecase.UserResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_ID"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Router /api/v1/users/{id} [get]
func (h *UserHandler) GetByID(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	u, err := h.usecase.GetByID(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// GetByPhone godoc
// @Summary Get user by phone
// @ID getUserByPhone
// @Tags users
// @Security BearerAuth
// @Param phone path string true "User phone"
// @Produce json
// @Success 200 {object} usecase.UserResponseDTO
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Router /api/v1/users/phone/{phone} [get]
func (h *UserHandler) GetByPhone(c *gin.Context) {
	u, err := h.usecase.GetByPhone(c.Request.Context(), c.Param("phone"))
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// UpdateMe godoc
// @Summary Update own profile
// @Description Changing the password requires current_password; a wrong or missing one is a 400 VALIDATION_FAILED with field current_password (not 401, which clients treat as an expired session). email / phone: omitted keeps the value, "" clears it; at least one of them must remain (else 400 with details for both).
// @ID updateMe
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param user body usecase.UserSelfUpdateDTO true "Fields to update"
// @Success 200 {object} usecase.UserResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_JSON / VALIDATION_FAILED"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Failure 409 {object} httpx.ErrorResponse "USER_EMAIL_TAKEN / USER_PHONE_TAKEN / STALE_WRITE"
// @Failure 413 {object} httpx.ErrorResponse "REQUEST_TOO_LARGE"
// @Router /api/v1/users/me [patch]
func (h *UserHandler) UpdateMe(c *gin.Context) {
	id, ok := httpx.UserID(c)
	if !ok {
		httpx.RespondError(c, apperr.ErrUnauthenticated)
		return
	}

	var req userusecase.UserSelfUpdateDTO
	if !httpx.BindJSON(c, &req) {
		return
	}

	u, err := h.usecase.PatchSelf(c.Request.Context(), id, req, nil)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// Patch godoc
// @Summary Update user (admin only)
// @Description email / phone: omitted keeps the value, "" clears it; at least one of them must remain (else 400 with details for both).
// @ID updateUser
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id   path string           true "User ID" format(uuid)
// @Param user body usecase.UserUpdateDTO true "Fields to update"
// @Success 200 {object} usecase.UserResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_ID / INVALID_JSON / VALIDATION_FAILED"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES / INSUFFICIENT_ROLE"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Failure 409 {object} httpx.ErrorResponse "USER_EMAIL_TAKEN / USER_PHONE_TAKEN / LAST_SUPERUSER / STALE_WRITE"
// @Failure 413 {object} httpx.ErrorResponse "REQUEST_TOO_LARGE"
// @Router /api/v1/users/{id} [patch]
func (h *UserHandler) Patch(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}

	var req userusecase.UserUpdateDTO
	if !httpx.BindJSON(c, &req) {
		return
	}

	actor, ok := actorFromContext(c)
	if !ok {
		httpx.RespondError(c, apperr.ErrUnauthenticated)
		return
	}

	u, err := h.usecase.Patch(c.Request.Context(), actor, id, req, nil)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

// Create godoc
// @Summary Create user (admin only)
// @Description At least one of email and phone is required; both are allowed. Email is stored lower-cased.
// @ID createUser
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param user body usecase.UserRequestDTO true "User data"
// @Success 201 {object} usecase.UserResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_JSON / VALIDATION_FAILED"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES / INSUFFICIENT_ROLE"
// @Failure 409 {object} httpx.ErrorResponse "USER_EMAIL_TAKEN / USER_PHONE_TAKEN"
// @Failure 413 {object} httpx.ErrorResponse "REQUEST_TOO_LARGE"
// @Router /api/v1/users [post]
func (h *UserHandler) Create(c *gin.Context) {
	var req userusecase.UserRequestDTO
	if !httpx.BindJSON(c, &req) {
		return
	}

	actor, ok := actorFromContext(c)
	if !ok {
		httpx.RespondError(c, apperr.ErrUnauthenticated)
		return
	}

	u, err := h.usecase.Create(c.Request.Context(), actor, req, nil)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, u)
}

// Delete godoc
// @Summary Delete user (admin only)
// @Description Soft delete. Deleting an unknown or already deleted user is 404.
// @ID deleteUser
// @Tags users
// @Security BearerAuth
// @Produce json
// @Param id path string true "User ID" format(uuid)
// @Success 204 "No Content"
// @Failure 400 {object} httpx.ErrorResponse "INVALID_ID"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / AUTH_TOKEN_INVALID"
// @Failure 403 {object} httpx.ErrorResponse "AUTH_INSUFFICIENT_PRIVILEGES / INSUFFICIENT_ROLE"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Failure 409 {object} httpx.ErrorResponse "LAST_SUPERUSER"
// @Router /api/v1/users/{id} [delete]
func (h *UserHandler) Delete(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	actor, ok := actorFromContext(c)
	if !ok {
		httpx.RespondError(c, apperr.ErrUnauthenticated)
		return
	}
	if err := h.usecase.Delete(c.Request.Context(), actor, id); err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
