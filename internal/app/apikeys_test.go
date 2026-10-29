package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func newAPIKeys(t *testing.T) (*app.APIKeys, *store.Store) {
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

	return app.NewAPIKeys(db, func() time.Time { return now }), db
}

func TestAnAPIKeyIsShownOnceAndOnlyItsHashIsKept(t *testing.T) {
	t.Parallel()
	keys, db := newAPIKeys(t)
	ctx := context.Background()

	key, token, err := keys.Create(ctx, "MediaHub")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if !strings.HasPrefix(token, "srr_") || len(token) < 40 || !strings.HasPrefix(token, key.Prefix) {
		t.Errorf("token = %q, key = %+v, want a long token that starts with the prefix shown", token, key)
	}
	listed, err := keys.List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Name != "MediaHub" || strings.Contains(listed[0].Prefix, token[12:]) {
		t.Fatalf("List() = %+v, %v, want the key with its prefix only", listed, err)
	}
	if _, found, _ := db.APIKeyByHash(ctx, token); found {
		t.Error("the token itself is stored, want only its hash")
	}

	if ok, err := keys.Authenticate(ctx, token); err != nil || !ok {
		t.Errorf("Authenticate(token) = %v, %v, want true", ok, err)
	}
	if ok, _ := keys.Authenticate(ctx, token+"x"); ok {
		t.Error("Authenticate() accepted a wrong token")
	}
	if ok, _ := keys.Authenticate(ctx, ""); ok {
		t.Error("Authenticate() accepted an empty token")
	}
	if listed, _ := keys.List(ctx); listed[0].LastUsedAt.IsZero() {
		t.Error("lastUsedAt is empty after the key was used")
	}

	if _, _, err := keys.Create(ctx, "mediahub"); !errors.Is(err, core.ErrAPIKeyExists) {
		t.Errorf("Create() with the same name error = %v, want ErrAPIKeyExists", err)
	}
	if _, _, err := keys.Create(ctx, "  "); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Create() without a name error = %v, want ErrInvalid", err)
	}
}

func TestARevokedKeyOpensNothingAndTheLastOneReleasesTheLock(t *testing.T) {
	t.Parallel()
	keys, _ := newAPIKeys(t)
	ctx := context.Background()

	if err := keys.SetEnforced(ctx, true); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetEnforced() without a key error = %v, want ErrInvalid", err)
	}
	key, token, err := keys.Create(ctx, "MediaHub")
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.SetEnforced(ctx, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := keys.Enforced(ctx); !on {
		t.Fatal("Enforced() = false, want true")
	}

	if err := keys.Revoke(ctx, key.ID); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}

	if ok, _ := keys.Authenticate(ctx, token); ok {
		t.Error("Authenticate() accepted a revoked key")
	}
	if on, _ := keys.Enforced(ctx); on {
		t.Error("Enforced() = true with no key left, want it released")
	}
	if err := keys.Revoke(ctx, key.ID); !errors.Is(err, core.ErrAPIKeyNotFound) {
		t.Errorf("Revoke() twice error = %v, want ErrAPIKeyNotFound", err)
	}
}
