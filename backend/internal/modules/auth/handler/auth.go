package handler

import (
	authusecase "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/usecase"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/httpx"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// AuthHandler handles authentication-related HTTP requests.
type AuthHandler struct {
	usecase authusecase.UseCase
}

func NewAuthHandler(usecase authusecase.UseCase) *AuthHandler {
	return &AuthHandler{usecase: usecase}
}

// Login godoc
// @Summary Login user
// @ID authLogin
// @Tags auth
// @Accept json
// @Produce json
// @Param login body usecase.LoginRequestDTO true "Login credentials"
// @Success 200 {object} usecase.LoginResponseDTO
// @Failure 401 {object} map[string]string
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req authusecase.LoginRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.usecase.Login(c.Request.Context(), req)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Refresh godoc
// @Summary Refresh access token
// @ID authRefresh
// @Tags auth
// @Accept json
// @Produce json
// @Param body body usecase.RefreshTokenRequest true "Refresh token"
// @Success 200 {object} usecase.LoginResponseDTO
// @Failure 401 {object} map[string]string
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req authusecase.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp, err := h.usecase.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Logout godoc
// @Summary Logout user
// @ID authLogout
// @Tags auth
// @Accept json
// @Security BearerAuth
// @Param body body usecase.LogoutRequestDTO false "Optional refresh token to invalidate"
// @Success 200 {object} map[string]string
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	accessToken := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if accessToken == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing authorization token"})
		return
	}

	var req authusecase.LogoutRequestDTO
	_ = c.ShouldBindJSON(&req) // optional body — ignore parse error

	if err := h.usecase.Logout(c.Request.Context(), accessToken, req.RefreshToken); err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Logged out"})
}
