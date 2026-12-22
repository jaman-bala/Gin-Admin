package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	filedomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/file/domain"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/hash"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/phone"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/tx"
	"log/slog"
	"time"

	"uuid"
)

const (
	// The "v3" segment versions the cached JSON shape: v2 moved the list
	// from {users, total int} to {items, total int64}, v3 added items[].email.
	// A new prefix guarantees entries written by the old code are never
	// decoded into the new struct (they would come back with missing fields).
	// Bump it again on the next shape change.
	userListCacheKeyPrefix = "cache:v3:users:list"
	userListVersionKey     = "cache:users:list:version"
	// userListCacheTTL is a backstop, not the primary invalidation path:
	// every mutation bumps userListVersionKey, which changes the cache key
	// and makes prior entries unreachable immediately. The TTL only bounds
	// staleness in case a version bump is ever missed (e.g. Redis outage
	// during a write) and just cleans up unreachable entries afterwards.
	userListCacheTTL = 15 * time.Second
	// versionWindow is how long the version counter itself survives if
	// untouched. Losing it just resets the epoch — cached pages tagged
	// with the old version stop matching and expire on their own via
	// userListCacheTTL, so there's no correctness issue, only a cache miss.
	versionWindow = 24 * time.Hour
	// cacheCallTimeout bounds each Redis round-trip independently of the
	// caller's context, matching the analytics usecase: a stalled Redis
	// connection must not add latency to a request that would otherwise be
	// served fine from the database.
	cacheCallTimeout = 150 * time.Millisecond
)

// Cache is the minimal caching contract this use case needs, defined on the
// consumer side (matches the pattern in the analytics usecase) so the
// application layer depends on a shape, not a concrete Redis client.
// *redis.Cache already satisfies this interface as-is.
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value any, expiration time.Duration) error
	// Increment atomically increments key and (re)arms its TTL only when the
	// key is first created — reused here purely as a version counter, not
	// for rate limiting.
	Increment(ctx context.Context, key string, window time.Duration) (int64, error)
}

// FileService stores profile photos and turns their object keys into
// browsable URLs. Defined here (consumer side) with only the methods this use
// case calls, so the user module depends on a shape, not on the file module's
// use case package; the file module's UseCase satisfies it as-is.
type FileService interface {
	UploadFile(ctx context.Context, input *filedomain.FileUpload, folder string) (string, error)
	GetFullURL(ctx context.Context, objectName string) (string, error)
}

type usecase struct {
	repo        userdomain.Repository
	tx          tx.Manager
	fileService FileService
	cache       Cache // nil disables caching entirely (e.g. in tests)
}

// NewUseCase creates a new instance of UseCase. cache may be nil, in which
// case every call goes straight to the repository. txm makes the
// read-authorize-write sequence of admin mutations atomic.
func NewUseCase(repo userdomain.Repository, txm tx.Manager, fileService FileService, cache Cache) UseCase {
	return &usecase{repo: repo, tx: txm, fileService: fileService, cache: cache}
}

// GetAll returns a page of users.
//
// Only the unfiltered, default-sorted listing (no search, no is_active filter,
// no explicit sort) is cached —
// that's the default view every admin lands on when opening the Users page
// (see migration 00006's ix_users_live_created_at), and the one query worth
// sparing the DB. A search or filtered query always goes straight to the
// repository: results are per-input, rarely repeated, and already served by
// the trigram/partial indexes from migration 00005.
func (uc *usecase) GetAll(ctx context.Context, params userdomain.FilterParams) (*UserListResponse, error) {
	// The cache key holds only page and limit, so anything else that changes
	// the result (search, filter, sort) must bypass the cache entirely.
	cacheable := uc.cache != nil && params.Search == "" && params.IsActive == nil && len(params.Sort) == 0
	page, limit := params.Page, params.Limit

	if cacheable {
		if resp, ok := uc.getCachedList(ctx, page, limit); ok {
			return resp, nil
		}
	}

	users, total, err := uc.repo.GetWithFilters(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}

	dtos := make([]*UserResponseDTO, 0, len(users))
	for _, u := range users {
		var dto UserResponseDTO
		dto.FromModel(u)
		uc.enrichDTO(ctx, &dto)
		dtos = append(dtos, &dto)
	}

	resp := &UserListResponse{
		Items: dtos,
		Total: total,
		Page:  page,
		Limit: limit,
	}

	if cacheable {
		uc.setCachedList(ctx, page, limit, resp)
	}

	return resp, nil
}

