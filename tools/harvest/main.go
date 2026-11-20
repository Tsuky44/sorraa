// Command harvest collects the release names a running sorraa instance has
// seen and shows how the parser reads them, to feed the corpus of
// internal/parser with real names and to spot the ones it misreads.
//
//	go run ./tools/harvest -key-file <file> [-url http://host:8787/api/v1]
//	go run ./tools/harvest -in names.txt
//
// It only reads: GET /events, /grabs and /blocked-releases, the three
// endpoints that carry release names. It never searches, grabs, imports or
// changes a setting. The key is read from a file, sent as a bearer token and
// never printed. Names are deduplicated, grouped by the title the parser
// reads, and the suspicious ones (see suspects) are listed apart.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/parser"
)

// sources are the read-only endpoints that carry a `releaseName`.
var sources = []string{"/events", "/grabs", "/blocked-releases"}

type page struct {
	Items []struct {
		ReleaseName string `json:"releaseName"`
	} `json:"items"`
	NextCursor string `json:"nextCursor"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "harvest:", err)
		os.Exit(1)
	}
}

func run() error {
	base := flag.String("url", "http://192.168.1.123:8787/api/v1", "base URL of the API")
	keyFile := flag.String("key-file", "", "file holding the API key")
	in := flag.String("in", "", "read names from this file (one per line) instead of the instance")
	flag.Parse()

	var names []string
	var notes []string
	if *in != "" {
		read, err := readLines(*in)
		if err != nil {
			return err
		}
		names = read
	} else {
		if *keyFile == "" {
			return fmt.Errorf("-key-file is required")
		}
		raw, err := os.ReadFile(*keyFile)
		if err != nil {
			return fmt.Errorf("reading the key file: %w", err)
		}
		key := strings.TrimSpace(string(raw))
		for _, source := range sources {
			got, err := fetch(context.Background(), *base, source, key)
			if err != nil {
				return fmt.Errorf("%s: %w", source, redact(err, key))
			}
			notes = append(notes, fmt.Sprintf("%s: %d names", source, len(got)))
			names = append(names, got...)
		}
	}

	report(os.Stdout, names, notes)

	return nil
}

func redact(err error, key string) error {
	if key == "" {
		return err
	}

	return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), key, "***"))
}

func readLines(path string) ([]string, error) {
	file, err := os.Open(path) //nolint:gosec // a developer tool reading the file it was told to
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}

	return lines, scanner.Err()
}

// fetch walks every page of one endpoint, GET only.
func fetch(ctx context.Context, base, path, key string) ([]string, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	var names []string
	cursor := ""
	for range 500 {
		query := url.Values{"limit": {"200"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path+"?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		var got page
		if err := json.Unmarshal(body, &got); err != nil {
			return nil, err
		}
		for _, item := range got.Items {
			if item.ReleaseName != "" {
				names = append(names, item.ReleaseName)
			}
		}
		if got.NextCursor == "" {
			return names, nil
		}
		cursor = got.NextCursor
	}

	return names, nil
}

// technical lists words that belong to the quality or the language of a
// release, not to its title: one left in a title was not understood.
var technical = []string{
	"1080p", "720p", "2160p", "480p", "4k", "uhd", "bluray", "blu-ray", "bdrip", "brrip", "webrip", "web-dl", "webdl",
	"hdtv", "dvdrip", "hdrip", "hdlight", "4klight", "mhd", "x264", "x265", "h264", "h265", "hevc", "avc", "xvid",
	"aac", "ac3", "dts", "ddp5", "truehd", "atmos", "remux", "multi", "vff", "vfq", "vf2", "vfi", "truefrench",
	"french", "vostfr", "subfrench", "german", "proper", "repack", "hdr", "hdr10", "10bit", "nf", "amzn", "dsnp", "atvp",
}

// suspects tells what looks misread in a name.
func suspects(name string, rel parser.Release) []string {
	var found []string
	if rel.Title == "" {
		found = append(found, "empty title")
	}
	if rel.Source == "" {
		found = append(found, "no source")
	}
	if rel.Resolution == 0 {
		found = append(found, "no resolution")
	}
	if len(rel.Languages) == 0 && len(rel.SubtitleLanguages) == 0 && looksFrench(name) {
		found = append(found, "language absent")
	}
	if rel.Group == "" {
		found = append(found, "no group")
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(rel.Title), func(r rune) bool { return r == ' ' || r == '-' }) {
		for _, tech := range technical {
			if word == tech {
				found = append(found, "technical word in title: "+word)
			}
		}
	}
	found = append(found, unreadMarkers(name, rel)...)
	if len(rel.Seasons) == 0 && len(rel.Absolute) == 0 && rel.Year == 0 && rel.Leading == 0 {
		found = append(found, "neither year nor episode")
	}

	return found
}

// unreadMarkers lists the markers a name states that the reading does not
// show: the parser stayed silent about something the name says.
func unreadMarkers(name string, rel parser.Release) []string {
	lower := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(lower, word) {
				return true
			}
		}

		return false
	}
	var found []string
	if has("hdlight", "4klight", ".mhd.", "-mhd") {
		found = append(found, "light encode not read")
	}
	if has("hdr10p.", "hdr10p-") && len(rel.HDR) == 0 {
		found = append(found, "HDR10P not read")
	}
	if has(".dv.", ".dovi.") && len(rel.HDR) == 0 {
		found = append(found, "Dolby Vision not read")
	}
	if has("av1") && rel.VideoCodec == "" {
		found = append(found, "codec not read")
	}
	if has(".vof.", ".vfi.", ".vff.", ".vfq.", ".vf2.") && len(rel.Languages) == 0 {
		found = append(found, "French variant not read")
	}
	if strings.Contains(name, "..") {
		found = append(found, "double separator")
	}
	for _, trail := range []string{"-raws", "-subs"} {
		if strings.HasSuffix(lower, trail) {
			found = append(found, "group may be cut at a hyphen")
		}
	}

	return found
}

// looksFrench spots the markers a French release carries in its name.
func looksFrench(name string) bool {
	lower := strings.ToLower(name)
	for _, marker := range []string{"multi", "vff", "vfq", "vf2", "truefrench", "french", "vostfr"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}

	return false
}

func report(w io.Writer, all []string, notes []string) {
	seen := map[string]bool{}
	var names []string
	for _, name := range all {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)

	_, _ = fmt.Fprintf(w, "# %d names, %d distinct\n", len(all), len(names))
	for _, note := range notes {
		_, _ = fmt.Fprintf(w, "# %s\n", note)
	}
	if len(names) == 0 {
		_, _ = fmt.Fprintln(w, "# no endpoint gave any release name")

		return
	}

	groups := map[string][]string{}
	type flagged struct {
		name   string
		reason []string
	}
	var bad []flagged
	for _, name := range names {
		rel := parser.Parse(name)
		groups[strings.ToLower(rel.Title)] = append(groups[strings.ToLower(rel.Title)], name+"\n      "+reading(rel))
		if reasons := suspects(name, rel); len(reasons) > 0 {
			bad = append(bad, flagged{name, reasons})
		}
	}

	_, _ = fmt.Fprintf(w, "\n## Suspects (%d)\n", len(bad))
	for _, item := range bad {
		_, _ = fmt.Fprintf(w, "%s\n      ! %s\n", item.name, strings.Join(item.reason, "; "))
	}

	titles := make([]string, 0, len(groups))
	for title := range groups {
		titles = append(titles, title)
	}
	sort.Strings(titles)
	_, _ = fmt.Fprintf(w, "\n## By title (%d)\n", len(titles))
	for _, title := range titles {
		_, _ = fmt.Fprintf(w, "\n[%s]\n", title)
		for _, line := range groups[title] {
			_, _ = fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

func reading(rel parser.Release) string {
	return fmt.Sprintf("year=%d seasons=%v episodes=%v abs=%v source=%q res=%d video=%q audio=%q ch=%q hdr=%v lang=%v subs=%v group=%q",
		rel.Year, rel.Seasons, rel.Episodes, rel.Absolute, rel.Source, rel.Resolution, rel.VideoCodec, rel.AudioCodec,
		rel.AudioChannels, rel.HDR, rel.Languages, rel.SubtitleLanguages, rel.Group)
}
