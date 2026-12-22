package usecase

import (
	"context"
	"errors"
	"testing"

	authdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/auth/domain"
	userdomain "github.com/jaman-bala/Gin-Admin/backend/internal/modules/user/domain"

	"golang.org/x/crypto/bcrypt"
)

func init() {
	// dummyHash is compared on every unknown-account login; at production cost
	// that makes the throttling tests needlessly slow.
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-timing-equalizer"), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	dummyHash = string(h)
}

func tryLogin(e *env, identifier, password string) error {
	_, err := e.uc.Login(context.Background(), LoginRequestDTO{Login: identifier, Password: password})
	return err
}

func TestLogin_AccountLockedAfterTooManyFailures(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, u)

	for i := int64(0); i < accountMaxFailures; i++ {
		if err := tryLogin(e, u.Phone, "wrong"); !errors.Is(err, authdomain.ErrInvalidCredentials) {
			t.Fatalf("guess %d: err = %v, want ErrInvalidCredentials", i+1, err)
		}
	}

	// Budget spent: even the CORRECT password is refused, and further guesses
	// get the throttling answer rather than another credential check.
	if err := tryLogin(e, u.Phone, testPassword); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("correct password while locked: err = %v, want ErrTooManyAttempts", err)
	}
	if err := tryLogin(e, u.Phone, "wrong"); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("guess while locked: err = %v, want ErrTooManyAttempts", err)
	}
}

// The original bypass: a successful login must not erase the failure count.
// Here the attacker owns a valid account of their own and interleaves it with
// guesses against the victim, spread over the same budget key space they can reach.
func TestLogin_SuccessDoesNotRefundFailures(t *testing.T) {
	victim := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, victim)

	guesses := 0
	for round := 0; round < 100; round++ {
		err := tryLogin(e, victim.Phone, "wrong")
		if errors.Is(err, authdomain.ErrTooManyAttempts) {
			break
		}
		guesses++
		// the victim's own legitimate success in between must not help the attacker either
		if err := tryLogin(e, victim.Phone, testPassword); err == nil {
			continue
		}
	}
	if guesses > int(accountMaxFailures) {
		t.Fatalf("%d wrong guesses were allowed, limit is %d: successes are resetting the counter", guesses, accountMaxFailures)
	}
}

func TestLogin_SuccessesAloneNeverLockAnAccount(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, u)

	for i := 0; i < int(accountMaxFailures)*3; i++ {
		if err := tryLogin(e, u.Phone, testPassword); err != nil {
			t.Fatalf("successful login %d failed: %v", i+1, err)
		}
	}
}

func TestLogin_LimitIsPerAccount(t *testing.T) {
	a := newUser(t, "+996500500500", userdomain.RoleUser, true)
	b := newUser(t, "+996500500501", userdomain.RoleUser, true)
	e := newEnv(t, nil, a, b)

	for i := int64(0); i <= accountMaxFailures; i++ {
		_ = tryLogin(e, a.Phone, "wrong")
	}
	if err := tryLogin(e, b.Phone, testPassword); err != nil {
		t.Fatalf("another account must be unaffected: %v", err)
	}
}

// A 429 must not reveal whether an account exists: unknown numbers are
// throttled exactly like real ones.
func TestLogin_UnknownPhoneIsThrottledToo(t *testing.T) {
	e := newEnv(t, nil)
	const ghost = "+996700000000"

	for i := int64(0); i < accountMaxFailures; i++ {
		if err := tryLogin(e, ghost, "x"); !errors.Is(err, authdomain.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: err = %v, want ErrInvalidCredentials", i+1, err)
		}
	}
	if err := tryLogin(e, ghost, "x"); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("err = %v, want ErrTooManyAttempts (same behaviour as for a real account)", err)
	}
}

// "+996..." and "996..." are the same account: they must share one budget,
// otherwise a formatting change doubles the attacker's guesses.
func TestLogin_PhoneFormatsShareOneBudget(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, u)

	for i := int64(0); i < accountMaxFailures; i++ {
		phone := "+996500500500"
		if i%2 == 1 {
			phone = "996 500-500 500"
		}
		_ = tryLogin(e, phone, "wrong")
	}
	if err := tryLogin(e, "996500500500", "wrong"); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("err = %v, want ErrTooManyAttempts: formats must not get separate budgets", err)
	}
}

