package app_test

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// The simulation bench replays a set of release names against several quality
// profiles and several situations, and compares what the decision engine
// concludes with a snapshot. A change of the engine, of the parser or of a
// profile that moves a decision shows as a difference to review;
// testdata/simulation/README.md says how to add a case and how to accept a
// change.
var update = flag.Bool("update", false, "rewrite testdata/simulation/golden.txt with what the engine now decides")

const simulationDir = "testdata/simulation"

// readLines returns the lines of a fixture.
func readLines(t *testing.T, name string) []string {
	t.Helper()

	file, err := os.Open(filepath.Join(simulationDir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	return lines
}

// isData tells a line that holds something: not blank, not a comment.
func isData(line string) bool {
	line = strings.TrimSpace(line)

	return line != "" && !strings.HasPrefix(line, "#")
}

func qualityNamed(t *testing.T, name string) core.Quality {
	t.Helper()

	for _, definition := range core.QualityDefinitions() {
		if strings.EqualFold(definition.Name, name) {
			return definition.Quality
		}
	}
	t.Fatalf("simulation: unknown quality %q", name)

	return ""
}

func list(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}

	return out
}

func number(t *testing.T, value string) int {
	t.Helper()

	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		t.Fatalf("simulation: %q is not a number", value)
	}

	return n
}

// profileDraft is a profile of profiles.txt while it is being read.
type profileDraft struct {
	name, cutoff string
	qualities    []string
	// noUpgrades is set by "upgrades: no".
	noUpgrades bool
	required   bool
	languages  []string
	scores     map[int64]int
	minScore   int
}

func (d profileDraft) build(t *testing.T) core.QualityProfile {
	t.Helper()

	qualities := make([]core.Quality, 0, len(d.qualities))
	for _, name := range d.qualities {
		qualities = append(qualities, qualityNamed(t, name))
	}
	cutoff := core.Quality("")
	if d.cutoff != "" {
		cutoff = qualityNamed(t, d.cutoff)
	}
	profile, err := core.NewQualityProfile(d.name, qualities, cutoff, !d.noUpgrades, nil)
	if err != nil {
		t.Fatalf("simulation: profile %q: %v", d.name, err)
	}
	if len(d.languages) > 0 {
		if profile, err = profile.WithLanguages(d.languages, d.required); err != nil {
			t.Fatalf("simulation: profile %q: %v", d.name, err)
		}
	}
	if len(d.scores) > 0 || d.minScore != 0 {
		if profile, err = profile.WithFormatScores(d.scores, d.minScore); err != nil {
			t.Fatalf("simulation: profile %q: %v", d.name, err)
		}
	}

	return profile
}

