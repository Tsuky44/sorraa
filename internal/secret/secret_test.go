package secret_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/secret"
)

func newBox(t *testing.T, fill byte) *secret.Box {
	t.Helper()

	box, err := secret.NewBox(bytes.Repeat([]byte{fill}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}

	return box
}

func TestASealedSecretOpensUnderItsKeyOnly(t *testing.T) {
	t.Parallel()
	box := newBox(t, 1)

	const plain = "0123456789abcdef-api-key"
	sealed, err := box.Seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, plain) || !strings.HasPrefix(sealed, "v1.") {
		t.Errorf("Seal() = %q, want a v1 text that does not show the secret", sealed)
	}
	again, err := box.Seal(plain)
	if err != nil || again == sealed {
		t.Errorf("Seal() twice = %q then %q (error %v), want two different texts", sealed, again, err)
	}

	if got, err := box.Open(sealed); err != nil || got != plain {
		t.Errorf("Open() = %q, %v; want the secret", got, err)
	}
	if got, err := newBox(t, 2).Open(sealed); !errors.Is(err, secret.ErrUnreadable) || got != "" {
		t.Errorf("Open() under another key = %q, %v; want ErrUnreadable", got, err)
	}

	changed := "A"
	if sealed[3] == 'A' {
		changed = "B"
	}
	tampered := sealed[:3] + changed + sealed[4:]
	for name, text := range map[string]string{"clear text": plain, "empty": "", "truncated": "v1.AAAA", "tampered": tampered} {
		if got, err := box.Open(text); !errors.Is(err, secret.ErrUnreadable) || got != "" {
			t.Errorf("Open(%s) = %q, %v; want ErrUnreadable", name, got, err)
		}
	}
}

func TestNewBoxRefusesAKeyOfTheWrongSize(t *testing.T) {
	t.Parallel()

	if _, err := secret.NewBox(make([]byte, 16)); err == nil {
		t.Error("NewBox(16 bytes) succeeded, want an error")
	}
}

func TestParseKey(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{0xfb}, secret.KeySize)

	for name, text := range map[string]string{
		"hexadecimal":    hex.EncodeToString(key),
		"base64":         base64.StdEncoding.EncodeToString(key),
		"base64 url":     base64.RawURLEncoding.EncodeToString(key),
		"with a newline": base64.StdEncoding.EncodeToString(key) + "\n",
	} {
		if got, err := secret.ParseKey(text); err != nil || !bytes.Equal(got, key) {
			t.Errorf("ParseKey(%s) = %x, %v; want the key", name, got, err)
		}
	}

	const short = "c2hvcnQ="
	if _, err := secret.ParseKey(short); err == nil || strings.Contains(err.Error(), short) {
		t.Errorf("ParseKey(too short) error = %v, want an error that does not quote the text", err)
	}
}

func TestLoadKey(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "secret.key")

	first, created, err := secret.LoadKey("", file)
	if err != nil || !created || len(first) != secret.KeySize {
		t.Fatalf("LoadKey() first start = %d bytes, created %v, %v; want a new key", len(first), created, err)
	}
	second, created, err := secret.LoadKey("", file)
	if err != nil || created || !bytes.Equal(second, first) {
		t.Errorf("LoadKey() second start: created %v, %v; want the same key read back", created, err)
	}

	configured := bytes.Repeat([]byte{7}, secret.KeySize)
	got, created, err := secret.LoadKey(hex.EncodeToString(configured), file)
	if err != nil || created || !bytes.Equal(got, configured) {
		t.Errorf("LoadKey(configured): created %v, %v; want the configured key", created, err)
	}

	if err := os.WriteFile(file, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := secret.LoadKey("", file); err == nil {
		t.Error("LoadKey() with a damaged file succeeded, want an error rather than a new key")
	}
}
