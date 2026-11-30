package fileops_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// memoryShare is a remote share kept in memory: file path to content.
type memoryShare struct {
	files   map[string]string
	removed []string
	// breakAfter, when not 0, makes a read fail after that many bytes.
	breakAfter int
}

func (m *memoryShare) List(_ context.Context, folder string) ([]core.RemoteEntry, error) {
	if content, found := m.files[folder]; found {
		return []core.RemoteEntry{{Size: int64(len(content))}}, nil
	}
	var entries []core.RemoteEntry
	for name, content := range m.files {
		if relative, under := strings.CutPrefix(name, folder+"/"); under {
			entries = append(entries, core.RemoteEntry{Path: relative, Size: int64(len(content))})
		}
	}
	if len(entries) == 0 {
		return nil, fs.ErrNotExist
	}

	return entries, nil
}

func (m *memoryShare) Open(_ context.Context, file string) (io.ReadCloser, error) {
	content, found := m.files[file]
	if !found {
		return nil, fs.ErrNotExist
	}
	var reader io.Reader = strings.NewReader(content)
	if m.breakAfter > 0 {
		reader = io.MultiReader(io.LimitReader(reader, int64(m.breakAfter)), errReader{})
	}

	return io.NopCloser(reader), nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("connection lost") }

func (m *memoryShare) Remove(_ context.Context, file string) error {
	m.removed = append(m.removed, file)
	delete(m.files, file)

	return nil
}

func (*memoryShare) HostKey() string { return "" }
func (*memoryShare) Close() error    { return nil }

func TestListRemoteGivesPathsRelativeToTheDownload(t *testing.T) {
	t.Parallel()

	share := &memoryShare{files: map[string]string{"/seedbox/Film/film.mkv": "video", "/seedbox/Film/Extras/x.mkv": "xx", "/seedbox/single.mkv": "s"}}
	files := fileops.New(&journal{}, time.Now)
	ctx := context.Background()

	got, err := files.ListRemote(ctx, share, 7, "/seedbox/Film")
	if err != nil || len(got) != 2 {
		t.Fatalf("ListRemote(folder) = %+v, %v; want two files", got, err)
	}
	for _, file := range got {
		if file.RemoteShareID != 7 || !strings.HasPrefix(file.Source, "/seedbox/Film/") || strings.HasPrefix(file.Path, "/") {
			t.Errorf("ListRemote(folder) gave %+v, want a source on the share and a path relative to the download", file)
		}
	}

	single, err := files.ListRemote(ctx, share, 7, "/seedbox/single.mkv")
	if want := []core.DownloadedFile{{Path: "single.mkv", Source: "/seedbox/single.mkv", Size: 1, RemoteShareID: 7}}; err != nil || !reflect.DeepEqual(single, want) {
		t.Errorf("ListRemote(file) = %+v, %v; want %+v", single, err, want)
	}
	if _, err := files.ListRemote(ctx, share, 7, "/seedbox/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ListRemote(missing) error = %v, want fs.ErrNotExist", err)
	}
}

func TestPlaceFromRemoteCopiesWholeAndMovesOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	j := &journal{}
	files := fileops.New(j, time.Now)

	share := &memoryShare{files: map[string]string{"/seedbox/a.mkv": "video", "/seedbox/b.mkv": "other"}}
	// A hard link cannot cross machines: the file is copied, and stays.
	kind, err := files.PlaceFromRemote(ctx, share, core.ImportHardlink, "/seedbox/a.mkv", 5, root, "Film/a.mkv", nil)
	if err != nil || kind != core.FileOperationCopy {
		t.Fatalf("PlaceFromRemote(hardlink) = %q, %v; want a copy", kind, err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "Film", "a.mkv")); string(got) != "video" || len(share.removed) != 0 {
		t.Errorf("after a hard link request: file %q, removed %v; want the content copied and the original kept", got, share.removed)
	}

	if _, err := files.PlaceFromRemote(ctx, share, core.ImportMove, "/seedbox/b.mkv", 5, root, "Film/b.mkv", nil); err != nil {
		t.Fatalf("PlaceFromRemote(move) error = %v", err)
	}
	if !reflect.DeepEqual(share.removed, []string{"/seedbox/b.mkv"}) {
		t.Errorf("removed %v from the share, want only the file moved", share.removed)
	}
	if got := j.kinds(); !reflect.DeepEqual(got, []string{"copy: done", "copy: done"}) {
		t.Errorf("journal = %v, want both copies written before and closed after", got)
	}
}