// readProfiles reads the custom formats and the profiles of profiles.txt.
func readProfiles(t *testing.T) ([]core.CustomFormat, []core.QualityProfile) {
	t.Helper()

	var (
		formats  []core.CustomFormat
		profiles []core.QualityProfile
		current  *profileDraft
	)
	formatID := map[string]int64{}
	finish := func() {
		if current != nil {
			profiles = append(profiles, current.build(t))
			current = nil
		}
	}

	for _, raw := range readLines(t, "profiles.txt") {
		if strings.TrimSpace(raw) == "" {
			finish()

			continue
		}
		if !isData(raw) {
			continue
		}
		key, value, found := strings.Cut(strings.TrimSpace(raw), ":")
		if !found {
			t.Fatalf("simulation: profiles.txt: %q is not a \"key: value\" line", raw)
		}
		value = strings.TrimSpace(value)

		switch key {
		case "format":
			parts := strings.Split(value, "|")
			var conditions []core.Condition
			for _, part := range parts[1:] {
				kind, expected, negate := strings.Cut(part, "!=")
				if !negate {
					kind, expected, _ = strings.Cut(part, "=")
				}
				conditions = append(conditions, core.Condition{
					Kind: core.ConditionKind(strings.TrimSpace(kind)), Value: strings.TrimSpace(expected), Negate: negate,
				})
			}
			format, err := core.NewCustomFormat(strings.TrimSpace(parts[0]), conditions)
			if err != nil {
				t.Fatalf("simulation: format %q: %v", value, err)
			}
			format.ID = int64(len(formats) + 1)
			formatID[format.Name] = format.ID
			formats = append(formats, format)
		case "profile":
			finish()
			current = &profileDraft{name: value, scores: map[int64]int{}}
		default:
			if current == nil {
				t.Fatalf("simulation: profiles.txt: %q is outside a profile", raw)
			}
			switch key {
			case "qualities":
				current.qualities = list(value)
			case "cutoff":
				current.cutoff = value
			case "upgrades":
				current.noUpgrades = value == "no"
			case "languages":
				current.languages = list(value)
			case "language-required":
				current.required = value == "yes"
			case "min-score":
				current.minScore = number(t, value)
			case "score":
				name, points, _ := strings.Cut(value, "=")
				id, known := formatID[strings.TrimSpace(name)]
				if !known {
					t.Fatalf("simulation: profile %q scores an unknown format %q", current.name, name)
				}
				current.scores[id] = number(t, points)
			default:
				t.Fatalf("simulation: profiles.txt: unknown key %q", key)
			}
		}
	}
	finish()

	return formats, profiles
}

// situation is what a version holds, the language the title was made in, and
// what the MULTi of the indexer offering the releases holds (ADR 0032).
type situation struct {
	label    string
	held     *core.HeldFile
	original string
	indexer  core.Indexer
}

func readSituations(t *testing.T) []situation {
	t.Helper()

	var out []situation
	for _, raw := range readLines(t, "situations.txt") {
		if !isData(raw) {
			continue
		}
		parts := list(raw)
		s := situation{label: strings.TrimSpace(raw)}
		if parts[0] != "nothing" {
			s.held = &core.HeldFile{Quality: qualityNamed(t, parts[0]), Revision: 1}
		}
		for _, option := range parts[1:] {
			key, value, _ := strings.Cut(option, "=")
			switch key {
			case "original":
				s.original = value

				continue
			case "multi":
				s.indexer.MultiLanguages = strings.Split(value, "+")

				continue
			}
			if s.held == nil {
				t.Fatalf("simulation: situations.txt: %q sets %q on nothing", raw, key)
			}
			switch key {
			case "rev":
				s.held.Revision = number(t, value)
			case "lang":
				s.held.Languages = strings.Split(value, "+")
			case "score":
				s.held.FormatScore = number(t, value)
			default:
				t.Fatalf("simulation: situations.txt: unknown option %q in %q", key, raw)
			}
		}
		out = append(out, s)
	}

	return out
}

// verdict writes a decision on one line.
func verdict(decision core.Decision) string {
	var parts []string
	switch {
	case decision.Accepted && decision.Upgrade:
		parts = append(parts, "UPGRADE")
	case decision.Accepted:
		parts = append(parts, "ACCEPT")
	default:
		parts = append(parts, "REJECT")
	}
	parts = append(parts, fmt.Sprintf("quality=%q", decision.Quality))
	if decision.QualityRank > 0 {
		parts = append(parts, fmt.Sprintf("rank=%d/%d", decision.QualityRank, decision.QualityCount))
	}
	if decision.Language != "" {
		parts = append(parts, "language="+string(decision.Language))
	}
	if decision.FormatScore != 0 {
		parts = append(parts, fmt.Sprintf("score=%d", decision.FormatScore))
	}
	if decision.Revision > 1 {
		parts = append(parts, fmt.Sprintf("rev=%d", decision.Revision))
	}
	// What ranks a release within its quality (ADR 0034), when it is known.
	if decision.AfterEpisodes {
		parts = append(parts, "after-episodes")
	}
	if decision.Health != core.HealthUnknown {
		parts = append(parts, "health="+string(decision.Health))
	}
	if decision.SizeFit != core.SizeUnknown {
		parts = append(parts, fmt.Sprintf("size=%s(%.0f/%.0f)", decision.SizeFit, decision.PerMinute, decision.IdealPerMinute))
	}
	if decision.IndexerPriority != 0 {
		parts = append(parts, fmt.Sprintf("indexer=%d", decision.IndexerPriority))
	}
	if decision.Protocol == core.DownloadUsenet {
		parts = append(parts, "usenet")
	}
	if len(decision.Rejections) > 0 {
		reasons := make([]string, len(decision.Rejections))
		for i, rejection := range decision.Rejections {
			reasons[i] = string(rejection.Reason)
		}
		parts = append(parts, "because="+strings.Join(reasons, "+"))
	}

	return strings.Join(parts, " ")
}

