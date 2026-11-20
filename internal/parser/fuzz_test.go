package parser_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/parser"
)

// FuzzParse checks what holds for any name: no panic, a title when nothing
// else was understood, numbers that make sense, and the same reading with a
// .mkv extension added.
//
//	go test ./internal/parser -run '^$' -fuzz FuzzParse -fuzztime 2m
func FuzzParse(f *testing.F) {
	for _, record := range seedNames() {
		f.Add(record)
	}

	f.Fuzz(func(t *testing.T, name string) {
		release := parser.Parse(name)

		if release.Revision < 1 {
			t.Fatalf("Parse(%q): revision %d", name, release.Revision)
		}
		for label, numbers := range map[string][]int{
			"seasons": release.Seasons, "episodes": release.Episodes, "absolute": release.Absolute,
		} {
			for _, n := range numbers {
				if n < 0 {
					t.Fatalf("Parse(%q): negative %s %v", name, label, numbers)
				}
			}
			if !slices.IsSorted(numbers) {
				t.Fatalf("Parse(%q): %s %v are not increasing", name, label, numbers)
			}
		}
		if release.Year < 0 || release.Resolution < 0 || release.Leading < 0 {
			t.Fatalf("Parse(%q): negative number in %+v", name, release)
		}

		// A bare extension (".mkv") has no title to find.
		if utf8.ValidString(name) && hasLetterOrDigit(name) && !endsWithExtensionLike(name) && release.Title == "" && !understood(release) {
			t.Fatalf("Parse(%q): empty title and nothing else read", name)
		}

		// A control character is no part of a real name (the parser keeps
		// it in the title, so "0 " and "0 .mkv" read differently): left out.
		if utf8.ValidString(name) && !endsWithExtensionLike(name) && !hasControl(name) {
			with := parser.Parse(name + ".mkv")
			if !reflect.DeepEqual(release, with) {
				t.Fatalf("Parse(%q) differs with .mkv\n without: %+v\n    with: %+v", name, release, with)
			}
		}
	})
}

// hasControl tells a name with a control character or a space other than the
// plain one: none is part of a real release name.
func hasControl(name string) bool {
	return strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || (unicode.IsSpace(r) && r != ' ') }) >= 0
}

func hasLetterOrDigit(name string) bool {
	return strings.IndexFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

// understood tells that the parser read something of the name besides a title.
func understood(r parser.Release) bool {
	return r.Year != 0 || len(r.Seasons) > 0 || len(r.Episodes) > 0 || len(r.Absolute) > 0 || r.Leading != 0 ||
		r.Source != "" || r.Resolution != 0 || r.VideoCodec != "" || r.AudioCodec != "" || len(r.Languages) > 0 ||
		len(r.SubtitleLanguages) > 0 || r.Group != "" || r.Edition != "" || len(r.HDR) > 0
}

// endsWithExtensionLike skips names that already end with something that
// looks like a container extension (".mkv", ".mp4"), or that have no body to
// take one: adding .mkv to those is not the same name in a container.
func endsWithExtensionLike(name string) bool {
	trimmed := strings.TrimRight(name, " .")
	if trimmed != name || strings.TrimSpace(name) == "" {
		return true
	}
	tail := name[strings.LastIndex(name, ".")+1:]
	if len(tail) < 2 || len(tail) > 4 || len(tail) == len(name) {
		return false
	}
	letter := false
	for _, r := range tail {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
		letter = letter || unicode.IsLetter(r)
	}

	return letter
}

// seedNames reads the names of the corpus as seeds.
func seedNames() []string {
	names := []string{"", "S01E01", "[a][b]", "S01-S99", "\x00\xff"}
	raw, err := os.ReadFile("testdata/corpus.txt")
	if err != nil {
		return names
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}

	return names
}