// One account, two identifiers, one budget: keyed by what the client typed,
// an attacker could alternate email and phone to double the guesses.
func TestLogin_EmailAndPhoneShareOneBudget(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	u.Email = "victim@example.com"
	e := newEnv(t, nil, u)

	for i := int64(0); i < accountMaxFailures; i++ {
		identifier := "Victim@Example.com"
		if i%2 == 1 {
			identifier = "996 500 500 500"
		}
		if err := tryLogin(e, identifier, "wrong"); !errors.Is(err, authdomain.ErrInvalidCredentials) {
			t.Fatalf("guess %d via %q: err = %v, want ErrInvalidCredentials", i+1, identifier, err)
		}
	}
	for _, identifier := range []string{u.Phone, u.Email} {
		if err := tryLogin(e, identifier, testPassword); !errors.Is(err, authdomain.ErrTooManyAttempts) {
			t.Errorf("via %q after the shared budget is spent: err = %v, want ErrTooManyAttempts", identifier, err)
		}
	}
	want := "rate_limit:login:account:" + u.ID.String()
	if len(e.limiter.n) != 1 || e.limiter.n[want] == 0 {
		t.Errorf("limiter keys = %v, want only %q", e.limiter.n, want)
	}
}

// Failures via email alone count against a later attempt via phone.
func TestLogin_FailuresViaEmailCountAgainstPhone(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	u.Email = "victim@example.com"
	e := newEnv(t, nil, u)

	for i := int64(0); i < accountMaxFailures; i++ {
		_ = tryLogin(e, u.Email, "wrong")
	}
	if err := tryLogin(e, u.Phone, "wrong"); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("err = %v, want ErrTooManyAttempts", err)
	}
}

// Identifiers that match no account are throttled under a key built from the
// kind and the normalized value, never from an account id.
func TestLogin_UnknownIdentifiersUseUnknownKey(t *testing.T) {
	e := newEnv(t, nil)
	_ = tryLogin(e, "Ghost@Example.com", "x")
	_ = tryLogin(e, "996 700 000 000", "x")

	for _, key := range []string{"rate_limit:login:unknown:email:ghost@example.com", "rate_limit:login:unknown:phone:+996700000000"} {
		if e.limiter.n[key] != 1 {
			t.Errorf("counter %q = %d, want 1 (all: %v)", key, e.limiter.n[key], e.limiter.n)
		}
	}
	if len(e.limiter.n) != 2 {
		t.Errorf("limiter keys = %v, want exactly the two unknown keys", e.limiter.n)
	}
}

func TestLogin_UnknownEmailIsThrottledToo(t *testing.T) {
	e := newEnv(t, nil)
	for i := int64(0); i < accountMaxFailures; i++ {
		if err := tryLogin(e, "ghost@example.com", "x"); !errors.Is(err, authdomain.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: err = %v, want ErrInvalidCredentials", i+1, err)
		}
	}
	if err := tryLogin(e, "GHOST@example.com", "x"); !errors.Is(err, authdomain.ErrTooManyAttempts) {
		t.Fatalf("err = %v, want ErrTooManyAttempts (same behaviour as for a real account)", err)
	}
}

func TestLogin_SuccessReleasesTheSlot(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	u.Email = "user@example.com"
	e := newEnv(t, nil, u)

	_ = tryLogin(e, u.Email, "wrong") // one failure stays counted
	if err := tryLogin(e, u.Phone, testPassword); err != nil {
		t.Fatal(err)
	}
	key := "rate_limit:login:account:" + u.ID.String()
	if got := e.limiter.n[key]; got != 1 {
		t.Errorf("counter = %d, want 1: the success gives its own slot back and keeps the earlier failure", got)
	}
}

func TestLogin_BlockedAccountSpendsBudget(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, false)
	u.Email = "blocked@example.com"
	e := newEnv(t, nil, u)

	if err := tryLogin(e, u.Email, testPassword); !errors.Is(err, userdomain.ErrAccountBlocked) {
		t.Fatalf("err = %v, want ErrAccountBlocked", err)
	}
	if got := e.limiter.n["rate_limit:login:account:"+u.ID.String()]; got != 1 {
		t.Errorf("counter = %d, want 1: only a success releases the slot", got)
	}
}

func TestLogin_LimiterOutageFailsOpen(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, u)
	u.Email = "user@example.com"
	e.users.byEmail[u.Email] = u
	e.limiter.incErr = errors.New("redis down")

	for _, identifier := range []string{u.Phone, u.Email} {
		if err := tryLogin(e, identifier, testPassword); err != nil {
			t.Fatalf("via %q: a Redis outage must not lock everyone out: %v", identifier, err)
		}
	}
}

func TestLogin_ReleaseFailureDoesNotFailAValidLogin(t *testing.T) {
	u := newUser(t, "+996500500500", userdomain.RoleUser, true)
	e := newEnv(t, nil, u)
	e.limiter.relErr = errors.New("redis down")

	if err := tryLogin(e, u.Phone, testPassword); err != nil {
		t.Fatalf("login failed because the slot could not be released: %v", err)
	}
}