func TestPlaceFromRemoteIsAtomicAndNeverOverwrites(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	j := &journal{}
	files := fileops.New(j, time.Now)

	// A copy that breaks leaves nothing at the destination, nor a partial file.
	broken := &memoryShare{files: map[string]string{"/seedbox/a.mkv": strings.Repeat("v", 100)}, breakAfter: 10}
	if _, err := files.PlaceFromRemote(ctx, broken, core.ImportCopy, "/seedbox/a.mkv", 100, root, "Film/a.mkv", nil); err == nil {
		t.Fatal("PlaceFromRemote(broken link) succeeded, want an error")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "Film"))
	if len(entries) != 0 {
		t.Errorf("a copy that broke left %d entries, want none", len(entries))
	}
	if got := j.ends[1]; got == "done" || got == "planned" {
		t.Errorf("the journal ends the broken copy with %q, want its failure", got)
	}
	if len(broken.removed) != 0 {
		t.Errorf("the original was removed after a failed copy: %v", broken.removed)
	}

	share := &memoryShare{files: map[string]string{"/seedbox/a.mkv": "video"}}
	if err := os.MkdirAll(filepath.Join(root, "Film"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "Film", "a.mkv")
	if err := os.WriteFile(existing, []byte("same!"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The same size: done earlier, nothing to redo.
	if _, err := files.PlaceFromRemote(ctx, share, core.ImportMove, "/seedbox/a.mkv", 5, root, "Film/a.mkv", nil); err != nil {
		t.Errorf("PlaceFromRemote(already there) error = %v, want it done", err)
	}
	// Another size: another file, never overwritten.
	if _, err := files.PlaceFromRemote(ctx, share, core.ImportCopy, "/seedbox/a.mkv", 99, root, "Film/a.mkv", nil); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("PlaceFromRemote(another file there) error = %v, want %v", err, fileops.ErrDestinationExists)
	}
	if _, err := files.PlaceFromRemote(ctx, share, core.ImportCopy, "/seedbox/a.mkv", 5, root, "../escape.mkv", nil); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("PlaceFromRemote(outside) error = %v, want %v", err, fileops.ErrOutsideRoot)
	}
}

// bulkShare serves files whose reader can only be read in bulk, as the SFTP
// one does: Read is one round trip per packet, WriteTo keeps many in flight.
type bulkShare struct{ memoryShare }

func (m *bulkShare) Open(ctx context.Context, file string) (io.ReadCloser, error) {
	in, err := m.memoryShare.Open(ctx, file)
	if err != nil {
		return nil, err
	}

	return bulkReader{in}, nil
}

type bulkReader struct{ io.ReadCloser }

func (bulkReader) Read([]byte) (int, error) { return 0, errors.New("read one packet at a time") }

func (b bulkReader) WriteTo(w io.Writer) (int64, error) { return io.Copy(w, b.ReadCloser) }

func TestPlaceFromRemoteLetsTheSourceStreamInBulk(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	share := &bulkShare{memoryShare{files: map[string]string{"/seedbox/a.mkv": "video"}}}

	files := fileops.New(&journal{}, time.Now)
	if _, err := files.PlaceFromRemote(context.Background(), share, core.ImportCopy, "/seedbox/a.mkv", 5, root, "Film/a.mkv", nil); err != nil {
		t.Fatalf("PlaceFromRemote(bulk source) error = %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "Film", "a.mkv")); string(got) != "video" {
		t.Errorf("copied %q, want the content streamed through WriteTo", got)
	}
}

func TestOpenShareWithoutSharesIsRefused(t *testing.T) {
	t.Parallel()

	if _, err := fileops.New(&journal{}, time.Now).OpenShare(context.Background(), 1); !errors.Is(err, fileops.ErrNoRemoteShares) {
		t.Errorf("OpenShare() error = %v, want %v", err, fileops.ErrNoRemoteShares)
	}
}