// listVersion reads the current cache epoch for the user list. A miss or
// Redis error is treated as version 0 — safe, since it just means the next
// invalidation (Increment) moves everyone from 0 to 1, still invalidating
// whatever was cached under the zero value.
func (uc *usecase) listVersion(ctx context.Context) int64 {
	ctx, cancel := context.WithTimeout(ctx, cacheCallTimeout)
	defer cancel()

	raw, err := uc.cache.Get(ctx, userListVersionKey)
	if err != nil {
		return 0
	}
	var v int64
	if _, err := fmt.Sscanf(raw, "%d", &v); err != nil {
		return 0
	}
	return v
}

func (uc *usecase) listCacheKey(version int64, page, limit int) string {
	return fmt.Sprintf("%s:v%d:page:%d:limit:%d", userListCacheKeyPrefix, version, page, limit)
}

func (uc *usecase) getCachedList(ctx context.Context, page, limit int) (*UserListResponse, bool) {
	key := uc.listCacheKey(uc.listVersion(ctx), page, limit)

	callCtx, cancel := context.WithTimeout(ctx, cacheCallTimeout)
	defer cancel()

	raw, err := uc.cache.Get(callCtx, key)
	if err != nil {
		// Cache miss and Redis-unavailable both land here — neither is
		// fatal, both mean "go read the database instead".
		return nil, false
	}
	var resp UserListResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		slog.Warn("user: discarding corrupt cached user list", "error", err)
		return nil, false
	}
	return &resp, true
}

func (uc *usecase) setCachedList(ctx context.Context, page, limit int, resp *UserListResponse) {
	raw, err := json.Marshal(resp)
	if err != nil {
		slog.Warn("user: failed to marshal user list for cache", "error", err)
		return
	}

	key := uc.listCacheKey(uc.listVersion(ctx), page, limit)

	callCtx, cancel := context.WithTimeout(ctx, cacheCallTimeout)
	defer cancel()

	// Best-effort: a failed cache write must not fail a request that
	// already has a good result from the database.
	if err := uc.cache.Set(callCtx, key, raw, userListCacheTTL); err != nil {
		slog.Warn("user: failed to write user list cache", "error", err)
	}
}

// invalidateListCache bumps the list cache epoch so every previously cached
// page becomes unreachable immediately. Called after any write that changes
// what the unfiltered listing would return (create, patch, delete).
// Best-effort: a failed invalidation just means the cache falls back to its
// userListCacheTTL backstop instead of invalidating instantly.
func (uc *usecase) invalidateListCache(ctx context.Context) {
	if uc.cache == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheCallTimeout)
	defer cancel()

	if _, err := uc.cache.Increment(ctx, userListVersionKey, versionWindow); err != nil {
		slog.Warn("user: failed to invalidate user list cache", "error", err)
	}
}

