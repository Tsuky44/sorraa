package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxAPIKeyNameLength = 100
	// apiKeyPrefix tells a sorraa key when it is found somewhere it should
	// not be.
	apiKeyPrefix = "srr_"
	// apiKeyShown is how much of a key a list shows.
	apiKeyShown = 8
)

// APIKey is what a tool presents to talk to the API (API-01). The key itself
// is not kept: only its hash is.
type APIKey struct {
	ID   int64
	Name string
	// Prefix is the beginning of the key, to tell keys apart.
	Prefix    string
	CreatedAt time.Time
	// LastUsedAt is the zero time for a key that was never used.
	LastUsedAt time.Time
}

// NewAPIKey makes a key of a name: the key to hand over once, and what to
// keep of it. It returns an error wrapping ErrInvalid for a bad name.
func NewAPIKey(name string, now time.Time) (token string, key APIKey, hash string, err error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxAPIKeyNameLength {
		return "", APIKey{}, "", fmt.Errorf("%w: an API key needs a name of at most %d characters", ErrInvalid, maxAPIKeyNameLength)
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", APIKey{}, "", fmt.Errorf("make an API key: %w", err)
	}
	token = apiKeyPrefix + base64.RawURLEncoding.EncodeToString(random)

	return token, APIKey{Name: name, Prefix: token[:len(apiKeyPrefix)+apiKeyShown], CreatedAt: now.UTC()}, HashAPIKey(token), nil
}

// HashAPIKey is what is kept of a key. A key is 256 random bits, so a plain
// hash is enough: there is nothing to guess.
func HashAPIKey(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
