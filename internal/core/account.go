package core

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxUsernameLength = 100
	minPasswordLength = 8
	// maxPasswordLength bounds the work a hash can be made to do.
	maxPasswordLength = 256
	// sessionPrefix tells a sorraa session when it is found somewhere it
	// should not be.
	sessionPrefix = "srs_"
)

// Account is a person who signs in to the interface (NF-04). The password is
// not part of it: only its hash is kept.
type Account struct {
	ID        int64
	Username  string
	CreatedAt time.Time
}

// ValidateCredentials trims the username and checks both parts of a new
// account. It returns an error wrapping ErrInvalid for a bad one.
func ValidateCredentials(username, password string) (string, error) {
	username = strings.TrimSpace(username)
	if username == "" || utf8.RuneCountInString(username) > maxUsernameLength {
		return "", fmt.Errorf("%w: a username of at most %d characters", ErrInvalid, maxUsernameLength)
	}
	if n := utf8.RuneCountInString(password); n < minPasswordLength || n > maxPasswordLength {
		return "", fmt.Errorf("%w: a password of %d to %d characters", ErrInvalid, minPasswordLength, maxPasswordLength)
	}

	return username, nil
}

// NewSessionToken makes the token a signed-in browser carries. Only its hash
// (HashAPIKey: 256 random bits need no more) is kept.
func NewSessionToken() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("make a session: %w", err)
	}

	return sessionPrefix + base64.RawURLEncoding.EncodeToString(random), nil
}
