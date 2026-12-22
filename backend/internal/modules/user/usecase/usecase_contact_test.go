package usecase

import (
	"context"
	"errors"
	"testing"

	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

	"uuid"
)

// assertContactRequired checks the "no identifier left" validation error:
// one detail for email and one for phone, both "required".
func assertContactRequired(t *testing.T, err error) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed || ae.Kind != apperr.KindInvalid {
		t.Fatalf("err = %v, want VALIDATION_FAILED", err)
	}
	got := map[string]string{}
	for _, d := range ae.Details {
		got[d.Field] = d.Code
	}
	if len(got) != 2 || got["email"] != "required" || got["phone"] != "required" {
		t.Errorf("details = %+v, want email:required and phone:required", ae.Details)
	}
}

func createReq(email, phone string) UserRequestDTO {
	return UserRequestDTO{FirstName: "A", LastName: "B", Password: "Password123", Email: email, Phone: phone, Role: "user"}
}

var adminActor = Actor{ID: uuid.NewV7(), Role: userdomain.RoleAdmin}

func TestCreate_Contacts(t *testing.T) {
	tests := []struct {
		name             string
		email, phone     string
		wantEmail, wantP string
	}{
		{"email only", "only@example.com", "", "only@example.com", ""},
		{"phone only", "", "+996500111222", "", "+996500111222"},
		{"both", "both@example.com", "+996500111223", "both@example.com", "+996500111223"},
		{"email is normalized to lower-case", "  Mixed@Example.COM ", "", "mixed@example.com", ""},
		{"phone is normalized", "", "996 500-111 224", "", "+996500111224"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc, repo := newUC()
			dto, err := uc.Create(context.Background(), adminActor, createReq(tc.email, tc.phone), nil)
			if err != nil {
				t.Fatal(err)
			}
			if dto.Email != tc.wantEmail || dto.Phone != tc.wantP {
				t.Errorf("response email/phone = %q/%q, want %q/%q", dto.Email, dto.Phone, tc.wantEmail, tc.wantP)
			}
			stored := repo.users[dto.ID]
			if stored.Email != tc.wantEmail || stored.Phone != tc.wantP {
				t.Errorf("stored email/phone = %q/%q, want %q/%q", stored.Email, stored.Phone, tc.wantEmail, tc.wantP)
			}
		})
	}
}

// The DTO tags require one identifier; the use case enforces it again for
// callers that skip HTTP binding.
func TestCreate_NeitherEmailNorPhoneIsRejected(t *testing.T) {
	uc, repo := newUC()
	for _, req := range []UserRequestDTO{createReq("", ""), createReq("   ", " - ")} {
		_, err := uc.Create(context.Background(), adminActor, req, nil)
		assertContactRequired(t, err)
	}
	if len(repo.users) != 0 {
		t.Errorf("nothing may be stored, got %d users", len(repo.users))
	}
}

func TestCreate_DuplicateContacts(t *testing.T) {
	existing := person(userdomain.RoleUser, true)
	existing.Email = "taken@example.com"
	existing.Phone = "+996500999000"

	tests := []struct {
		name    string
		req     UserRequestDTO
		wantErr error
	}{
		{"same email", createReq("taken@example.com", ""), userdomain.ErrEmailAlreadyExists},
		{"same email in another case", createReq("TAKEN@Example.com", ""), userdomain.ErrEmailAlreadyExists},
		{"same phone", createReq("", "+996500999000"), userdomain.ErrPhoneAlreadyExists},
		{"same phone in another format", createReq("", "996 500 999 000"), userdomain.ErrPhoneAlreadyExists},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc, _ := newUC(existing)
			if _, err := uc.Create(context.Background(), adminActor, tc.req, nil); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestPatch_Contacts(t *testing.T) {
	t.Run("clearing the phone is allowed while an email remains", func(t *testing.T) {
		u := person(userdomain.RoleUser, true)
		u.Email = "keep@example.com"
		uc, repo := newUC(u)
		dto, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{Phone: str("")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if dto.Phone != "" || repo.users[u.ID].Phone != "" || repo.users[u.ID].Email != "keep@example.com" {
			t.Errorf("got %+v, want phone cleared and email kept", repo.users[u.ID])
		}
	})
	t.Run("clearing the last identifier is rejected", func(t *testing.T) {
		u := person(userdomain.RoleUser, true) // phone only
		uc, repo := newUC(u)
		_, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{Phone: str("")}, nil)
		assertContactRequired(t, err)
		if repo.users[u.ID].Phone != u.Phone {
			t.Error("phone was cleared despite the refusal")
		}
	})
	t.Run("clearing both at once is rejected", func(t *testing.T) {
		u := person(userdomain.RoleUser, true)
		u.Email = "x@example.com"
		uc, _ := newUC(u)
		_, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{Email: str(""), Phone: str("")}, nil)
		assertContactRequired(t, err)
	})
	t.Run("email is normalized", func(t *testing.T) {
		u := person(userdomain.RoleUser, true)
		uc, repo := newUC(u)
		if _, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{Email: str(" New@Example.COM ")}, nil); err != nil {
			t.Fatal(err)
		}
		if got := repo.users[u.ID].Email; got != "new@example.com" {
			t.Errorf("stored email = %q", got)
		}
	})
	t.Run("an absent field keeps the stored value", func(t *testing.T) {
		u := person(userdomain.RoleUser, true)
		u.Email = "keep@example.com"
		uc, repo := newUC(u)
		if _, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{FirstName: str("x")}, nil); err != nil {
			t.Fatal(err)
		}
		if got := repo.users[u.ID]; got.Email != "keep@example.com" || got.Phone != u.Phone {
			t.Errorf("identifiers changed: %+v", got)
		}
	})
	t.Run("taking another user's email is a conflict", func(t *testing.T) {
		u, other := person(userdomain.RoleUser, true), person(userdomain.RoleUser, true)
		other.Email = "other@example.com"
		uc, _ := newUC(u, other)
		_, err := uc.Patch(context.Background(), adminActor, u.ID, UserUpdateDTO{Email: str("Other@example.com")}, nil)
		if !errors.Is(err, userdomain.ErrEmailAlreadyExists) {
			t.Fatalf("err = %v, want ErrEmailAlreadyExists", err)
		}
	})
}

