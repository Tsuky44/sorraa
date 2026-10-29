package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func newAccounts(t *testing.T, clock func() time.Time) (*app.Accounts, *app.APIKeys, *store.Store) {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	accounts, err := app.NewAccounts(db, clock)
	if err != nil {
		t.Fatal(err)
	}

	return accounts, app.NewAPIKeys(db, clock), db
}

func TestTheFirstAccountIsMadeOnceSignedInAndRequiresSignIn(t *testing.T) {
	t.Parallel()
	accounts, keys, db := newAccounts(t, func() time.Time { return now })
	ctx := context.Background()

	session, err := accounts.Setup(ctx, " mathis ", "correct horse")
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}
	if ok, err := accounts.Authenticate(ctx, session.Token); err != nil || !ok {
		t.Errorf("Authenticate(session) = %v, %v, want true", ok, err)
	}
	if _, hash, found, _ := db.AccountByUsername(ctx, "MATHIS"); !found || hash == "" || hash == "correct horse" {
		t.Errorf("stored hash = %q, found %v, want a hash of the password under a name matched without case", hash, found)
	}
	if enforced, _ := keys.Enforced(ctx); !enforced {
		t.Error("making the first account did not make a sign-in compulsory")
	}
	if _, err := accounts.Setup(ctx, "other", "correct horse"); !errors.Is(err, core.ErrAccountExists) {
		t.Errorf("a second Setup() error = %v, want ErrAccountExists", err)
	}
}

func TestAnAccountNeedsAValidNameAndPassword(t *testing.T) {
	t.Parallel()
	accounts, _, _ := newAccounts(t, func() time.Time { return now })

	if _, err := accounts.Setup(context.Background(), "", "short"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Setup() with nothing valid: error = %v, want ErrInvalid", err)
	}
}

func TestSigningInNeedsTheRightPasswordAndSigningOutEndsTheSession(t *testing.T) {
	t.Parallel()
	accounts, _, _ := newAccounts(t, func() time.Time { return now })
	ctx := context.Background()
	if _, err := accounts.Setup(ctx, "mathis", "correct horse"); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct{ username, password string }{
		"wrong password": {"mathis", "battery staple"},
		"unknown name":   {"nobody", "correct horse"},
	} {
		if _, err := accounts.Login(ctx, c.username, c.password); !errors.Is(err, core.ErrInvalidCredentials) {
			t.Errorf("%s: Login() error = %v, want ErrInvalidCredentials", name, err)
		}
	}
	session, err := accounts.Login(ctx, "Mathis", "correct horse")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if err := accounts.Logout(ctx, session.Token); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if ok, _ := accounts.Authenticate(ctx, session.Token); ok {
		t.Error("a session still works after Logout()")
	}
	if ok, _ := accounts.Authenticate(ctx, ""); ok {
		t.Error("Authenticate() accepted no token")
	}
}

func TestASessionRunsOut(t *testing.T) {
	t.Parallel()
	at := now
	accounts, _, _ := newAccounts(t, func() time.Time { return at })
	ctx := context.Background()
	session, err := accounts.Setup(ctx, "mathis", "correct horse")
	if err != nil {
		t.Fatal(err)
	}

	at = now.Add(29 * 24 * time.Hour)
	if ok, _ := accounts.Authenticate(ctx, session.Token); !ok {
		t.Error("the session ran out before 30 days")
	}
	at = now.Add(31 * 24 * time.Hour)
	if ok, _ := accounts.Authenticate(ctx, session.Token); ok {
		t.Error("the session lasts beyond 30 days")
	}
}

func TestAnAccountKeepsTheRequirementWhenTheLastKeyGoes(t *testing.T) {
	t.Parallel()
	accounts, keys, _ := newAccounts(t, func() time.Time { return now })
	ctx := context.Background()
	key, _, err := keys.Create(ctx, "MediaHub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Setup(ctx, "mathis", "correct horse"); err != nil {
		t.Fatal(err)
	}

	if err := keys.Revoke(ctx, key.ID); err != nil {
		t.Fatal(err)
	}
	if enforced, _ := keys.Enforced(ctx); !enforced {
		t.Error("revoking the last key released the requirement while an account remains")
	}
}
