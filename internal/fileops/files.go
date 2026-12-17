package fileops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// partialSuffix ends the name a copy is written under until it is whole.
const partialSuffix = ".sorraa-partial"

// TrashFolder is the folder, at the root of a root folder, replaced files
// are moved to (ADR 0016).
const TrashFolder = ".sorraa-trash"

// copyChunk is how much is copied between two looks at the context.
const copyChunk = 4 << 20

// ErrDestinationExists reports a destination that already holds another
// file: nothing is ever overwritten.
var ErrDestinationExists = errors.New("destination already holds another file")

// ErrOutsideRoot reports a destination that is not inside the folder it
// was meant for.
var ErrOutsideRoot = errors.New("destination outside its root folder")

// Journal is the port to where operations are written before they run
// (NF-03, ADR 0016).
type Journal interface {
	// PlanFileOperation records an operation about to run and returns its
	// identifier.
	PlanFileOperation(ctx context.Context, operation core.FileOperation, at time.Time) (int64, error)
	// CloseFileOperation records the end of an operation: done, or failed
	// when failure is not empty.
	CloseFileOperation(ctx context.Context, id int64, failure string, at time.Time) error
	// PlannedFileOperations returns the operations that never ended.
	PlannedFileOperations(ctx context.Context) ([]core.FileOperation, error)
}

// Files moves, links, copies and trashes the files of the library. Every
// operation is journaled before it runs and is atomic at its destination:
// a file of the library is whole or absent.
type Files struct {
	journal Journal
	now     func() time.Time
	shares  ShareOpener
	// probe replaces the question to the operating system about free
	// space; tests set it.
	probe func(path string) (int64, error)
	// rename replaces the renaming of a file into the trash; tests set it.
	rename func(from, to string) error
}

// New returns the file operations, journaled in journal.
func New(journal Journal, now func() time.Time) *Files {
	return &Files{journal: journal, now: now}
}

// Place brings the file source into root, at the relative path given with
// slashes, the way mode says. It returns how it was done: a hard link that
// is not possible (another volume) is done as a copy.
//
// Placing a file that is already there is done. A destination that holds
// another file is never overwritten: ErrDestinationExists. watch is told how
// far a copy has come; it may be nil.
func (f *Files) Place(
	ctx context.Context, mode core.ImportMode, source, root, relative string, watch core.CopyWatch,
) (core.FileOperationKind, error) {
	destination, err := within(root, relative)
	if err != nil {
		return "", err
	}
	if same, err := sameContent(source, destination); err != nil {
		return "", err
	} else if same {
		return kindOf(mode), nil
	}

	kind := kindOf(mode)
	err = f.journaled(ctx, core.FileOperation{Kind: kind, Source: source, Destination: destination}, func() error {
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil { //nolint:gosec // media servers read the library under other users
			return fmt.Errorf("create folder: %w", err)
		}
		switch mode {
		case core.ImportHardlink:
			if os.Link(source, destination) == nil {
				return nil
			}
			// Another volume, or a file system without hard links.
			kind = core.FileOperationCopy

			return f.copyFile(ctx, source, destination, watch)
		case core.ImportMove:
			if os.Rename(source, destination) == nil {
				return nil
			}
			// Another volume: the file is copied whole, then the
			// original goes.
			if err := f.copyFile(ctx, source, destination, watch); err != nil {
				return err
			}

			return os.Remove(source)
		default:
			return f.copyFile(ctx, source, destination, watch)
		}
	})
	if err != nil {
		return "", fmt.Errorf("place %s: %w", relative, err)
	}

	return kind, nil
}

// Trash moves the file at the relative path of root into the trash of
// that root folder, and returns where it is now, relative to root. A file
// that is not there is nothing to trash: "" is returned.
//
// A root folder may be spread over several disks that answer as one (a pool):
// a file stays on its disk when it is renamed, and a disk that is full has
// no room even for the folder of the trash. The file is then copied to the
// trash, where the pool puts it on a disk that has room, and the original
// goes. When no disk has room for it, the file stays where it is and the
// error wraps core.ErrNotEnoughSpace.
func (f *Files) Trash(ctx context.Context, root, relative string) (string, error) {
	return f.TrashWatched(ctx, root, relative, nil)
}