// Update DTOs have no tags on email/phone, so the use case checks the syntax
// of non-empty values; "" is a clear, not a syntax error.
func TestPatch_InvalidContactsAreRejected(t *testing.T) {
	tests := []struct {
		name      string
		req       UserUpdateDTO
		wantField string
		wantCode  string
	}{
		{"invalid email", UserUpdateDTO{Email: str("bad")}, "email", "email"},
		{"display-name email", UserUpdateDTO{Email: str("Bob <b@x.y>")}, "email", "email"},
		{"invalid phone", UserUpdateDTO{Phone: str("abc")}, "phone", "e164"},
		{"too short phone", UserUpdateDTO{Phone: str("+12345")}, "phone", "e164"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := person(userdomain.RoleUser, true)
			u.Email = "keep@example.com"
			uc, repo := newUC(u)
			for name, call := range map[string]func() error{
				"admin": func() error {
					_, err := uc.Patch(context.Background(), adminActor, u.ID, tc.req, nil)
					return err
				},
				"self": func() error {
					_, err := uc.PatchSelf(context.Background(), u.ID, UserSelfUpdateDTO{Email: tc.req.Email, Phone: tc.req.Phone}, nil)
					return err
				},
			} {
				err := call()
				var ae *apperr.Error
				if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed {
					t.Fatalf("%s: err = %v, want VALIDATION_FAILED", name, err)
				}
				if len(ae.Details) != 1 || ae.Details[0].Field != tc.wantField || ae.Details[0].Code != tc.wantCode {
					t.Errorf("%s: details = %+v, want %s/%s", name, ae.Details, tc.wantField, tc.wantCode)
				}
			}
			if got := repo.users[u.ID]; got.Email != "keep@example.com" || got.Phone != u.Phone {
				t.Errorf("user changed despite the refusal: %+v", got)
			}
		})
	}
}

// Create's tags check the syntax too, but the use case applies the stricter
// domain rules so every stored identifier is usable for login.
func TestCreate_InvalidContactsAreRejected(t *testing.T) {
	uc, repo := newUC()
	for _, req := range []UserRequestDTO{
		createReq(`"a b"@x.y`, ""),
		createReq("not-an-email", ""),
		createReq("a@", ""),
		createReq("ж@example.com", ""), // ASCII only, see ValidEmail
		createReq("", "+12"),
		createReq("", "abc"),
	} {
		_, err := uc.Create(context.Background(), adminActor, req, nil)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed || len(ae.Details) != 1 {
			t.Errorf("%+v: err = %v, want one validation detail", req, err)
		}
	}
	if len(repo.users) != 0 {
		t.Errorf("nothing may be stored, got %d", len(repo.users))
	}
}

func TestPatchSelf_Contacts(t *testing.T) {
	t.Run("clearing the last identifier is rejected", func(t *testing.T) {
		u := selfUser(t)
		uc, repo := newUC(u)
		_, err := uc.PatchSelf(context.Background(), u.ID, UserSelfUpdateDTO{Phone: str("")}, nil)
		assertContactRequired(t, err)
		if repo.users[u.ID].Phone != u.Phone {
			t.Error("phone was cleared despite the refusal")
		}
	})
	t.Run("adding an email and clearing the phone in one request", func(t *testing.T) {
		u := selfUser(t)
		uc, repo := newUC(u)
		dto, err := uc.PatchSelf(context.Background(), u.ID, UserSelfUpdateDTO{Email: str("Me@Example.com"), Phone: str("")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if dto.Email != "me@example.com" || dto.Phone != "" || repo.users[u.ID].Email != "me@example.com" {
			t.Errorf("got %+v", repo.users[u.ID])
		}
	})
}
