// Package secret seals the secrets sorraa keeps (API keys, passwords) so
// that the database alone does not give them away (NF-05, ADR 0014).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// KeySize is the length of the key, in bytes.
const KeySize = 32

// prefix names the scheme a sealed value was written with.
const prefix = "v1."

// ErrUnreadable reports a value that cannot be opened: it was not sealed
// here, or it was sealed under another key.
var ErrUnreadable = errors.New("secret cannot be opened with the configured key")

// Box seals and opens secrets under one key.
type Box struct {
	aead cipher.AEAD
}

// NewBox returns a box for a key of KeySize bytes.
func NewBox(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secret key: %d bytes, want %d", len(key), KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}

	return &Box{aead: aead}, nil
}

// Seal returns plain in the form it is stored in. Sealing the same value
// twice gives two different texts.
func (b *Box) Seal(plain string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("seal secret: %w", err)
	}

	return prefix + base64.RawURLEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// Open returns the secret a sealed text holds, or ErrUnreadable.
func (b *Box) Open(sealed string) (string, error) {
	encoded, found := strings.CutPrefix(sealed, prefix)
	if !found {
		return "", ErrUnreadable
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrUnreadable
	}
	nonce, ciphertext := raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrUnreadable
	}

	return string(plain), nil
}

// ParseKey reads a key written in base64 or in hexadecimal.
func ParseKey(text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	decoders := []func(string) ([]byte, error){
		hex.DecodeString,
		base64.StdEncoding.DecodeString,
		base64.RawStdEncoding.DecodeString,
		base64.URLEncoding.DecodeString,
		base64.RawURLEncoding.DecodeString,
	}
	for _, decode := range decoders {
		if key, err := decode(text); err == nil && len(key) == KeySize {
			return key, nil
		}
	}

	// The text is not quoted: it is, or was meant to be, the key.
	return nil, fmt.Errorf("secret key: want %d bytes in base64 or hexadecimal", KeySize)
}

// LoadKey returns the key to seal secrets with: configured when it is not
// empty, the one file holds otherwise. A missing file is created with a
// fresh random key; created tells when that happened.
func LoadKey(configured, file string) (key []byte, created bool, err error) {
	if configured != "" {
		key, err = ParseKey(configured)

		return key, false, err
	}

	text, err := os.ReadFile(file) //nolint:gosec // the path comes from the configuration of the service
	if err == nil {
		key, err = ParseKey(string(text))
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", file, err)
		}

		return key, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read secret key: %w", err)
	}

	key = make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, false, fmt.Errorf("generate secret key: %w", err)
	}
	// O_EXCL: a key another start wrote meanwhile is never overwritten.
	out, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // as above
	if err != nil {
		return nil, false, fmt.Errorf("create secret key: %w", err)
	}
	if _, err := out.WriteString(base64.StdEncoding.EncodeToString(key) + "\n"); err != nil {
		return nil, false, errors.Join(fmt.Errorf("write secret key: %w", err), out.Close())
	}
	if err := out.Close(); err != nil {
		return nil, false, fmt.Errorf("write secret key: %w", err)
	}

	return key, true, nil
}
