package usecase

import (
	"context"
	stdErrors "errors"
	"fmt"
	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/token"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/hash"
	"log/slog"
	"time"

	"uuid"
)

// dummyHash is compared against when the user is not found, equalizing
// response time with the real bcrypt check to prevent user enumeration
// via timing analysis.
var dummyHash, _ = hash.HashPassword("dummy-timing-equalizer")

// PhotoResolver resolves a stored photo object key to a browsable URL.
// Defined here (consumer side) so auth depends on a one-method shape, not on
// the file module's full UseCase or the user module's DTOs; the file module's
// use case already satisfies this as-is.
type PhotoResolver interface {
	GetFullURL(ctx context.Context, objectName string) (string, error)
}

// AttemptLimiter counts login attempts per account. Defined here (consumer
// side); *redis.Cache satisfies it as-is.
type AttemptLimiter interface {
	// Increment atomically takes a slot and returns the counter after it.
	Increment(ctx context.Context, key string, window time.Duration) (int64, error)
	// Release gives that slot back.
	Release(ctx context.Context, key string) error
}

const (
	// accountMaxFailures caps failed logins per account per window,
	// regardless of how many IPs they come from: the defense against a
	// distributed guess that the per-IP limiter cannot see.
	//
	// Trade-off: anyone who knows an account's email or phone can keep its
	// login locked by failing on purpose. Kept high enough (10) that an
	// honest typo streak never trips it, short enough (15 min) to bound the
	// damage.
	accountMaxFailures int64 = 10
	accountWindow            = 15 * time.Minute
)

type usecase struct {
	limiter       AttemptLimiter
	userRepo      userdomain.Repository
	tokenService  token.UseCase
	photoResolver PhotoResolver
	accessExpiry  time.Duration
	refreshExpiry time.Duration
}

func NewUseCase(
	limiter AttemptLimiter,
	userRepo userdomain.Repository,
	tokenService token.UseCase,
	photoResolver PhotoResolver,
	accessExpiry time.Duration,
	refreshExpiry time.Duration,
) UseCase {
	return &usecase{
		limiter:       limiter,
		userRepo:      userRepo,
		tokenService:  tokenService,
		photoResolver: photoResolver,
		accessExpiry:  accessExpiry,
		refreshExpiry: refreshExpiry,
	}
}

// Login enforces a per-account failure budget around the credential check.
// The slot is reserved before the password is looked at (so concurrent guesses
// cannot overshoot the limit) and given back only on success, which means
// failures accumulate and a success never erases them. Identifiers that match
// no account get a budget too, so a 429 reveals nothing about which accounts
// exist.
func (uc *usecase) Login(ctx context.Context, req LoginRequestDTO) (*LoginResponseDTO, error) {
	// A malformed login is a 400 on the field; it depends only on the input's
	// syntax, so it reveals nothing about accounts and spends no budget.
	kind, value, err := userdomain.ParseLogin(req.Login)
	if err != nil {
		return nil, err
	}

	// The lookup runs before the limit check because the budget is keyed by
	// the account (see loginLimitKey). The cost is one indexed read per
	// attempt, including throttled ones.
	// Not found is not returned yet: an unknown account must go through the
	// same budget and the same bcrypt cost as a known one.
	u, err := uc.findByLogin(ctx, kind, value)
	switch {
	case stdErrors.Is(err, userdomain.ErrUserNotFound):
		u = nil
	case err != nil:
		// Infrastructure failure must surface as 500, not "wrong password".
		return nil, fmt.Errorf("login: find user: %w", err)
	}

	key := loginLimitKey(u, kind, value)
	reserved := false
	if uc.limiter != nil {
		n, err := uc.limiter.Increment(ctx, key, accountWindow)
		switch {
		case err != nil:
			// Fail open: a Redis outage must not lock everyone out.
			slog.Warn("account login limiter unavailable, failing open", "error", err)
		case n > accountMaxFailures:
			return nil, authdomain.ErrTooManyAttempts
		default:
			reserved = true
		}
	}

	resp, err := uc.authenticate(ctx, u, req.Password)
	if err == nil && reserved {
		if relErr := uc.limiter.Release(ctx, key); relErr != nil {
			slog.Warn("account login limiter release failed", "error", relErr)
		}
	}
	return resp, err
}

// loginLimitKey names the failure budget of one login attempt.
//
// A known account is keyed by its id, not by the identifier typed: keyed by
// identifier, an account with both an email and a phone would have two
// independent budgets and an attacker could alternate between them to double
// the guesses. Identifiers that match no account still get their own budget
// (by kind and normalized value), so unknown and known accounts are throttled
// alike.
//
// Accepted trade-off: someone who already holds both an email and a phone can
// learn whether they belong to the same account by spending the budget of one
// and watching the other turn 429.
func loginLimitKey(u *userdomain.User, kind userdomain.LoginKind, value string) string {
	if u != nil {
		return "rate_limit:login:account:" + u.ID.String()
	}
	return "rate_limit:login:unknown:" + string(kind) + ":" + value
}

