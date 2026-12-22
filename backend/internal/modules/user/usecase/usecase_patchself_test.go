package usecase

import (
	"context"
	"errors"
	"testing"

	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

	"golang.org/x/crypto/bcrypt"
	"uuid"
)

const selfPassword = "Current123"

func selfUser(t *testing.T) *userdomain.User {
	t.Helper()
	// MinCost keeps the test fast; CheckPassword reads the cost from the hash.
	h, err := bcrypt.GenerateFromPassword([]byte(selfPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u := person(userdomain.RoleUser, true)
	u.Password = string(h)
	return u
}

// Changing the password needs the current one. A missing or wrong value is a
// validation error on current_password (HTTP 400), not ErrInvalidCredentials
// (401): clients treat 401 as an expired session and would log the user out.
func TestPatchSelf_PasswordChangeRequiresCurrentPassword(t *testing.T) {
	tests := []struct {
		name    string
		current *string
	}{
		{"missing current password", nil},
		{"wrong current password", str("Wrong12345")},
		{"empty current password", str("")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := selfUser(t)
			uc, repo := newUC(u)

			_, err := uc.PatchSelf(context.Background(), u.ID,
				UserSelfUpdateDTO{Password: str("NewPassword1"), CurrentPassword: tc.current}, nil)

			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed || ae.Kind != apperr.KindInvalid {
				t.Fatalf("err = %v, want a VALIDATION_FAILED error", err)
			}
			if len(ae.Details) != 1 || ae.Details[0].Field != "current_password" {
				t.Errorf("details = %+v, want one detail for current_password", ae.Details)
			}
			if ae.Kind == apperr.KindUnauthorized {
				t.Error("must not be an authentication error")
			}
			if repo.users[u.ID].Password != u.Password {
				t.Error("password was changed despite the refusal")
			}
		})
	}
}

func TestPatchSelf_CorrectCurrentPasswordChangesIt(t *testing.T) {
	u := selfUser(t)
	uc, repo := newUC(u)

	if _, err := uc.PatchSelf(context.Background(), u.ID,
		UserSelfUpdateDTO{Password: str("NewPassword1"), CurrentPassword: str(selfPassword)}, nil); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.users[u.ID].Password), []byte("NewPassword1")) != nil {
		t.Error("new password was not stored")
	}
}

func TestPatchSelf_NilIDIsInvalidID(t *testing.T) {
	uc, _ := newUC()
	if _, err := uc.PatchSelf(context.Background(), uuid.Nil(), UserSelfUpdateDTO{}, nil); !errors.Is(err, apperr.ErrInvalidID) {
		t.Fatalf("err = %v, want ErrInvalidID", err)
	}
}
