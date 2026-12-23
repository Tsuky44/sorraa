package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewDownloadClient(t *testing.T) {
	t.Parallel()

	got, err := core.NewDownloadClient(core.DownloadClientDraft{
		Name: " qBittorrent ", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080/", Username: " admin ", Password: " pass word ", Enabled: true,
	})
	want := core.DownloadClient{
		Name: "qBittorrent", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080", Username: "admin", Password: " pass word ", Enabled: true,
		Priority: 1, MovieCategory: "sorraa-movies", SeriesCategory: "sorraa-series", MaxActiveDownloads: core.DefaultMaxActiveDownloads,
	}
	if err != nil || got != want {
		t.Fatalf("NewDownloadClient() = %+v, %v\nwant %+v", got, err, want)
	}
	if got.Protocol() != core.DownloadTorrent || got.CategoryFor(core.MediaKindSeries) != "sorraa-series" || got.CategoryFor(core.MediaKindMovie) != "sorraa-movies" {
		t.Errorf("a qBittorrent client = protocol %q, categories %q and %q; want torrent and one category per kind",
			got.Protocol(), got.CategoryFor(core.MediaKindMovie), got.CategoryFor(core.MediaKindSeries))
	}

	// The address of a web interface copied from the browser ends in a route
	// ("/#/"): that part never reaches a server, and kept it would swallow
	// the path of the API.
	pasted, err := core.NewDownloadClient(core.DownloadClientDraft{
		Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: " https://qbit.example/#/ ",
	})
	if err != nil || pasted.URL != "https://qbit.example" {
		t.Errorf("NewDownloadClient(pasted address) = %q, %v; want https://qbit.example", pasted.URL, err)
	}

	none := 0
	valid := core.DownloadClientDraft{
		Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "https://qbit.example", MovieCategory: "films", SeriesCategory: "séries tv", Priority: 3,
		MaxActiveDownloads: &none,
	}
	if client, err := core.NewDownloadClient(valid); err != nil || client.MovieCategory != "films" || client.SeriesCategory != "séries tv" || client.Priority != 3 ||
		client.MaxActiveDownloads != 0 {
		t.Errorf("NewDownloadClient(valid) = %+v, %v; want the stated categories, priority and no limit", client, err)
	}

	tests := []struct {
		name   string
		change func(*core.DownloadClientDraft)
	}{
		{"no name", func(d *core.DownloadClientDraft) { d.Name = " " }},
		{"an unknown client", func(d *core.DownloadClientDraft) { d.Kind = "utorrent" }},
		{"no URL", func(d *core.DownloadClientDraft) { d.URL = "" }},
		{"a URL with credentials", func(d *core.DownloadClientDraft) { d.URL = "http://admin:secret-pass@qbit.example" }},
		{"a URL that is not HTTP", func(d *core.DownloadClientDraft) { d.URL = "ftp://qbit.example" }},
		{"a user name too long", func(d *core.DownloadClientDraft) { d.Username = strings.Repeat("u", 201) }},
		{"a password too long", func(d *core.DownloadClientDraft) { d.Password = strings.Repeat("p", 201) }},
		{"a priority out of range", func(d *core.DownloadClientDraft) { d.Priority = 51 }},
		{"a category with a path", func(d *core.DownloadClientDraft) { d.MovieCategory = "../films" }},
		{"a category with a control character", func(d *core.DownloadClientDraft) { d.SeriesCategory = "tv\nseries" }},
		{"a category too long", func(d *core.DownloadClientDraft) { d.SeriesCategory = strings.Repeat("c", 101) }},
		{"a negative limit of downloads", func(d *core.DownloadClientDraft) { limit := -1; d.MaxActiveDownloads = &limit }},
		{"a limit of downloads too high", func(d *core.DownloadClientDraft) { limit := 10001; d.MaxActiveDownloads = &limit }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draft := valid
			tt.change(&draft)
			_, err := core.NewDownloadClient(draft)
			if !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("NewDownloadClient() error = %v, want ErrInvalid", err)
			}
			if strings.Contains(err.Error(), "secret-pass") {
				t.Errorf("NewDownloadClient() error %q quotes the URL, which holds a password", err)
			}
		})
	}
}

func TestReleaseFileInfoHash(t *testing.T) {
	t.Parallel()

	fromFile, err := core.ReleaseFile{Data: []byte(torrentFile)}.InfoHash()
	if err != nil || len(fromFile) != 40 {
		t.Errorf("InfoHash() of a torrent file = %q, %v; want 40 hexadecimal digits", fromFile, err)
	}
	fromMagnet, err := core.ReleaseFile{Magnet: "magnet:?xt=urn:btih:" + strings.ToUpper(fromFile)}.InfoHash()
	if err != nil || fromMagnet != fromFile {
		t.Errorf("InfoHash() of a magnet link = %q, %v; want %q", fromMagnet, err, fromFile)
	}
	if _, err := (core.ReleaseFile{Data: []byte("<html>")}).InfoHash(); !errors.Is(err, core.ErrInvalidTorrent) {
		t.Errorf("InfoHash() of a web page error = %v, want ErrInvalidTorrent", err)
	}
}

