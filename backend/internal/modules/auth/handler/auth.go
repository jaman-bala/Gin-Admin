package handler

import (
	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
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
// @Description `login` is an email address (case-insensitive) or a phone number (E.164; spaces, dashes and a missing "+" are tolerated). Anything else is a 400 VALIDATION_FAILED with field login.
// @ID authLogin
// @Tags auth
// @Accept json
// @Produce json
// @Param login body usecase.LoginRequestDTO true "Login credentials"
// @Success 200 {object} usecase.LoginResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_JSON / VALIDATION_FAILED (field login: neither an email nor an E.164 phone)"
// @Failure 401 {object} httpx.ErrorResponse "INVALID_CREDENTIALS"
// @Failure 403 {object} httpx.ErrorResponse "ACCOUNT_BLOCKED"
// @Failure 413 {object} httpx.ErrorResponse "REQUEST_TOO_LARGE"
// @Failure 429 {object} httpx.ErrorResponse "TOO_MANY_ATTEMPTS (per account) / RATE_LIMIT_EXCEEDED (per IP, with Retry-After)"
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req authusecase.LoginRequestDTO
	if !httpx.BindJSON(c, &req) {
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
// @Description Rotates the pair: the submitted refresh token is revoked.
// @ID authRefresh
// @Tags auth
// @Accept json
// @Produce json
// @Param body body usecase.RefreshTokenRequest true "Refresh token"
// @Success 200 {object} usecase.TokenResponseDTO
// @Failure 400 {object} httpx.ErrorResponse "INVALID_JSON / VALIDATION_FAILED"
// @Failure 401 {object} httpx.ErrorResponse "INVALID_TOKEN"
// @Failure 403 {object} httpx.ErrorResponse "ACCOUNT_BLOCKED"
// @Failure 404 {object} httpx.ErrorResponse "USER_NOT_FOUND"
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req authusecase.RefreshTokenRequest
	if !httpx.BindJSON(c, &req) {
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
// @Description Revokes the bearer access token and, best effort, the optional refresh token.
// @ID authLogout
// @Tags auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body usecase.LogoutRequestDTO false "Optional refresh token to invalidate"
// @Success 204 "No Content"
// @Failure 401 {object} httpx.ErrorResponse "AUTH_TOKEN_MISSING / INVALID_TOKEN"
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	accessToken := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if accessToken == "" {
		httpx.RespondError(c, authdomain.ErrTokenMissing)
		return
	}

	var req authusecase.LogoutRequestDTO
	_ = c.ShouldBindJSON(&req) // optional body — ignore parse error

	if err := h.usecase.Logout(c.Request.Context(), accessToken, req.RefreshToken); err != nil {
		httpx.RespondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
