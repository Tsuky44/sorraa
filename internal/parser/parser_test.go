package parser_test

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/parser"
)

// record is one release name of the corpus with what must be read in it.
type record struct {
	line int
	name string
	want string
}

// readCorpus reads testdata/corpus.txt: a name on a line, its expectation
// indented on the next; blank lines and lines starting with # are skipped.
func readCorpus(t *testing.T) []record {
	t.Helper()

	file, err := os.Open("testdata/corpus.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	var records []record
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		text := scanner.Text()
		switch {
		case strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#"):
		case strings.HasPrefix(text, " "):
			if len(records) == 0 || records[len(records)-1].want != "" {
				t.Fatalf("corpus line %d: an expectation without a name", line)
			}
			records[len(records)-1].want = strings.TrimSpace(text)
		default:
			records = append(records, record{line: line, name: text})
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	return records
}

// describe writes a release the way the corpus does, empty fields left out.
func describe(release parser.Release) string {
	var fields []string
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, name+"="+value)
		}
	}
	flag := func(name string, set bool) {
		if set {
			fields = append(fields, name)
		}
	}
	quoted := func(value string) string {
		if value == "" {
			return ""
		}

		return strconv.Quote(value)
	}
	number := func(value int) string {
		if value == 0 {
			return ""
		}

		return strconv.Itoa(value)
	}
	numbers := func(values []int) string {
		texts := make([]string, len(values))
		for i, value := range values {
			texts[i] = strconv.Itoa(value)
		}

		return strings.Join(texts, ",")
	}

	add("title", quoted(release.Title))
	add("year", number(release.Year))
	add("seasons", numbers(release.Seasons))
	add("episodes", numbers(release.Episodes))
	add("abs", numbers(release.Absolute))
	add("lead", number(release.Leading))
	add("counted", number(release.Counted))
	add("source", string(release.Source))
	flag("remux", release.Remux)
	flag("light", release.Light)
	add("res", number(release.Resolution))
	add("video", string(release.VideoCodec))
	add("audio", string(release.AudioCodec))
	add("channels", release.AudioChannels)
	flag("atmos", release.Atmos)
	hdr := make([]string, len(release.HDR))
	for i, format := range release.HDR {
		hdr[i] = string(format)
	}
	add("hdr", strings.Join(hdr, ","))
	add("lang", strings.Join(release.Languages, ","))
	add("subs", strings.Join(release.SubtitleLanguages, ","))
	add("service", release.StreamingService)
	add("bits", number(release.BitDepth))
	add("variant", release.FrenchVariant)
	add("edition", quoted(release.Edition))
	flag("proper", release.Proper)
	flag("repack", release.Repack)
	if release.Revision != 1 {
		add("revision", strconv.Itoa(release.Revision))
	}
	add("group", release.Group)

	return strings.Join(fields, " ")
}

func TestCorpus(t *testing.T) {
	t.Parallel()

	records := readCorpus(t)
	if len(records) == 0 {
		t.Fatal("the corpus is empty")
	}
	for _, record := range records {
		t.Run(fmt.Sprintf("line %d", record.line), func(t *testing.T) {
			t.Parallel()

			if record.want == "" {
				t.Fatalf("%q has no expectation", record.name)
			}
			if got := describe(parser.Parse(record.name)); got != record.want {
				t.Errorf("Parse(%q)\n got: %s\nwant: %s", record.name, got, record.want)
			}
		})
	}
}

func TestParseNeverPanicsOnOddNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", " ", ".", "-", "[]", "S01E01", "1999", "-GROUP", "....", "[a][b]", "S01-S99", "x264-", "\x00\xff"} {
		release := parser.Parse(name)
		if release.Revision < 1 {
			t.Errorf("Parse(%q) revision = %d, want at least 1", name, release.Revision)
		}
	}
}