// TrashWatched is Trash, telling watch how far the copy has come when the
// disk of the file has no room to move it to the trash: a file moved is
// told nothing. watch may be nil.
func (f *Files) TrashWatched(ctx context.Context, root, relative string, watch core.CopyWatch) (string, error) {
	source, err := within(root, relative)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(source); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", fmt.Errorf("trash %s: %w", relative, err)
	}

	// The day of the local clock: the trash is emptied at local midnight.
	day := f.now().Format(trashDay)
	base := filepath.Base(source)
	trashed := TrashFolder + "/" + day + "/" + base
	// A file of the same name trashed the same day keeps its own place.
	for n := 1; ; n++ {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(trashed))); errors.Is(err, fs.ErrNotExist) {
			break
		}
		trashed = TrashFolder + "/" + day + "/" + strconv.Itoa(n) + "-" + base
	}
	destination := filepath.Join(root, filepath.FromSlash(trashed))

	err = f.journaled(ctx, core.FileOperation{Kind: core.FileOperationTrash, Source: source, Destination: destination}, func() error {
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil { //nolint:gosec // as the library
			return fmt.Errorf("create folder: %w", err)
		}
		rename := os.Rename
		if f.rename != nil {
			rename = f.rename
		}
		err := rename(source, destination)
		if err == nil || !isNoSpace(err) {
			return err
		}
		// The disk the file is on is full: another one may hold its copy.
		if err := f.copyFile(ctx, source, destination, watch); err != nil {
			return err
		}

		return os.Remove(source)
	})
	if err != nil {
		if isNoSpace(err) && !errors.Is(err, core.ErrNotEnoughSpace) {
			err = fmt.Errorf("%w: %w", core.ErrNotEnoughSpace, err)
		}

		return "", fmt.Errorf("trash %s: %w", relative, err)
	}

	return trashed, nil
}

// Restore brings a file back from the trash of root to the relative path it
// was trashed from, as when an import that replaced it did not hold. A
// destination that holds a file is never overwritten: ErrDestinationExists.
func (f *Files) Restore(ctx context.Context, root, trashed, relative string) error {
	return f.move(ctx, "restore", root, trashed, relative)
}

