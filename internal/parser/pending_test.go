package parser_test

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/parser"
)

// TestPendingParser replays testdata/pending_p0.txt: names the parser
// misreads today, with what they should read. It never fails; it logs the
// records that already pass, which can move into corpus.txt.
func TestPendingParser(t *testing.T) {
	t.Parallel()

	file, err := os.Open("testdata/pending_p0.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	type pair struct{ name, want string }
	var pairs []pair
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		text := scanner.Text()
		switch {
		case strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#"):
		case strings.HasPrefix(text, " "):
			if len(pairs) == 0 || pairs[len(pairs)-1].want != "" {
				t.Fatalf("pending: an expectation without a name: %q", text)
			}
			pairs[len(pairs)-1].want = strings.TrimSpace(text)
		default:
			pairs = append(pairs, pair{name: text})
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	for _, p := range pairs {
		if p.want == "" {
			t.Fatalf("pending: %q has no expectation", p.name)
		}
		if describe(parser.Parse(p.name)) == p.want {
			t.Logf("now read as expected, move it into corpus.txt: %s", p.name)
		}
	}
}
