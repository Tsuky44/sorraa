package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestCredentialsAreCheckedBeforeAnAccountIsMade(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		username, password string
		want               string
		invalid            bool
	}{
		"fine":            {"  mathis ", "correct horse", "mathis", false},
		"no name":         {"  ", "correct horse", "", true},
		"name too long":   {strings.Repeat("a", 101), "correct horse", "", true},
		"password short":  {"mathis", "short", "", true},
		"password long":   {"mathis", strings.Repeat("p", 257), "", true},
		"password spaces": {"mathis", "        ", "mathis", false},
	} {
		got, err := core.ValidateCredentials(c.username, c.password)
		if c.invalid != errors.Is(err, core.ErrInvalid) || (!c.invalid && (err != nil || got != c.want)) {
			t.Errorf("%s: ValidateCredentials() = %q, %v; want %q, invalid=%v", name, got, err, c.want, c.invalid)
		}
	}
}

func TestSessionTokensAreLongAndDifferent(t *testing.T) {
	t.Parallel()

	first, err := core.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	second, _ := core.NewSessionToken()
	if !strings.HasPrefix(first, "srs_") || len(first) < 40 || first == second {
		t.Errorf("tokens = %q, %q, want long, prefixed and different", first, second)
	}
}