func TestDownloadClientFailureOf(t *testing.T) {
	t.Parallel()

	for want, err := range map[core.DownloadClientFailure]error{
		core.DownloadClientFailureUnreachable:        core.ErrDownloadClientUnreachable,
		core.DownloadClientFailureUnauthorized:       core.ErrDownloadClientUnauthorized,
		core.DownloadClientFailureRejected:           core.ErrDownloadClientRejected,
		core.DownloadClientFailureInvalid:            core.ErrDownloadClientInvalidResponse,
		core.DownloadClientFailurePasswordUnreadable: core.ErrDownloadClientPasswordUnreadable,
		"": errors.New("disk full"),
	} {
		if got := core.DownloadClientFailureOf(err); got != want {
			t.Errorf("DownloadClientFailureOf(%v) = %q, want %q", err, got, want)
		}
	}
}

func TestAGrabFollowsWhatItsClientSays(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	sent := core.Grab{ID: 1, Status: core.GrabSent, GrabbedAt: noon}

	downloading := sent.Followed(core.DownloadState{
		Status: core.GrabDownloading, Progress: 0.4, Left: 600, Speed: 50, ETA: 12 * time.Second, Path: "/downloads/x",
	}, true, noon.Add(time.Minute))
	want := sent
	want.Status, want.Progress, want.Left, want.Speed, want.ETA = core.GrabDownloading, 0.4, 600, 50, 12*time.Second
	want.DownloadPath, want.UpdatedAt = "/downloads/x", noon.Add(time.Minute)
	if downloading != want {
		t.Errorf("Followed(downloading) = %+v\nwant %+v", downloading, want)
	}

	// Once it ended, there is no speed nor time left to speak of; values
	// out of range are brought back in.
	completed := downloading.Followed(core.DownloadState{Status: core.GrabCompleted, Progress: 1.2, Left: -5, Speed: 999, ETA: time.Hour, Path: "/downloads/x"}, true, noon.Add(time.Hour))
	if completed.Status != core.GrabCompleted || completed.Progress != 1 || completed.Left != 0 || completed.Speed != 0 || completed.ETA != 0 {
		t.Errorf("Followed(completed) = %+v, want it whole and at rest", completed)
	}
	failed := downloading.Followed(core.DownloadState{Status: core.GrabFailed, Progress: 0.4, Message: "error"}, true, noon.Add(time.Hour))
	if failed.Status != core.GrabFailed || failed.Message != "error" || failed.Status.Active() {
		t.Errorf("Followed(failed) = %+v, want it failed with the reason", failed)
	}

	// A grab the client does not list is given two minutes to appear.
	if early := sent.Followed(core.DownloadState{}, false, noon.Add(time.Minute)); early != sent {
		t.Errorf("Followed(not listed, a minute later) = %+v, want it unchanged", early)
	}
	missing := downloading.Followed(core.DownloadState{}, false, noon.Add(2*time.Minute))
	if missing.Status != core.GrabMissing || missing.Message == "" || missing.Progress != 0.4 || missing.Speed != 0 || !missing.UpdatedAt.Equal(noon.Add(2*time.Minute)) {
		t.Errorf("Followed(not listed, two minutes later) = %+v, want it missing, its progress kept", missing)
	}

	for status, active := range map[core.GrabStatus]bool{
		core.GrabSent: true, core.GrabQueued: true, core.GrabDownloading: true, core.GrabPaused: true, core.GrabStalled: true,
		core.GrabCompleted: false, core.GrabFailed: false, core.GrabMissing: false,
	} {
		if status.Active() != active {
			t.Errorf("%s.Active() = %v, want %v", status, status.Active(), active)
		}
	}
}

func TestAGrabIsAskedAboutAtThePaceOfItsStatus(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name   string
		status core.GrabStatus
		heard  time.Time
		after  time.Duration
		due    bool
	}{
		{name: "never heard of", status: core.GrabSent, after: 0, due: true},
		{name: "sent, heard just now", status: core.GrabSent, heard: noon, after: time.Second, due: false},
		{name: "downloading, within its pace", status: core.GrabDownloading, heard: noon, after: core.FollowMoving - time.Second, due: false},
		{name: "downloading, at its pace", status: core.GrabDownloading, heard: noon, after: core.FollowMoving, due: true},
		{name: "stalled, at the pace of a download", status: core.GrabStalled, heard: noon, after: core.FollowMoving, due: false},
		{name: "stalled, at its pace", status: core.GrabStalled, heard: noon, after: core.FollowIdle, due: true},
		{name: "queued, within its pace", status: core.GrabQueued, heard: noon, after: core.FollowIdle - time.Second, due: false},
		{name: "paused, at its pace", status: core.GrabPaused, heard: noon, after: core.FollowIdle, due: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			grab := core.Grab{Status: tc.status, GrabbedAt: noon, UpdatedAt: tc.heard}
			if got := grab.FollowDue(noon.Add(tc.after)); got != tc.due {
				t.Errorf("FollowDue(+%s) = %v, want %v", tc.after, got, tc.due)
			}
		})
	}
}

