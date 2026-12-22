package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	goose "github.com/pressly/goose/v3"
	"uuid"
)

// Integration tests against a real PostgreSQL (POSTGRES_TEST_DSN). Each test
// gets its own throw-away database: they assert on uniqueness and on what
// SeedSuperuser finds, so rows left by other tests would make them flaky.
func newIsolatedDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN not set; skipping PostgreSQL integration test")
	}
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	name := "userrepotest_" + uuid.NewV7().String()[24:]
	if _, err := admin.Exec(fmt.Sprintf(`CREATE DATABASE %q`, name)); err != nil {
		_ = admin.Close()
		t.Skipf("cannot create a throw-away database (needs CREATEDB): %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, name))
		_ = admin.Close()
	})

	dbDSN := regexp.MustCompile(`dbname=\S+`).ReplaceAllString(dsn, "dbname="+name)
	db, err := sqlx.Connect("postgres", dbDSN)
	if err != nil {
		t.Fatalf("connect to %s: %v", name, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db.DB, "../../../../migrations"); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	return db
}

func newEntity(email, phone string) *userdomain.User {
	now := time.Now()
	return &userdomain.User{
		ID: uuid.NewV7(), Email: email, Phone: phone, Password: "x",
		Role: userdomain.RoleUser, IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
}

func mustCreate(t *testing.T, repo userdomain.Repository, email, phone string) *userdomain.User {
	t.Helper()
	u := newEntity(email, phone)
	if err := repo.Create(context.Background(), u); err != nil {
		t.Fatalf("create %q/%q: %v", email, phone, err)
	}
	stored, err := repo.GetID(context.Background(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func isContactRequired(err error) bool {
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeValidationFailed || len(ae.Details) != 2 {
		return false
	}
	return ae.Details[0].Field == "email" && ae.Details[1].Field == "phone"
}

func TestUserRepository_ContactUniqueness(t *testing.T) {
	db := newIsolatedDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	mustCreate(t, repo, "taken@example.com", "+996500000001")

	t.Run("email is unique among live rows", func(t *testing.T) {
		if err := repo.Create(ctx, newEntity("taken@example.com", "")); !errors.Is(err, userdomain.ErrEmailAlreadyExists) {
			t.Fatalf("err = %v, want ErrEmailAlreadyExists", err)
		}
	})
	t.Run("phone is unique among live rows", func(t *testing.T) {
		if err := repo.Create(ctx, newEntity("", "+996500000001")); !errors.Is(err, userdomain.ErrPhoneAlreadyExists) {
			t.Fatalf("err = %v, want ErrPhoneAlreadyExists", err)
		}
	})
	t.Run("several users without an email", func(t *testing.T) {
		mustCreate(t, repo, "", "+996500000002")
		mustCreate(t, repo, "", "+996500000003")
	})
	t.Run("several users without a phone", func(t *testing.T) {
		mustCreate(t, repo, "a@example.com", "")
		mustCreate(t, repo, "b@example.com", "")
	})
	t.Run("a soft-deleted user's email and phone can be reused", func(t *testing.T) {
		old := mustCreate(t, repo, "reuse@example.com", "+996500000004")
		if err := repo.Delete(ctx, old.ID); err != nil {
			t.Fatal(err)
		}
		mustCreate(t, repo, "reuse@example.com", "+996500000004")
	})
	t.Run("Patch maps both indexes", func(t *testing.T) {
		u := mustCreate(t, repo, "patch@example.com", "+996500000005")
		u.Email = "taken@example.com"
		if err := repo.Patch(ctx, u); !errors.Is(err, userdomain.ErrEmailAlreadyExists) {
			t.Fatalf("email: err = %v, want ErrEmailAlreadyExists", err)
		}
		u.Email, u.Phone = "patch@example.com", "+996500000001"
		if err := repo.Patch(ctx, u); !errors.Is(err, userdomain.ErrPhoneAlreadyExists) {
			t.Fatalf("phone: err = %v, want ErrPhoneAlreadyExists", err)
		}
	})
	t.Run("PatchFields maps both indexes", func(t *testing.T) {
		u := mustCreate(t, repo, "fields@example.com", "+996500000006")
		if err := repo.PatchFields(ctx, u.ID, userdomain.PatchData{"email": "taken@example.com"}); !errors.Is(err, userdomain.ErrEmailAlreadyExists) {
			t.Fatalf("email: err = %v, want ErrEmailAlreadyExists", err)
		}
		if err := repo.PatchFields(ctx, u.ID, userdomain.PatchData{"phone": "+996500000001"}); !errors.Is(err, userdomain.ErrPhoneAlreadyExists) {
			t.Fatalf("phone: err = %v, want ErrPhoneAlreadyExists", err)
		}
	})
}

// The CHECK is the last line of defence behind the use cases' own rule; the
// repository maps it to the same validation error.
func TestUserRepository_NoContactViolatesCheck(t *testing.T) {
	db := newIsolatedDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	if err := repo.Create(ctx, newEntity("", "")); !isContactRequired(err) {
		t.Fatalf("Create: err = %v, want the contact-required validation error", err)
	}
	u := mustCreate(t, repo, "", "+996500000010")
	u.Phone = ""
	if err := repo.Patch(ctx, u); !isContactRequired(err) {
		t.Fatalf("Patch: err = %v, want the contact-required validation error", err)
	}
	if err := repo.PatchFields(ctx, u.ID, userdomain.PatchData{"phone": ""}); !isContactRequired(err) {
		t.Fatalf("PatchFields: err = %v, want the contact-required validation error", err)
	}
}

// Only the application normalizes; the CHECK stops other writers from
// storing a case variant the unique index would not catch.
func TestUserRepository_UpperCaseEmailIsRejectedByTheDatabase(t *testing.T) {
	db := newIsolatedDB(t)
	_, err := db.Exec(`INSERT INTO users (email, password) VALUES ('Mixed@Example.com', 'x')`)
	if err == nil {
		t.Fatal("a mixed-case email must violate ck_users_email_lower")
	}
	// Not one of the mapped constraints: it must not be mislabelled.
	if mapped := mapWriteError(err); errors.Is(mapped, userdomain.ErrEmailAlreadyExists) || isContactRequired(mapped) {
		t.Errorf("mapWriteError(%v) = %v, want the raw error", err, mapped)
	}
}

func TestUserRepository_FindByEmail(t *testing.T) {
	db := newIsolatedDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	live := mustCreate(t, repo, "live@example.com", "")
	gone := mustCreate(t, repo, "gone@example.com", "")
	if err := repo.Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, repo, "", "+996500000020") // empty email must never match

	got, err := repo.FindByEmail(ctx, "live@example.com")
	if err != nil || got.ID != live.ID || got.Email != "live@example.com" || got.Version == 0 {
		t.Fatalf("FindByEmail(live) = %+v, %v", got, err)
	}
	for _, email := range []string{"gone@example.com", "nobody@example.com", ""} {
		if _, err := repo.FindByEmail(ctx, email); !errors.Is(err, userdomain.ErrUserNotFound) {
			t.Errorf("FindByEmail(%q): err = %v, want ErrUserNotFound", email, err)
		}
	}
	if _, err := repo.FindByPhone(ctx, ""); !errors.Is(err, userdomain.ErrUserNotFound) {
		t.Errorf("FindByPhone(\"\"): err = %v, want ErrUserNotFound (many rows have no phone)", err)
	}
}

func TestUserRepository_SearchAndSortByEmail(t *testing.T) {
	db := newIsolatedDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	mustCreate(t, repo, "zeta.searchme@example.com", "")
	mustCreate(t, repo, "alpha@example.com", "+996500000030")
	mustCreate(t, repo, "", "+996500000031")

	found, total, err := repo.GetWithFilters(ctx, userdomain.FilterParams{Page: 1, Limit: 10, Search: "searchme"})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(found) != 1 || found[0].Email != "zeta.searchme@example.com" {
		t.Fatalf("search by email: total=%d items=%+v", total, found)
	}

	sorted, _, err := repo.GetWithFilters(ctx, userdomain.FilterParams{Page: 1, Limit: 10, Sort: []paging.Sort{{Field: "email"}}})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, u := range sorted {
		order = append(order, u.Email)
	}
	if fmt.Sprint(order) != fmt.Sprint([]string{"", "alpha@example.com", "zeta.searchme@example.com"}) {
		t.Errorf("sort=email order = %q", order)
	}
}

func TestSeedSuperuser(t *testing.T) {
	ctx := context.Background()
	type row struct {
		Email string `db:"email"`
		Phone string `db:"phone"`
		Role  string `db:"role"`
	}
	tests := []struct {
		name        string
		email       string
		phone       string
		password    string
		wantRows    int
		wantEmail   string
		wantPhoneDB string
	}{
		{"email only", " Admin@Example.com ", "", "pw", 1, "admin@example.com", ""},
		{"phone only", "", "996 500 000 040", "pw", 1, "", "+996500000040"},
		{"both", "admin@example.com", "+996500000041", "pw", 1, "admin@example.com", "+996500000041"},
		{"no identifier skips", "", "", "pw", 0, "", ""},
		{"no password skips", "admin@example.com", "+996500000042", "", 0, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := newIsolatedDB(t)
			for run := 1; run <= 2; run++ { // the second run must be a no-op
				if err := SeedSuperuser(ctx, db, tc.email, tc.phone, tc.password); err != nil {
					t.Fatalf("run %d: %v", run, err)
				}
			}
			var rows []row
			if err := db.Select(&rows, `SELECT email, phone, role FROM users`); err != nil {
				t.Fatal(err)
			}
			if len(rows) != tc.wantRows {
				t.Fatalf("rows = %+v, want %d", rows, tc.wantRows)
			}
			if tc.wantRows == 1 && (rows[0].Email != tc.wantEmail || rows[0].Phone != tc.wantPhoneDB || rows[0].Role != "superuser") {
				t.Errorf("seeded %+v, want email %q phone %q superuser", rows[0], tc.wantEmail, tc.wantPhoneDB)
			}
		})
	}

	t.Run("an identifier held by another account blocks seeding", func(t *testing.T) {
		db := newIsolatedDB(t)
		mustCreate(t, NewUserRepository(db), "", "+996500000043")
		if err := SeedSuperuser(ctx, db, "new-admin@example.com", "+996500000043", "pw"); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.Get(&n, `SELECT COUNT(*) FROM users WHERE role = 'superuser'`); err != nil || n != 0 {
			t.Fatalf("superusers = %d (%v), want 0: ON CONFLICT DO NOTHING covers the phone index too", n, err)
		}
	})
}