// move gives a file of root another relative path, journaled; verb names
// the operation in errors.
func (f *Files) move(ctx context.Context, verb, root, from, relative string) error {
	source, err := within(root, from)
	if err != nil {
		return err
	}
	destination, err := within(root, relative)
	if err != nil {
		return err
	}
	caseOnly := false
	if dstInfo, err := os.Stat(destination); err == nil {
		srcInfo, srcErr := os.Stat(source)
		if srcErr == nil && os.SameFile(srcInfo, dstInfo) && strings.EqualFold(source, destination) && source != destination {
			caseOnly = true
		} else {
			return fmt.Errorf("%s %s: %w", verb, relative, ErrDestinationExists)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s %s: %w", verb, relative, err)
	}

	err = f.journaled(ctx, core.FileOperation{Kind: core.FileOperationMove, Source: source, Destination: destination}, func() error {
		if caseOnly {
			return renameCaseOnly(root, from, relative, source, destination)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil { //nolint:gosec // as the library
			return fmt.Errorf("create folder: %w", err)
		}

		return os.Rename(source, destination)
	})
	if err != nil {
		return fmt.Errorf("%s %s: %w", verb, relative, err)
	}

	return nil
}

// renameCaseOnly renames directory segments and the final file when only letter
// casing differs on a case-insensitive filesystem.
func renameCaseOnly(root, from, to, source, destination string) error {
	fromParts := strings.Split(strings.Trim(from, "/"), "/")
	toParts := strings.Split(strings.Trim(to, "/"), "/")
	cur := filepath.Clean(root)
	// Rename any directory segment whose casing changed.
	for i := 0; i < len(fromParts)-1 && i < len(toParts)-1; i++ {
		if fromParts[i] != toParts[i] && strings.EqualFold(fromParts[i], toParts[i]) {
			if err := os.Rename(filepath.Join(cur, fromParts[i]), filepath.Join(cur, toParts[i])); err != nil {
				return err
			}
		}
		cur = filepath.Join(cur, toParts[i])
	}
	// If the directory depth matches and only the base name differs in case,
	// rename the file in place inside the (now properly cased) directory.
	currentSource := filepath.Join(filepath.Dir(destination), filepath.Base(source))
	if currentSource != destination {
		return os.Rename(currentSource, destination)
	}

	return nil
}

// Rename gives the file at the relative path `from` of root another relative
// path, as when the title of an episode arrives after the file was placed.
// A destination that holds a file is never overwritten:
// ErrDestinationExists.
func (f *Files) Rename(ctx context.Context, root, from, to string) error {
	return f.move(ctx, "rename", root, from, to)
}

// RenameFolder gives the folder at the relative path `from` of root another
// relative path, with all it holds, in one rename (ADR 0081). A destination
// that is there is never written into: ErrDestinationExists, unless it is
// the folder itself under other letter case. A disk that cannot rename the
// folder (another volume) leaves it where it is.
func (f *Files) RenameFolder(ctx context.Context, root, from, to string) error {
	source, err := within(root, from)
	if err != nil {
		return err
	}
	destination, err := within(root, to)
	if err != nil {
		return err
	}
	srcInfo, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("rename folder %s: %w", from, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("rename folder %s: not a folder", from)
	}
	if dstInfo, err := os.Stat(destination); err == nil {
		if !os.SameFile(srcInfo, dstInfo) || source == destination {
			return fmt.Errorf("rename folder %s: %w", to, ErrDestinationExists)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("rename folder %s: %w", to, err)
	}

	err = f.journaled(ctx, core.FileOperation{Kind: core.FileOperationMove, Source: source, Destination: destination}, func() error {
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil { //nolint:gosec // as the library
			return fmt.Errorf("create folder: %w", err)
		}

		return os.Rename(source, destination)
	})
	if err != nil {
		return fmt.Errorf("rename folder %s: %w", from, err)
	}

	return nil
}

// Recover settles the operations a stop of the service interrupted: what
// they left half-written is removed, and each is closed as what it came to.
// An operation whose result is whole at its destination was finished but not
// written down: it is closed as done, and a move that only lacked removing
// its original gets it. The others are closed as failed, and what planned
// them runs again.
func (f *Files) Recover(ctx context.Context) error {
	planned, err := f.journal.PlannedFileOperations(ctx)
	if err != nil {
		return fmt.Errorf("recover file operations: %w", err)
	}
	for _, operation := range planned {
		if err := os.Remove(operation.Destination + partialSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("recover file operation %d: %w", operation.ID, err)
		}
		failure, err := f.settle(operation)
		if err != nil {
			return fmt.Errorf("recover file operation %d: %w", operation.ID, err)
		}
		if err := f.journal.CloseFileOperation(ctx, operation.ID, failure, f.now()); err != nil {
			return fmt.Errorf("recover file operation %d: %w", operation.ID, err)
		}
	}

	return nil
}

// interrupted is why an operation that has to run again was closed.
const interrupted = "interrupted by a stop of the service"

// settle looks at what an interrupted operation left and returns why it
// failed, or "" when it turns out to have been done.
func (f *Files) settle(operation core.FileOperation) (string, error) {
	there, err := os.Stat(operation.Destination)
	if errors.Is(err, fs.ErrNotExist) {
		return interrupted, nil
	}
	if err != nil {
		return "", err
	}
	switch operation.Kind {
	case core.FileOperationTrash:
		from, err := os.Stat(operation.Source)
		if errors.Is(err, fs.ErrNotExist) {
			// The original is gone: the rename happened.
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if !os.SameFile(from, there) && from.Size() == there.Size() {
			// A trash that copied its file whole, the disk of the original
			// being full: the original is still to remove.
			if err := os.Remove(operation.Source); err != nil {
				return "", err
			}

			return "", nil
		}

		return interrupted, nil
	case core.FileOperationLink, core.FileOperationCopy, core.FileOperationMove:
		from, err := os.Stat(operation.Source)
		if errors.Is(err, fs.ErrNotExist) {
			// Only the destination is left: a move that went through.
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if from.IsDir() || there.IsDir() {
			// A folder moves in one rename: both there is one that did not
			// happen, unless they are one folder under other letter case.
			if os.SameFile(from, there) {
				return "", nil
			}

			return interrupted, nil
		}
		if os.SameFile(from, there) || from.Size() == there.Size() {
			// A copy is whole, its partial name having been renamed; a
			// move still has its original to remove.
			if operation.Kind == core.FileOperationMove && !os.SameFile(from, there) {
				if err := os.Remove(operation.Source); err != nil {
					return "", err
				}
			}

			return "", nil
		}

		return interrupted, nil
	}

	return interrupted, nil
}

// maxEntries bounds the files listed under one path.
const maxEntries = 10000

// List returns the files at path: the file itself, or every file under the
// folder. It returns an error wrapping fs.ErrNotExist when nothing is
// there.
func (f *Files) List(path string) ([]core.DownloadedFile, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	if !info.IsDir() {
		return []core.DownloadedFile{{Path: info.Name(), Source: path, Size: info.Size()}}, nil
	}

	var entries []core.DownloadedFile
	err = filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(path, file)
		if err != nil {
			return err
		}
		entries = append(entries, core.DownloadedFile{Path: filepath.ToSlash(relative), Source: file, Size: info.Size()})
		if len(entries) > maxEntries {
			return fmt.Errorf("more than %d files", maxEntries)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}

	return entries, nil
}

// journaled writes an operation in the journal, runs it, and writes how it
// ended.
func (f *Files) journaled(ctx context.Context, operation core.FileOperation, run func() error) error {
	id, err := f.journal.PlanFileOperation(ctx, operation, f.now())
	if err != nil {
		return fmt.Errorf("journal: %w", err)
	}

	failure := ""
	runErr := run()
	if runErr != nil {
		failure = runErr.Error()
	}
	// The end is written even when the service is stopping.
	if err := f.journal.CloseFileOperation(context.WithoutCancel(ctx), id, failure, f.now()); err != nil {
		return errors.Join(runErr, fmt.Errorf("journal: %w", err))
	}

	return runErr
}

func kindOf(mode core.ImportMode) core.FileOperationKind {
	switch mode {
	case core.ImportHardlink:
		return core.FileOperationLink
	case core.ImportMove:
		return core.FileOperationMove
	default:
		return core.FileOperationCopy
	}
}

// within returns the path of relative, given with slashes, inside root. It
// refuses whatever would climb out of root.
func within(root, relative string) (string, error) {
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("%w: the root folder is not an absolute path", ErrOutsideRoot)
	}
	local := filepath.FromSlash(relative)
	if relative == "" || !filepath.IsLocal(local) {
		return "", fmt.Errorf("%w: %q", ErrOutsideRoot, relative)
	}

	return filepath.Join(root, local), nil
}

// sameContent tells whether destination already is source: the same file
// (a hard link made earlier), or a file of the same size (a copy made
// earlier). A destination that is another file is ErrDestinationExists.
func sameContent(source, destination string) (bool, error) {
	there, err := os.Stat(destination)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at the destination: %w", err)
	}
	from, err := os.Stat(source)
	if errors.Is(err, fs.ErrNotExist) {
		// Moved earlier: the destination is all there is.
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at the source: %w", err)
	}
	if os.SameFile(from, there) || from.Size() == there.Size() && !there.IsDir() {
		return true, nil
	}

	return false, ErrDestinationExists
}

// copyFile copies source beside destination under a temporary name, then
// renames it: destination is whole or absent.
func (f *Files) copyFile(ctx context.Context, source, destination string, watch core.CopyWatch) error {
	in, err := os.Open(source) //nolint:gosec // the path of a download, given by the import
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer func() { _ = in.Close() }()

	var size int64
	if info, err := in.Stat(); err == nil {
		size = info.Size()
		if err := f.room(filepath.Dir(destination), size); err != nil {
			return err
		}
	}

	return writeWhole(ctx, in, size, destination, watch)
}

// writeWhole writes what in holds, size bytes when known, beside destination
// under a temporary name, then renames it: destination is whole or absent.
// watch is told what is written as it is.
func writeWhole(ctx context.Context, in io.Reader, size int64, destination string, watch core.CopyWatch) (err error) {
	partial := destination + partialSuffix
	out, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644) //nolint:gosec // as the library
	if err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	defer func() {
		if err != nil {
			_ = out.Close()
			_ = os.Remove(partial)
		}
	}()

	written := copied{watch: watch, size: size}
	written.add(0)
	if bulk, ok := in.(io.WriterTo); ok && !isLocalFile(in) {
		// A remote reader reads one packet per round trip through Read, and
		// many at once through WriteTo: over a link with latency, the second
		// is the speed of the link, the first a fraction of it.
		if _, err := bulk.WriteTo(contextWriter{ctx: ctx, w: out, written: &written}); err != nil {
			return fmt.Errorf("copy: %w", err)
		}
	} else {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := io.CopyN(out, in, copyChunk)
			written.add(n)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("copy: %w", err)
			}
		}
	}
	written.flushing()
	if err := out.Sync(); err != nil {
		return fmt.Errorf("flush destination: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close destination: %w", err)
	}
	if err := os.Rename(partial, destination); err != nil {
		return fmt.Errorf("finish copy: %w", err)
	}

	return nil
}

// isLocalFile tells a file of this machine, which the kernel copies faster
// than any loop here.
func isLocalFile(in io.Reader) bool {
	_, local := in.(*os.File)

	return local
}

// copied counts what a copy has written, for whoever watches it.
type copied struct {
	watch core.CopyWatch
	bytes int64
	size  int64
}

func (c *copied) add(n int64) {
	c.bytes += n
	if c.watch != nil {
		c.watch(core.CopyProgress{Written: c.bytes, Size: c.size})
	}
}

func (c *copied) flushing() {
	if c.watch != nil {
		c.watch(core.CopyProgress{Written: c.bytes, Size: c.size, Flushing: true})
	}
}

// contextWriter stops writing once the context is done, and counts what it
// writes.
type contextWriter struct {
	ctx context.Context //nolint:containedctx // a writer lives as long as one copy
	w   io.Writer

	written *copied
}

func (c contextWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}

	n, err := c.w.Write(p)
	c.written.add(int64(n))

	return n, err
}

// IsPartial tells a file a copy left half-written.
func IsPartial(name string) bool {
	return strings.HasSuffix(name, partialSuffix)
}