func (uc *usecase) Create(ctx context.Context, actor Actor, req UserRequestDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error) {
	if err := authorizeAssign(actor, userdomain.Role(req.Role)); err != nil {
		return nil, err
	}
	// Normalize before anything compares or stores the identifiers: the
	// unique indexes and the login lookup work on the normalized form.
	req.Email = userdomain.NormalizeEmail(req.Email)
	req.Phone = phone.Normalize(req.Phone)
	// The DTO tags only require that one of them is present. Syntax is
	// checked here, after normalization, with the same domain rules as
	// update and login: one rule everywhere means every stored identifier
	// can be used to log in, and "996 500 111 222" is accepted on create
	// just as it is on login.
	if req.Email == "" && req.Phone == "" {
		return nil, userdomain.ContactRequiredError()
	}
	if err := validateContacts(req.Email, req.Phone); err != nil {
		return nil, err
	}
	hashedPassword, err := hash.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("error hashing password: %w", err)
	}

	u := &userdomain.User{
		ID:         uuid.NewV7(),
		FirstName:  req.FirstName,
		LastName:   req.LastName,
		MiddleName: req.MiddleName,
		Email:      req.Email,
		Phone:      req.Phone,
		Telegram:   req.Telegram,
		Password:   hashedPassword,
		Role:       userdomain.Role(req.Role),
		IsActive:   true,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	if photo != nil {
		filePath, err := uc.fileService.UploadFile(ctx, photo, "user")
		if err != nil {
			return nil, fmt.Errorf("error saving photo: %w", err)
		}
		u.Photo = filePath
	}

	// Unique email/phone constraints are enforced by the DB; the repo maps
	// the violations to ErrEmailAlreadyExists / ErrPhoneAlreadyExists, which
	// propagate here unwrapped.
	if err := uc.repo.Create(ctx, u); err != nil {
		return nil, err
	}
	uc.invalidateListCache(ctx)

	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

func (uc *usecase) GetByID(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error) {
	u, err := uc.repo.GetID(ctx, id)
	if err != nil {
		return nil, err
	}
	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

func (uc *usecase) GetByPhone(ctx context.Context, number string) (*UserResponseDTO, error) {
	number = phone.Normalize(number)
	u, err := uc.repo.FindByPhone(ctx, number)
	if err != nil {
		return nil, err
	}
	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

func (uc *usecase) GetMe(ctx context.Context, id uuid.UUID) (*UserResponseDTO, error) {
	u, err := uc.repo.GetID(ctx, id)
	if err != nil {
		return nil, err
	}
	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

// PatchSelf updates the caller's own profile. Role and IsActive are excluded
// from req — users cannot escalate their own privileges.
func (uc *usecase) PatchSelf(ctx context.Context, id uuid.UUID, req UserSelfUpdateDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error) {
	if id == uuid.Nil() {
		return nil, apperr.ErrInvalidID
	}

	req.Email, req.Phone = normalizeContacts(req.Email, req.Phone)
	if err := validateContacts(deref(req.Email), deref(req.Phone)); err != nil {
		return nil, err
	}

	u, err := uc.repo.GetID(ctx, id)
	if err != nil {
		return nil, err
	}

	req.ApplyToModel(u)
	if u.Email == "" && u.Phone == "" {
		return nil, userdomain.ContactRequiredError()
	}

	if req.Password != nil && *req.Password != "" {
		// A valid access token alone must not allow a password change.
		// A validation error (400), not 401: clients treat 401 as "session
		// expired" and would start a token refresh / log the user out.
		if req.CurrentPassword == nil || u.CheckPassword(*req.CurrentPassword) != nil {
			return nil, apperr.Validation(apperr.FieldError{
				Field:   "current_password",
				Code:    "invalid",
				Message: "current password is incorrect",
			})
		}
		hashed, err := hash.HashPassword(*req.Password)
		if err != nil {
			return nil, fmt.Errorf("error hashing password: %w", err)
		}
		u.Password = hashed
	}

	if photo != nil {
		filePath, err := uc.fileService.UploadFile(ctx, photo, "user")
		if err != nil {
			return nil, fmt.Errorf("error saving photo: %w", err)
		}
		u.Photo = filePath
	}

	u.UpdatedAt = time.Now()
	if err := uc.repo.Patch(ctx, u); err != nil {
		return nil, err
	}
	uc.invalidateListCache(ctx)

	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

// Patch is the admin update; it allows changing Role and IsActive. The actor
// may only touch users up to their own level, may only assign roles up to
// their own level, and can never remove the last active superuser. The whole
// read-authorize-write runs in one transaction so the superuser count cannot
// change underneath the check.
func (uc *usecase) Patch(ctx context.Context, actor Actor, id uuid.UUID, req UserUpdateDTO, photo *filedomain.FileUpload) (*UserResponseDTO, error) {
	if id == uuid.Nil() {
		return nil, apperr.ErrInvalidID
	}
	if err := authorizeAdminAction(actor); err != nil {
		return nil, err
	}
	if req.Role != nil {
		if err := authorizeAssign(actor, userdomain.Role(*req.Role)); err != nil {
			return nil, err
		}
	}

	req.Email, req.Phone = normalizeContacts(req.Email, req.Phone)
	if err := validateContacts(deref(req.Email), deref(req.Phone)); err != nil {
		return nil, err
	}

	// Hash before opening the transaction: bcrypt is slow and must not hold
	// row locks.
	var hashed string
	if req.Password != nil && *req.Password != "" {
		h, err := hash.HashPassword(*req.Password)
		if err != nil {
			return nil, fmt.Errorf("error hashing password: %w", err)
		}
		hashed = h
	}

	var u *userdomain.User
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = uc.patchAuthorized(ctx, actor, id, req, hashed, photo)
		return err
	})
	if err != nil {
		return nil, err
	}
	uc.invalidateListCache(ctx)

	var dto UserResponseDTO
	dto.FromModel(u)
	uc.enrichDTO(ctx, &dto)
	return &dto, nil
}

// patchAuthorized is the body of Patch's transaction: load the target, check
// the actor may act on it, guard the last superuser, apply and persist.
// hashed is the already-computed password hash, or "" to keep the password.
func (uc *usecase) patchAuthorized(ctx context.Context, actor Actor, id uuid.UUID, req UserUpdateDTO, hashed string, photo *filedomain.FileUpload) (*userdomain.User, error) {
	target, err := uc.repo.GetID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeManage(actor, target); err != nil {
		return nil, err
	}

	wasActiveSuperuser := isActiveSuperuser(target)
	req.ApplyToModel(target)
	if target.Email == "" && target.Phone == "" {
		return nil, userdomain.ContactRequiredError()
	}
	if wasActiveSuperuser && !isActiveSuperuser(target) {
		if err := uc.ensureAnotherSuperuser(ctx); err != nil {
			return nil, err
		}
	}

	if hashed != "" {
		target.Password = hashed
	}
	if photo != nil {
		filePath, err := uc.fileService.UploadFile(ctx, photo, "user")
		if err != nil {
			return nil, fmt.Errorf("error saving photo: %w", err)
		}
		target.Photo = filePath
	}

	target.UpdatedAt = time.Now()
	if err := uc.repo.Patch(ctx, target); err != nil {
		return nil, err
	}
	return target, nil
}

// normalizeContacts normalizes the optional email and phone of an update.
// nil stays nil (keep the stored value); "" stays "" (clear it).
func normalizeContacts(email, number *string) (*string, *string) {
	if email != nil {
		e := userdomain.NormalizeEmail(*email)
		email = &e
	}
	if number != nil {
		n := phone.Normalize(*number)
		number = &n
	}
	return email, number
}

// validateContacts checks the syntax of the normalized identifiers that are
// set ("" means not set or cleared and is not checked here). Detail codes
// match the DTO tags (email, e164) so clients see one vocabulary.
func validateContacts(email, number string) error {
	var details []apperr.FieldError
	if email != "" && !userdomain.ValidEmail(email) {
		details = append(details, apperr.FieldError{Field: "email", Code: "email", Message: "must be a valid email address"})
	}
	if number != "" && !userdomain.ValidPhone(number) {
		details = append(details, apperr.FieldError{Field: "phone", Code: "e164", Message: "must be a phone number in E.164 format, e.g. +996500500500"})
	}
	if len(details) > 0 {
		return apperr.Validation(details...)
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Delete soft-deletes a user under the same rules as Patch.
func (uc *usecase) Delete(ctx context.Context, actor Actor, id uuid.UUID) error {
	if id == uuid.Nil() {
		return apperr.ErrInvalidID
	}
	if err := authorizeAdminAction(actor); err != nil {
		return err
	}
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		target, err := uc.repo.GetID(ctx, id)
		if err != nil {
			return err
		}
		if err := authorizeManage(actor, target); err != nil {
			return err
		}
		if isActiveSuperuser(target) {
			if err := uc.ensureAnotherSuperuser(ctx); err != nil {
				return err
			}
		}
		return uc.repo.Delete(ctx, id)
	})
	if err != nil {
		return err
	}
	uc.invalidateListCache(ctx)
	return nil
}

// ensureAnotherSuperuser fails with ErrLastSuperuser unless at least two
// active superusers exist right now (the caller is about to remove one of
// them). The repository locks those rows until the transaction ends.
func (uc *usecase) ensureAnotherSuperuser(ctx context.Context) error {
	n, err := uc.repo.LockActiveSuperusers(ctx)
	if err != nil {
		return fmt.Errorf("count active superusers: %w", err)
	}
	if n <= 1 {
		return userdomain.ErrLastSuperuser
	}
	return nil
}

func (uc *usecase) enrichDTO(ctx context.Context, dto *UserResponseDTO) {
	if dto.Photo == "" {
		return
	}
	url, err := uc.fileService.GetFullURL(ctx, dto.Photo)
	if err != nil {
		slog.Error("enrichDTO: failed to generate photo URL", "objectName", dto.Photo, "error", err)
		return
	}
	dto.Photo = url
}
