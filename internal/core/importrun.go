package core

import "time"

// CopyProgress is how far a copy has come: what it has written out of Size
// (0 when unknown), and whether all of it is written and being flushed to
// disk.
type CopyProgress struct {
	Written  int64
	Size     int64
	Flushing bool
}

// CopyWatch is told how far a copy has come, as it runs (ADR 0062); nil when
// nobody looks.
type CopyWatch func(CopyProgress)

// ImportStep is what an import is doing (ADR 0062).
type ImportStep string

// The steps of an import.
const (
	// ImportPreparing: it reads the download and chooses the files.
	ImportPreparing ImportStep = "preparing"
	// ImportCopying: the bytes of a file are being written.
	ImportCopying ImportStep = "copying"
	// ImportFlushing: a file is written, the system puts it on disk.
	ImportFlushing ImportStep = "flushing"
	// ImportFinishing: the file is there, and is checked, read and
	// recorded; what it replaces leaves.
	ImportFinishing ImportStep = "finishing"
)

// ImportRun is where an import that runs stands now.
type ImportRun struct {
	// ImportProgress counts in BytesDone what is written of the file under
	// way.
	ImportProgress
	Step ImportStep
	// FileBytes is the size of the file under way, FileBytesDone what is
	// written of it.
	FileBytes, FileBytesDone int64
	// Speed is in bytes per second, over SpeedWindow; 0 when nothing moves.
	Speed int64
	// ETA is the time left at the pace of PaceWindow; 0 when unknown.
	ETA time.Duration
	// Idle is how long nothing was written while a file is being copied.
	Idle time.Duration
}

// The spans a copy is measured over.
const (
	SpeedWindow = 10 * time.Second
	PaceWindow  = time.Minute
	// meterStep is the least time between two marks of a meter.
	meterStep = 250 * time.Millisecond
)

// CopyMeter measures how fast bytes are written, from how many were at the
// times it is told.
type CopyMeter struct {
	marks []copyMark
}

type copyMark struct {
	at    time.Time
	bytes int64
}

// Mark tells the meter how many bytes are written in all at a time.
func (m *CopyMeter) Mark(at time.Time, bytes int64) {
	last := len(m.marks) - 1
	if last >= 1 && at.Sub(m.marks[last-1].at) < meterStep {
		// The last mark moves until it is far enough from the one before.
		m.marks[last] = copyMark{at, bytes}

		return
	}
	m.marks = append(m.marks, copyMark{at, bytes})
	// One mark older than the window is kept: what the window starts from.
	drop := 0
	for drop+1 < len(m.marks) && at.Sub(m.marks[drop+1].at) >= PaceWindow {
		drop++
	}
	m.marks = m.marks[drop:]
}

// Rate is how many bytes a second were written over the span that ends at
// now; 0 when nothing was.
func (m *CopyMeter) Rate(now time.Time, span time.Duration) float64 {
	if len(m.marks) < 2 {
		return 0
	}
	from := 0
	for from+1 < len(m.marks) && now.Sub(m.marks[from+1].at) >= span {
		from++
	}
	start, end := m.marks[from], m.marks[len(m.marks)-1]
	elapsed := min(now.Sub(start.at), span)
	if now.Sub(start.at) > span {
		// The span starts between two marks: what was written before it is
		// taken to have come evenly.
		if from+1 == len(m.marks) {
			return 0
		}
		next := m.marks[from+1]
		share := float64(now.Add(-span).Sub(start.at)) / float64(next.at.Sub(start.at))
		start.bytes += int64(share * float64(next.bytes-start.bytes))
	}
	if elapsed <= 0 {
		return 0
	}

	return float64(end.bytes-start.bytes) / elapsed.Seconds()
}
