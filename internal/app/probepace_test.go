package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// gateProber holds its first call until it is released, and tells whether
// two calls ever ran at once.
type gateProber struct {
	entered, release chan struct{}

	mu         sync.Mutex
	calls      int
	inside     int
	overlapped bool
}

func newGateProber() *gateProber {
	return &gateProber{entered: make(chan struct{}), release: make(chan struct{})}
}

func (p *gateProber) Probe(context.Context, string, string) (core.Tracks, error) {
	p.mu.Lock()
	p.calls++
	first := p.calls == 1
	p.inside++
	p.overlapped = p.overlapped || p.inside > 1
	p.mu.Unlock()

	if first {
		close(p.entered)
		<-p.release
	}

	p.mu.Lock()
	p.inside--
	p.mu.Unlock()

	return core.Tracks{Media: probedMedia()}, nil
}

func (p *gateProber) state() (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.calls, p.overlapped
}

// anotherFilm adds a second film to the library of the fixture, with a
// completed download of its release, and returns its grab.
func anotherFilm(t *testing.T, f importFixture) core.Grab {
	t.Helper()

	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded", ReleaseDate: time.Date(2003, 5, 15, 0, 0, 0, 0, time.UTC)})
	const release = "The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP"
	f.download(t, release+"/the.matrix.reloaded.mkv", 5000)

	return f.completed(t, film, film.Units[0].ID, release, "/remote/"+release)
}

func TestProbeLibraryRestsBetweenTwoFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	f, _, _ := importMulti(t, nil)
	if _, err := f.importer.Import(ctx, anotherFilm(t, f).ID); err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	const rest = 60 * time.Millisecond
	f.importer.WithTrackProber(fakeProber{tracks: core.Tracks{Media: probedMedia()}}, f.db).WithProbePace(rest, 0)
	start := time.Now()
	report, err := f.importer.ProbeLibrary(ctx)
	if err != nil || report.Probed != 2 {
		t.Fatalf("ProbeLibrary() = %+v, %v; want both files probed", report, err)
	}
	if took := time.Since(start); took < rest {
		t.Errorf("two files probed in %s, want a rest of %s between them", took, rest)
	}
}

func TestProbeLibraryGivesWayToAnImport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// A file of the library waits to be probed while a download comes in.
	f, _, _ := importMulti(t, nil)
	grab := anotherFilm(t, f)
	prober := newGateProber()
	f.importer.WithTrackProber(prober, f.db).WithProbePace(0, 5*time.Millisecond)

	imported := make(chan error, 1)
	go func() {
		_, err := f.importer.Import(ctx, grab.ID)
		imported <- err
	}()
	// The import probes the file it placed, and is held there.
	<-prober.entered

	probed := make(chan app.ProbeReport, 1)
	failed := make(chan error, 1)
	go func() {
		report, err := f.importer.ProbeLibrary(ctx)
		failed <- err
		probed <- report
	}()
	time.Sleep(50 * time.Millisecond)
	if calls, overlapped := prober.state(); calls != 1 || overlapped {
		t.Errorf("while the import runs: %d probes, overlapping %v; want the import's alone", calls, overlapped)
	}

	close(prober.release)
	if err := <-imported; err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if err := <-failed; err != nil {
		t.Fatalf("ProbeLibrary() error = %v", err)
	}
	if report := <-probed; report.Probed != 1 {
		t.Errorf("ProbeLibrary() = %+v; want the file of the library probed once the import ended", report)
	}
	if calls, overlapped := prober.state(); calls != 2 || overlapped {
		t.Errorf("in all: %d probes, overlapping %v; want two, one after the other", calls, overlapped)
	}
}
