package handler

import (
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	userusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"net/http"

	"github.com/gin-gonic/gin"
	"uuid"
)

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

// GetMe godoc
// @Summary Get current user profile
// @ID getMe
// @Tags users
// @Security BearerAuth
// @Produce json
// @Success 200 {object} usecase.UserResponseDTO
// @Router /api/v1/users/me [get]
func (h *UserHandler) GetMe(c *gin.Context) {
	uid, exists := c.Get(httpx.CtxUserID)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	id, ok := uid.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID type in context"})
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
// @Summary Get all users with pagination
// @ID listUsers
// @Tags users
// @Security BearerAuth
// @Produce json
// @Param page query int false "Page number" default(1)
// @Param limit query int false "Items per page" default(10)
// @Param search query string false "Search by name or phone"
// @Param is_active query bool false "Filter by active status"
// @Success 200 {object} usecase.UserListResponse
// @Router /api/v1/users [get]
func (h *UserHandler) GetAll(c *gin.Context) {
	page, limit := httpx.ParsePagination(c)

	var isActive *bool
	if ia := c.Query("is_active"); ia != "" {
		v := ia == "true"
		isActive = &v
	}

	result, err := h.usecase.GetAll(c.Request.Context(), page, limit, c.Query("search"), isActive)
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
// @Param id path string true "User ID"
// @Produce json
// @Success 200 {object} usecase.UserResponseDTO
// @Router /api/v1/users/{id} [get]
func (h *UserHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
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
// @ID updateMe
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param user body usecase.UserSelfUpdateDTO true "Fields to update"
// @Success 200 {object} usecase.UserResponseDTO
// @Router /api/v1/users/me [patch]
func (h *UserHandler) UpdateMe(c *gin.Context) {
	uid, exists := c.Get(httpx.CtxUserID)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	id, ok := uid.(uuid.UUID)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid user ID type in context"})
		return
	}

	var req userusecase.UserSelfUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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
// @ID updateUser
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id   path string           true "User ID"
// @Param user body usecase.UserUpdateDTO true "Fields to update"
// @Success 200 {object} usecase.UserResponseDTO
// @Router /api/v1/users/{id} [patch]
func (h *UserHandler) Patch(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req userusecase.UserUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	actor, ok := actorFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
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
// @ID createUser
// @Tags users
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param user body usecase.UserRequestDTO true "User data"
// @Success 201 {object} usecase.UserResponseDTO
// @Router /api/v1/users [post]
func (h *UserHandler) Create(c *gin.Context) {
	var req userusecase.UserRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	actor, ok := actorFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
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
// @ID deleteUser
// @Tags users
// @Security BearerAuth
// @Param id path string true "User ID"
// @Success 200 {object} map[string]string
// @Router /api/v1/users/{id} [delete]
func (h *UserHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}
	actor, ok := actorFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	if err := h.usecase.Delete(c.Request.Context(), actor, id); err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "User deleted"})
}
