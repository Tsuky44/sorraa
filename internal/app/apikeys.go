package app

import (
	"context"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// enforceSetting holds "1" while the API refuses calls without a key from
// beyond the machine it runs on.
const enforceSetting = "api.enforce"

// touchEvery bounds how often the use of a key is written down.
const touchEvery = time.Minute

// APIKeyStore is the port to the API keys and to the setting that makes them
// compulsory.
type APIKeyStore interface {
	CreateAPIKey(ctx context.Context, key core.APIKey, hash string) (core.APIKey, error)
	APIKeys(ctx context.Context) ([]core.APIKey, error)
	APIKeyByHash(ctx context.Context, hash string) (core.APIKey, bool, error)
	TouchAPIKey(ctx context.Context, id int64, at time.Time) error
	DeleteAPIKey(ctx context.Context, id int64) error
	CountAPIKeys(ctx context.Context) (int, error)
	CountAccounts(ctx context.Context) (int, error)
	SettingStore
}

// APIKeys is the use cases around the keys tools talk to the API with
// (API-01, NF-04, ADR 0023).
type APIKeys struct {
	store APIKeyStore
	now   func() time.Time
}

// NewAPIKeys wires the API key use cases to their ports.
func NewAPIKeys(store APIKeyStore, now func() time.Time) *APIKeys {
	return &APIKeys{store: store, now: now}
}

// Create makes a key. The token comes back once: only its hash is kept.
func (a *APIKeys) Create(ctx context.Context, name string) (core.APIKey, string, error) {
	token, key, hash, err := core.NewAPIKey(name, a.now())
	if err != nil {
		return core.APIKey{}, "", err
	}
	created, err := a.store.CreateAPIKey(ctx, key, hash)
	if err != nil {
		return core.APIKey{}, "", fmt.Errorf("create API key %q: %w", key.Name, err)
	}

	return created, token, nil
}

// List returns the keys by name.
func (a *APIKeys) List(ctx context.Context) ([]core.APIKey, error) {
	keys, err := a.store.APIKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("list API keys: %w", err)
	}

	return keys, nil
}

// Revoke forgets a key. Without any key or account left the API stops asking
// for one, so that nobody is locked out.
func (a *APIKeys) Revoke(ctx context.Context, id int64) error {
	if err := a.store.DeleteAPIKey(ctx, id); err != nil {
		return fmt.Errorf("revoke API key %d: %w", id, err)
	}
	left, err := a.store.CountAPIKeys(ctx)
	if err != nil {
		return err
	}
	accounts, err := a.store.CountAccounts(ctx)
	if err != nil {
		return err
	}
	if left == 0 && accounts == 0 {
		return a.store.SetSetting(ctx, enforceSetting, "0")
	}

	return nil
}

// Authenticate reports whether a token is the one of a key, and writes down
// that the key was used.
func (a *APIKeys) Authenticate(ctx context.Context, token string) (bool, error) {
	_, found, err := a.Identify(ctx, token)

	return found, err
}

// Identify is Authenticate that also returns the key the token is the one
// of.
func (a *APIKeys) Identify(ctx context.Context, token string) (core.APIKey, bool, error) {
	if token == "" {
		return core.APIKey{}, false, nil
	}
	key, found, err := a.store.APIKeyByHash(ctx, core.HashAPIKey(token))
	if err != nil || !found {
		return core.APIKey{}, false, err
	}
	if now := a.now(); now.Sub(key.LastUsedAt) >= touchEvery {
		if err := a.store.TouchAPIKey(ctx, key.ID, now); err != nil {
			return core.APIKey{}, false, err
		}
	}

	return key, true, nil
}

// Enforced reports whether calls from beyond the local machine need a key.
func (a *APIKeys) Enforced(ctx context.Context) (bool, error) {
	value, found, err := a.store.Setting(ctx, enforceSetting)
	if err != nil {
		return false, fmt.Errorf("read the API access: %w", err)
	}

	return found && value == "1", nil
}

// SetEnforced makes a key or a sign-in compulsory beyond the local machine,
// or not. It takes at least one key or one account to do so.
func (a *APIKeys) SetEnforced(ctx context.Context, enforced bool) error {
	if enforced {
		keys, err := a.store.CountAPIKeys(ctx)
		if err != nil {
			return err
		}
		accounts, err := a.store.CountAccounts(ctx)
		if err != nil {
			return err
		}
		if keys == 0 && accounts == 0 {
			return fmt.Errorf("%w: make an API key or an account before requiring one", core.ErrInvalid)
		}
	}
	value := "0"
	if enforced {
		value = "1"
	}
	if err := a.store.SetSetting(ctx, enforceSetting, value); err != nil {
		return fmt.Errorf("write the API access: %w", err)
	}

	return nil
}
