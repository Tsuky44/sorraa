package core_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewIndexer(t *testing.T) {
	t.Parallel()

	got, err := core.NewIndexer(core.IndexerDraft{
		Name: "  NZB Planet ", Protocol: core.IndexerNewznab, URL: " https://nzb.example/ ", APIKey: " key ", Enabled: true,
	})
	want := core.Indexer{
		Name: "NZB Planet", Protocol: core.IndexerNewznab, URL: "https://nzb.example", APIKey: "key", Enabled: true,
		Priority: core.DefaultIndexerPriority, MultiLanguages: []string{},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("NewIndexer() = %+v, %v\nwant %+v", got, err, want)
	}
	if got.DownloadProtocol() != core.DownloadUsenet {
		t.Errorf("DownloadProtocol() of a Newznab indexer = %q, want usenet", got.DownloadProtocol())
	}

	valid := core.IndexerDraft{Name: "Tracker", Protocol: core.IndexerTorznab, URL: "http://localhost:9117/api/v2.0/indexers/x/results/torznab"}
	tests := []struct {
		name   string
		change func(*core.IndexerDraft)
	}{
		{"no name", func(d *core.IndexerDraft) { d.Name = "  " }},
		{"a name too long", func(d *core.IndexerDraft) { d.Name = strings.Repeat("n", 101) }},
		{"an unknown protocol", func(d *core.IndexerDraft) { d.Protocol = "rss" }},
		{"no URL", func(d *core.IndexerDraft) { d.URL = "" }},
		{"a URL without scheme", func(d *core.IndexerDraft) { d.URL = "nzb.example" }},
		{"a URL that is not HTTP", func(d *core.IndexerDraft) { d.URL = "file:///etc/passwd" }},
		{"a URL with a query", func(d *core.IndexerDraft) { d.URL = "https://nzb.example/api?apikey=secret-key" }},
		{"a URL with credentials", func(d *core.IndexerDraft) { d.URL = "https://user:secret-key@nzb.example" }},
		{"a priority out of range", func(d *core.IndexerDraft) { d.Priority = 51 }},
		{"a negative priority", func(d *core.IndexerDraft) { d.Priority = -1 }},
		{"a negative daily limit", func(d *core.IndexerDraft) { d.DailyLimit = -1 }},
		{"a pause too long", func(d *core.IndexerDraft) { d.MinInterval = 2 * time.Hour }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draft := valid
			tt.change(&draft)
			_, err := core.NewIndexer(draft)
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("NewIndexer() error = %v, want ErrInvalid", err)
			}
			if strings.Contains(err.Error(), "secret-key") {
				t.Errorf("NewIndexer() error %q quotes the URL, which holds a key", err)
			}
		})
	}
	if indexer, err := core.NewIndexer(valid); err != nil || indexer.DownloadProtocol() != core.DownloadTorrent {
		t.Errorf("NewIndexer(valid) = %+v, %v; want a torrent indexer", indexer, err)
	}
}

func TestIndexerCallLimits(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		indexer core.Indexer
		// wantIn is how long after noon the next call is allowed.
		wantIn time.Duration
	}{
		{"no limit, never called", core.Indexer{}, 0},
		{"no limit, just called", core.Indexer{Usage: core.IndexerUsage{WindowStart: noon, Calls: 900, LastCall: noon}}, 0},
		{
			"a pause that is not over",
			core.Indexer{MinInterval: 10 * time.Second, Usage: core.IndexerUsage{LastCall: noon.Add(-4 * time.Second)}},
			6 * time.Second,
		},
		{
			"a pause that is over",
			core.Indexer{MinInterval: 10 * time.Second, Usage: core.IndexerUsage{LastCall: noon.Add(-10 * time.Second)}},
			0,
		},
		{
			"under the daily limit",
			core.Indexer{DailyLimit: 5, Usage: core.IndexerUsage{WindowStart: noon.Add(-time.Hour), Calls: 4}},
			0,
		},
		{
			"the daily limit reached",
			core.Indexer{DailyLimit: 5, Usage: core.IndexerUsage{WindowStart: noon.Add(-time.Hour), Calls: 5}},
			23 * time.Hour,
		},
		{
			"the daily limit reached in a window that is over",
			core.Indexer{DailyLimit: 5, Usage: core.IndexerUsage{WindowStart: noon.Add(-24 * time.Hour), Calls: 5}},
			0,
		},
		{
			"blocked by the indexer",
			core.Indexer{Usage: core.IndexerUsage{BlockedUntil: noon.Add(30 * time.Minute)}},
			30 * time.Minute,
		},
		{
			"the latest of several limits",
			core.Indexer{
				DailyLimit: 1, MinInterval: time.Minute,
				Usage: core.IndexerUsage{WindowStart: noon.Add(-23 * time.Hour), Calls: 1, LastCall: noon, BlockedUntil: noon.Add(2 * time.Hour)},
			},
			2 * time.Hour,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.indexer.NextCall(noon); !got.Equal(noon.Add(tt.wantIn)) {
				t.Errorf("NextCall() = noon + %s, want noon + %s", got.Sub(noon), tt.wantIn)
			}
		})
	}
}

func TestIndexerUsageCountsCallsOverADay(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	usage := core.IndexerUsage{}.Counted(noon).Counted(noon.Add(time.Hour))
	want := core.IndexerUsage{WindowStart: noon, Calls: 2, LastCall: noon.Add(time.Hour)}
	if usage != want {
		t.Errorf("after two calls = %+v, want %+v", usage, want)
	}
	if got := usage.CallsInWindow(noon.Add(23 * time.Hour)); got != 2 {
		t.Errorf("CallsInWindow() within the day = %d, want 2", got)
	}
	if got := usage.CallsInWindow(noon.Add(24 * time.Hour)); got != 0 {
		t.Errorf("CallsInWindow() a day later = %d, want 0", got)
	}

	nextDay := noon.Add(25 * time.Hour)
	if got, want := usage.Counted(nextDay), (core.IndexerUsage{WindowStart: nextDay, Calls: 1, LastCall: nextDay}); got != want {
		t.Errorf("a call the next day = %+v, want a new count %+v", got, want)
	}
}

func TestIndexerFailureOf(t *testing.T) {
	t.Parallel()

	tests := map[core.IndexerFailure]error{
		core.IndexerFailureLimited:       fmt.Errorf("search: %w", &core.IndexerLimitedError{RetryAfter: time.Minute}),
		core.IndexerFailureUnauthorized:  fmt.Errorf("caps: %w", core.ErrIndexerUnauthorized),
		core.IndexerFailureUnreachable:   core.ErrIndexerUnreachable,
		core.IndexerFailureInvalid:       core.ErrIndexerInvalidResponse,
		core.IndexerFailureKeyUnreadable: core.ErrIndexerKeyUnreadable,
		"":                               errors.New("disk full"),
	}
	for want, err := range tests {
		if got := core.IndexerFailureOf(err); got != want {
			t.Errorf("IndexerFailureOf(%v) = %q, want %q", err, got, want)
		}
	}
}