// simulate replays every release against every profile and situation.
func simulate(t *testing.T) string {
	t.Helper()

	formats, profiles := readProfiles(t)
	situations := readSituations(t)
	var releases []string
	for _, raw := range readLines(t, "releases.txt") {
		if isData(raw) {
			releases = append(releases, strings.TrimSpace(raw))
		}
	}
	if len(profiles) == 0 || len(situations) == 0 || len(releases) == 0 {
		t.Fatal("simulation: a fixture is empty")
	}

	var out strings.Builder
	out.WriteString("# Snapshot of the simulation bench: go test ./internal/app -run TestSimulation -update\n")
	for _, profile := range profiles {
		for _, s := range situations {
			fmt.Fprintf(&out, "\n== profile %q, holding: %s\n", profile.Name, s.label)
			target := core.Target{Profile: profile, Formats: formats, Held: s.held, OriginalLanguage: s.original}
			for _, name := range releases {
				fmt.Fprintf(&out, "%s => %s\n", name, verdict(core.Decide(target, app.ReadReleaseName(name).FromIndexer(s.indexer))))
			}
		}
	}

	return out.String()
}

func TestSimulation(t *testing.T) {
	t.Parallel()

	got := simulate(t)
	golden := filepath.Join(simulationDir, "golden.txt")
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}

		return
	}

	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v: write the snapshot with go test ./internal/app -run TestSimulation -update", err)
	}
	// Written on any system: line ends are not a decision.
	wantText := strings.ReplaceAll(string(want), "\r\n", "\n")
	if wantText == got {
		return
	}

	// Say which lines moved, not the whole file.
	wantLines, gotLines := strings.Split(wantText, "\n"), strings.Split(got, "\n")
	shown := 0
	for i := 0; i < max(len(wantLines), len(gotLines)) && shown < 20; i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g {
			t.Errorf("golden.txt line %d\n  snapshot: %s\n  now:      %s", i+1, w, g)
			shown++
		}
	}
	t.Error("the decisions moved: if that is intended, accept them with go test ./internal/app -run TestSimulation -update, and say why in the commit")
}

// TestSimulationFixturesAreAnonymous keeps real titles out of the bench:
// it only uses the invented ones it was written with.
func TestSimulationFixturesAreAnonymous(t *testing.T) {
	t.Parallel()

	known := []string{"Silver.Harbor", "Silver Harbor", "silver harbor", "Lantern.Street", "Paper.Kites", "Paper Kites", "Copper.Orchard", "Night.Ferry", "random_unrecognised"}
	lines := readLines(t, "releases.txt")
	for _, raw := range readLines(t, "ranking.txt") {
		if !strings.HasPrefix(strings.TrimSpace(raw), "==") {
			lines = append(lines, strings.Split(raw, "|")[0])
		}
	}
	for _, raw := range lines {
		if !isData(raw) {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(raw), "[FanSubs] ")
		if !func() bool {
			for _, title := range known {
				if strings.HasPrefix(name, title) {
					return true
				}
			}

			return false
		}() {
			t.Errorf("simulation: %q is not one of the invented titles: add the title to the list of this test once it is invented, never a real one", raw)
		}
	}
}
