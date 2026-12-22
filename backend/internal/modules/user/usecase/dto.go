package usecase

import (
	"time"

	// Imported under its real name (not the usual userdomain alias): swag
	// resolves field types like domain.Role by package name and does not
	// follow import aliases in this layout.
	"github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"

	"uuid"
)

// UserListResponse is the paginated response for the user list endpoint
// (same shape as every list: items, total, page, limit).
type UserListResponse struct {
	Items []*UserResponseDTO `json:"items"`
	Total int64              `json:"total"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
} // @name UserList

// UserRequestDTO represents a request to create a new user.
// Role is a plain string, not domain.Role: swag treats a field typed with a
// named enum type plus its own "oneof" validator as two separate enum
// sources on the same property (an allOf $ref alongside a sibling `enum:`),
// which the generated OpenAPI spec carries fine but the orval/Zod codegen
// cannot — it emits a chained, invalid `.enum(...).enum(...)`. A plain
// string + validate:"oneof=..." (matching UserUpdateDTO.Role below) gives a
// single clean enum in the spec and keeps the generated frontend client
// buildable.
type UserRequestDTO struct {
	FirstName  string `json:"first_name" validate:"required"`
	LastName   string `json:"last_name"  validate:"required"`
	MiddleName string `json:"middle_name"`
	Password   string `json:"password" validate:"required,strong_password" example:"Password123"`
	Phone      string `json:"phone"    validate:"required,e164"             example:"+996500500500"`
	Telegram   string `json:"telegram"`
	Role       string `json:"role" validate:"required,oneof=user admin superuser"`
} // @name UserCreateRequest

// UserResponseDTO represents a user in a response.
type UserResponseDTO struct {
	ID         uuid.UUID   `json:"id"`
	FirstName  string      `json:"first_name"`
	LastName   string      `json:"last_name"`
	MiddleName string      `json:"middle_name"`
	Phone      string      `json:"phone"`
	Role       domain.Role `json:"role"`
	Photo      string      `json:"photo"`
	Telegram   string      `json:"telegram"`
	IsActive   bool        `json:"is_active"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	DeletedAt  *time.Time  `json:"deleted_at"`
} // @name UserResponse

// UserUpdateDTO represents a request to update a user.
type UserUpdateDTO struct {
	FirstName  *string `json:"first_name"`
	LastName   *string `json:"last_name"`
	MiddleName *string `json:"middle_name"`
	Phone      *string `json:"phone"     validate:"omitempty,e164" example:"+996500500500"`
	Password   *string `json:"password"  validate:"omitempty,strong_password"`
	Role       *string `json:"role"      validate:"omitempty,oneof=user admin superuser"`
	Telegram   *string `json:"telegram"`
	IsActive   *bool   `json:"is_active"`
} // @name UserUpdateRequest

// FromModel maps a user entity to a response DTO.
func (dto *UserResponseDTO) FromModel(u *domain.User) {
	dto.ID = u.ID
	dto.FirstName = u.FirstName
	dto.LastName = u.LastName
	dto.MiddleName = u.MiddleName
	dto.Phone = u.Phone
	dto.Role = u.Role
	dto.Photo = u.Photo
	dto.Telegram = u.Telegram
	dto.IsActive = u.IsActive
	dto.CreatedAt = u.CreatedAt
	dto.UpdatedAt = u.UpdatedAt
	dto.DeletedAt = u.DeletedAt
}

// ApplyToModel applies non-nil fields from the DTO to an existing user entity.
func (dto *UserUpdateDTO) ApplyToModel(u *domain.User) {
	if dto.FirstName != nil {
		u.FirstName = *dto.FirstName
	}
	if dto.LastName != nil {
		u.LastName = *dto.LastName
	}
	if dto.MiddleName != nil {
		u.MiddleName = *dto.MiddleName
	}
	if dto.Phone != nil {
		u.Phone = *dto.Phone
	}
	if dto.Role != nil {
		u.Role = domain.Role(*dto.Role)
	}
	if dto.Telegram != nil {
		u.Telegram = *dto.Telegram
	}
	if dto.IsActive != nil {
		u.IsActive = *dto.IsActive
	}
}

// UserSelfUpdateDTO is the subset of fields a user may change on their own profile.
// Role and IsActive are intentionally absent to prevent privilege escalation.
// Changing the password requires CurrentPassword: a stolen access token alone
// must not be enough to take over the account permanently.
type UserSelfUpdateDTO struct {
	FirstName       *string `json:"first_name"`
	LastName        *string `json:"last_name"`
	MiddleName      *string `json:"middle_name"`
	Phone           *string `json:"phone"            validate:"omitempty,e164"            example:"+996500500500"`
	Password        *string `json:"password"         validate:"omitempty,strong_password"`
	CurrentPassword *string `json:"current_password"`
	Telegram        *string `json:"telegram"`
} // @name UserSelfUpdateRequest

func (dto *UserSelfUpdateDTO) ApplyToModel(u *domain.User) {
	if dto.FirstName != nil {
		u.FirstName = *dto.FirstName
	}
	if dto.LastName != nil {
		u.LastName = *dto.LastName
	}
	if dto.MiddleName != nil {
		u.MiddleName = *dto.MiddleName
	}
	if dto.Phone != nil {
		u.Phone = *dto.Phone
	}
	if dto.Telegram != nil {
		u.Telegram = *dto.Telegram
	}
}