func (uc *usecase) findByLogin(ctx context.Context, kind userdomain.LoginKind, value string) (*userdomain.User, error) {
	if kind == userdomain.LoginEmail {
		return uc.userRepo.FindByEmail(ctx, value)
	}
	return uc.userRepo.FindByPhone(ctx, value)
}

// authenticate checks the password of u (nil = no such account) and issues
// the token pair.
func (uc *usecase) authenticate(ctx context.Context, u *userdomain.User, password string) (*LoginResponseDTO, error) {
	if u == nil {
		// Same bcrypt cost as a real check, so response time does not tell
		// unknown accounts apart.
		_ = hash.CheckPassword(dummyHash, password)
		return nil, authdomain.ErrInvalidCredentials
	}
	if !u.IsActive {
		return nil, userdomain.ErrAccountBlocked
	}
	if err := u.CheckPassword(password); err != nil {
		return nil, authdomain.ErrInvalidCredentials
	}

	pair, err := uc.tokenService.GenerateTokenPair(ctx, u.ID.String(), string(u.Role), u.IsActive, uc.accessExpiry, uc.refreshExpiry)
	if err != nil {
		return nil, fmt.Errorf("token generation error: %w", err)
	}

	return &LoginResponseDTO{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
	}, nil
}

func (uc *usecase) Logout(ctx context.Context, accessToken, refreshToken string) error {
	info, err := uc.tokenService.GetTokenInfo(ctx, accessToken)
	if err != nil {
		return err
	}
	if info.Type != "access" {
		return authdomain.ErrInvalidToken
	}
	if err := uc.tokenService.BlacklistToken(ctx, accessToken, info.ExpiresAt); err != nil {
		return err
	}

	// Best-effort: blacklist the refresh token if provided.
	// Access token is already invalidated above, so we don't fail the logout
	// if the refresh token is missing, expired, or already blacklisted.
	if refreshToken != "" {
		if refreshInfo, err := uc.tokenService.GetTokenInfo(ctx, refreshToken); err == nil && refreshInfo.Type == "refresh" {
			_ = uc.tokenService.BlacklistToken(ctx, refreshToken, refreshInfo.ExpiresAt)
		}
	}

	return nil
}

func (uc *usecase) RefreshToken(ctx context.Context, refreshToken string) (*TokenResponseDTO, error) {
	info, err := uc.tokenService.GetTokenInfo(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	if info.Type != "refresh" {
		return nil, authdomain.ErrInvalidToken
	}

	userID, err := uuid.Parse(info.UserID)
	if err != nil {
		return nil, apperr.ErrInvalidID
	}

	u, err := uc.userRepo.GetID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.IsActive {
		return nil, userdomain.ErrAccountBlocked
	}

	// Invalidate the old refresh token before issuing a new pair.
	// If this fails, abort — issuing a new pair while the old one remains valid
	// would defeat the purpose of rotation.
	if err := uc.tokenService.BlacklistToken(ctx, refreshToken, info.ExpiresAt); err != nil {
		return nil, fmt.Errorf("failed to invalidate refresh token: %w", err)
	}

	pair, err := uc.tokenService.GenerateTokenPair(ctx, u.ID.String(), string(u.Role), u.IsActive, uc.accessExpiry, uc.refreshExpiry)
	if err != nil {
		return nil, fmt.Errorf("token generation error: %w", err)
	}

	var photoURL string
	if u.Photo != "" {
		if resolved, err := uc.photoResolver.GetFullURL(ctx, u.Photo); err == nil {
			photoURL = resolved
		}
		// A presign failure must not fail the refresh — the client just gets
		// an empty photo URL and can re-fetch the profile separately.
	}

	return &TokenResponseDTO{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		User:         AuthUserFromDomain(u, photoURL),
		ExpiresAt:    pair.AccessExpiry,
	}, nil
}

// GetUserInfoFromToken decodes user identity from a valid access token without hitting the database.
// Freshness of is_active relies on token expiry; immediate revocation must be handled via blacklisting.
func (uc *usecase) GetUserInfoFromToken(ctx context.Context, tokenString string) (*userdomain.User, error) {
	info, err := uc.tokenService.GetTokenInfo(ctx, tokenString)
	if err != nil {
		return nil, err
	}
	if info.Type != "access" {
		return nil, authdomain.ErrInvalidToken
	}
	userID, err := uuid.Parse(info.UserID)
	if err != nil {
		return nil, apperr.ErrInvalidID
	}
	return &userdomain.User{
		ID:       userID,
		Role:     userdomain.Role(info.Role),
		IsActive: info.IsActive,
	}, nil
}
