package app

import (
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// importTrack follows one import as it runs (ADR 0062): the copy tells it
// what it writes, whoever asks reads it.
type importTrack struct {
	now func() time.Time

	mu    sync.Mutex
	run   core.ImportRun
	meter core.CopyMeter
	// written counts the bytes written by this run, the ones placed before
	// it left out; placed, the size of the files placed.
	written   int64
	placed    int64
	lastWrite time.Time
}

func newImportTrack(now func() time.Time) *importTrack {
	return &importTrack{now: now, run: core.ImportRun{Step: core.ImportPreparing}}
}

// begin tells what the import places, and how much of it is there already.
func (t *importTrack) begin(progress core.ImportProgress) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.run.ImportProgress = progress
	t.placed = progress.BytesDone
}

// file tells that a file is the one being placed.
func (t *importTrack) file(name string, size int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.run.Step = core.ImportFinishing
	t.run.Current, t.run.FileBytes, t.run.FileBytesDone = name, size, 0
	t.lastWrite = t.now()
}

// wrote is the core.CopyWatch of the file being placed.
func (t *importTrack) wrote(progress core.CopyProgress) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if progress.Written != t.run.FileBytesDone || t.run.Step != core.ImportCopying {
		t.lastWrite = now
	}
	t.written += max(progress.Written-t.run.FileBytesDone, 0)
	t.run.FileBytesDone = progress.Written
	t.run.BytesDone = t.placed + progress.Written
	t.run.Step = core.ImportCopying
	if progress.Flushing {
		t.run.Step = core.ImportFlushing
	}
	t.meter.Mark(now, t.written)
}

// finishing tells that the file being placed is written: what is left is to
// check, read and record it.
func (t *importTrack) finishing() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.run.Step = core.ImportFinishing
}

// done tells that the file being placed is in the library.
func (t *importTrack) done(size int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.placed += size
	t.run.FilesDone++
	t.run.BytesDone = t.placed
	t.run.Current, t.run.FileBytes, t.run.FileBytesDone = "", 0, 0
}

// state is where the import stands now.
func (t *importTrack) state() core.ImportRun {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	run := t.run
	if run.Step == core.ImportPreparing {
		return run
	}
	run.Speed = int64(t.meter.Rate(now, core.SpeedWindow))
	if pace := t.meter.Rate(now, core.PaceWindow); pace >= 1 {
		run.ETA = time.Duration(float64(run.Bytes-run.BytesDone) / pace * float64(time.Second))
	}
	if run.Step == core.ImportCopying {
		run.Idle = now.Sub(t.lastWrite)
	}

	return run
}

// ImportRun returns where the import of a grab stands, and whether it runs.
func (i *Importer) ImportRun(grabID int64) (core.ImportRun, bool) {
	i.mu.Lock()
	track, running := i.running[grabID]
	i.mu.Unlock()
	if !running {
		return core.ImportRun{}, false
	}

	return track.state(), true
}

// tracked counts the import of a grab among those under way until the
// function it returns is called.
func (i *Importer) tracked(grabID int64) (*importTrack, func()) {
	track := newImportTrack(i.now)
	i.importing.Add(1)
	i.mu.Lock()
	i.running[grabID] = track
	i.mu.Unlock()

	return track, func() {
		i.importing.Add(-1)
		i.mu.Lock()
		delete(i.running, grabID)
		i.mu.Unlock()
	}
}
