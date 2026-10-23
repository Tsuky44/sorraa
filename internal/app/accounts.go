package app

import (
	"context"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// sessionLength is how long a sign-in lasts.
const sessionLength = 30 * 24 * time.Hour

// AccountStore is the port to the accounts and their sessions.
type AccountStore interface {
	CountAccounts(ctx context.Context) (int, error)
	CreateFirstAccount(ctx context.Context, account core.Account, hash, settingKey, settingValue string) (core.Account, error)
	AccountByUsername(ctx context.Context, username string) (core.Account, string, bool, error)
	CreateSession(ctx context.Context, accountID int64, tokenHash string, createdAt, expiresAt time.Time) error
	SessionLive(ctx context.Context, tokenHash string, at time.Time) (bool, error)
	DeleteSession(ctx context.Context, tokenHash string) error
}

// Session is a sign-in: the token the browser carries, and when it ends.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Accounts is the use cases around the people who sign in to the interface
// (NF-04, ADR 0024).
type Accounts struct {
	store AccountStore
	now   func() time.Time
	// unknownHash is checked when a username matches no account, so that
	// the answer takes as long as for a wrong password.
	unknownHash string
}

// NewAccounts wires the account use cases to their ports.
func NewAccounts(store AccountStore, now func() time.Time) (*Accounts, error) {
	hash, err := hashPassword("no such account")
	if err != nil {
		return nil, err
	}

	return &Accounts{store: store, now: now, unknownHash: hash}, nil
}

// Exists reports whether there is an account.
func (a *Accounts) Exists(ctx context.Context) (bool, error) {
	count, err := a.store.CountAccounts(ctx)
	if err != nil {
		return false, fmt.Errorf("count accounts: %w", err)
	}

	return count > 0, nil
}

// Setup makes the first account, turns the requirement of a session or a key
// on, and signs the account in. It returns core.ErrAccountExists once there
// is an account.
func (a *Accounts) Setup(ctx context.Context, username, password string) (Session, error) {
	username, err := core.ValidateCredentials(username, password)
	if err != nil {
		return Session{}, err
	}
	exists, err := a.Exists(ctx)
	if err != nil {
		return Session{}, err
	}
	if exists {
		return Session{}, core.ErrAccountExists
	}
	hash, err := hashPassword(password)
	if err != nil {
		return Session{}, err
	}
	account, err := a.store.CreateFirstAccount(ctx, core.Account{Username: username, CreatedAt: a.now().UTC()}, hash, enforceSetting, "1")
	if err != nil {
		return Session{}, fmt.Errorf("create the first account: %w", err)
	}

	return a.open(ctx, account.ID)
}

// Login signs an account in. A wrong username and a wrong password are the
// same error, core.ErrInvalidCredentials.
func (a *Accounts) Login(ctx context.Context, username, password string) (Session, error) {
	account, hash, found, err := a.store.AccountByUsername(ctx, username)
	if err != nil {
		return Session{}, fmt.Errorf("find the account: %w", err)
	}
	if !found {
		hash = a.unknownHash
	}
	if !checkPassword(password, hash) || !found {
		return Session{}, core.ErrInvalidCredentials
	}

	return a.open(ctx, account.ID)
}

// Logout ends a session; one that is not there is no error.
func (a *Accounts) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if err := a.store.DeleteSession(ctx, core.HashAPIKey(token)); err != nil {
		return fmt.Errorf("end the session: %w", err)
	}

	return nil
}

// Authenticate reports whether a token is the one of a session that has not
// run out.
func (a *Accounts) Authenticate(ctx context.Context, token string) (bool, error) {
	if token == "" {
		return false, nil
	}
	live, err := a.store.SessionLive(ctx, core.HashAPIKey(token), a.now())
	if err != nil {
		return false, fmt.Errorf("read the session: %w", err)
	}

	return live, nil
}

func (a *Accounts) open(ctx context.Context, accountID int64) (Session, error) {
	token, err := core.NewSessionToken()
	if err != nil {
		return Session{}, err
	}
	now := a.now().UTC()
	expires := now.Add(sessionLength)
	if err := a.store.CreateSession(ctx, accountID, core.HashAPIKey(token), now, expires); err != nil {
		return Session{}, fmt.Errorf("open a session: %w", err)
	}

	return Session{Token: token, ExpiresAt: expires}, nil
}