func TestAGrabKeepsWhatItsClientSaysOfTheSwarm(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	moved := noon.Add(-6 * time.Hour)
	swarm := core.Swarm{Known: true, Seeds: 0, SwarmSeeds: 1, Peers: 3, Availability: 0.83}
	grab := core.Grab{ID: 1, Status: core.GrabDownloading, GrabbedAt: noon.Add(-time.Hour)}

	stalled := grab.Followed(core.DownloadState{Status: core.GrabStalled, Progress: 0.83, Swarm: swarm, LastActivity: moved}, true, noon)
	if stalled.Swarm != swarm || !stalled.LastActivity.Equal(moved) {
		t.Errorf("Followed(stalled) = swarm %+v, last activity %s; want %+v, %s", stalled.Swarm, stalled.LastActivity, swarm, moved)
	}

	// What the client is doing is said while the download is under way, not
	// once it ended.
	fetching := grab.Followed(core.DownloadState{Status: core.GrabDownloading, Detail: core.ClientMetadata}, true, noon)
	if fetching.ClientDetail != core.ClientMetadata {
		t.Errorf("Followed(metadata) = detail %q, want %q", fetching.ClientDetail, core.ClientMetadata)
	}
	completed := fetching.Followed(core.DownloadState{Status: core.GrabCompleted, Progress: 1, Detail: core.ClientChecking}, true, noon)
	if completed.ClientDetail != "" {
		t.Errorf("Followed(completed) = detail %q, want none", completed.ClientDetail)
	}
	missing := fetching.Followed(core.DownloadState{}, false, noon.Add(time.Hour))
	if missing.ClientDetail != "" {
		t.Errorf("Followed(missing) = detail %q, want none", missing.ClientDetail)
	}
}

func TestAGrabSaysWhenItsClientIsNextAskedAboutIt(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name   string
		status core.GrabStatus
		heard  time.Time
		want   time.Time
	}{
		{name: "never heard of: at once", status: core.GrabSent, want: noon},
		{name: "downloading", status: core.GrabDownloading, heard: noon, want: noon.Add(core.FollowMoving)},
		{name: "stalled", status: core.GrabStalled, heard: noon, want: noon.Add(core.FollowIdle)},
		{name: "queued", status: core.GrabQueued, heard: noon, want: noon.Add(core.FollowIdle)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			grab := core.Grab{Status: tc.status, GrabbedAt: noon, UpdatedAt: tc.heard}
			if got := grab.FollowAt(); !got.Equal(tc.want) {
				t.Errorf("FollowAt() = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestEachTabOfTheActivityKeepsItsGrabs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		selection core.ActivitySelection
		kept      []core.GrabStatus
		left      []core.GrabStatus
	}{
		{
			name:      "the queue: what is not in the library yet and not given up",
			selection: core.ActivitySelection{Tab: core.ActivityQueue},
			kept: []core.GrabStatus{
				core.GrabSent, core.GrabQueued, core.GrabDownloading, core.GrabPaused, core.GrabStalled, core.GrabCompleted, core.GrabImportFailed,
			},
			left: []core.GrabStatus{core.GrabImported, core.GrabFailed, core.GrabMissing, core.GrabUnneeded},
		},
		{
			name:      "the ended grabs: the rest",
			selection: core.ActivitySelection{Tab: core.ActivityEnded},
			kept:      []core.GrabStatus{core.GrabImported, core.GrabFailed, core.GrabMissing, core.GrabUnneeded},
			left:      []core.GrabStatus{core.GrabSent, core.GrabDownloading, core.GrabCompleted, core.GrabImportFailed},
		},
		{
			name:      "still followed in the client",
			selection: core.ActivitySelection{Active: true},
			kept:      []core.GrabStatus{core.GrabSent, core.GrabQueued, core.GrabDownloading, core.GrabPaused, core.GrabStalled},
			left:      []core.GrabStatus{core.GrabCompleted, core.GrabImportFailed, core.GrabImported},
		},
		{
			name:      "no longer followed",
			selection: core.ActivitySelection{Ended: true},
			kept:      []core.GrabStatus{core.GrabCompleted, core.GrabImportFailed, core.GrabImported, core.GrabFailed, core.GrabMissing, core.GrabUnneeded},
			left:      []core.GrabStatus{core.GrabSent, core.GrabStalled},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			scope := tc.selection.GrabScope()
			for _, status := range tc.kept {
				if !slices.Contains(scope, status) {
					t.Errorf("GrabScope() = %v, want it to keep %s", scope, status)
				}
			}
			for _, status := range tc.left {
				if slices.Contains(scope, status) {
					t.Errorf("GrabScope() = %v, want it to leave %s out", scope, status)
				}
			}
		})
	}
	if scope := (core.ActivitySelection{}).GrabScope(); scope != nil {
		t.Errorf("GrabScope() of no tab = %v, want every status", scope)
	}
}
