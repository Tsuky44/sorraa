package api_test

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// writeFile writes a small file under a root folder, at a path with slashes.
func writeFile(t *testing.T, root, relative string) {
	t.Helper()

	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheFoldersARootFolderHadAreListedThenImported(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	const matrixFile = "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"
	writeFile(t, films, matrixFile)
	writeFile(t, films, "The Matrix Reloaded.mkv")
	writeFile(t, films, "Unknown film.mkv")
	writeFile(t, films, "JustNfo/movie.nfo")
	rootID := int(addRootFolder(t, srv, films, "movie"))
	folders := fmt.Sprintf("/api/v1/root-folders/%d/folders", rootID)

	// One item at a time, to follow the cursor.
	resp, page := call(t, srv, http.MethodGet, folders+"?kind=movie&limit=1", "")
	items, _ := page["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 1 || page["total"] != float64(3) {
		t.Fatalf("GET folders = %d %v (want total 3)", resp.StatusCode, page)
	}
	first, _ := items[0].(map[string]any)
	candidates, _ := first["candidates"].([]any)
	if first["name"] != matrixFile || first["title"] != "The Matrix" || first["year"] != float64(1999) || first["exact"] != true || len(candidates) == 0 {
		t.Fatalf("first item = %v", first)
	}
	candidate, _ := candidates[0].(map[string]any)
	title, _ := candidate["title"].(map[string]any)
	if title["tmdbId"] != float64(603) || candidate["mediaId"] != nil {
		t.Errorf("first candidate = %v, want The Matrix, not in the library yet", candidate)
	}
	cursor, _ := page["nextCursor"].(string)
	if cursor == "" {
		t.Fatal("no cursor although items are left")
	}
	_, rest := call(t, srv, http.MethodGet, folders+"?kind=movie&cursor="+url.QueryEscape(cursor), "")
	items, _ = rest["items"].([]any)
	if len(items) != 2 || rest["nextCursor"] != nil {
		t.Fatalf("GET folders after the cursor = %v, want the two items left", rest)
	}
	if unknown, _ := items[1].(map[string]any); unknown["name"] != "Unknown film.mkv" || len(unknown["candidates"].([]any)) != 0 || unknown["exact"] != false {
		t.Errorf("a file no title is found for = %v", unknown)
	}

	// Brought in: the film is in the library, left alone, its file where it was.
	imports := fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", rootID)
	resp, result := call(t, srv, http.MethodPost, imports, fmt.Sprintf(`{"folder":%q,"kind":"movie","tmdbId":603}`, matrixFile))
	if resp.StatusCode != http.StatusOK || result["created"] != true {
		t.Fatalf("POST folder-imports = %d %v", resp.StatusCode, result)
	}
	media, _ := result["media"].(map[string]any)
	files, _ := media["files"].([]any)
	if media["monitored"] != false || len(files) != 1 {
		t.Fatalf("imported media = %v, want it unmonitored with its file", media)
	}
	if file, _ := files[0].(map[string]any); file["path"] != matrixFile || file["quality"] != "bluray-1080p" {
		t.Errorf("held file = %v", file)
	}
	registered, _ := result["registered"].([]any)
	if len(registered) != 1 || len(result["skipped"].([]any)) != 0 {
		t.Errorf("registered %v, skipped %v", result["registered"], result["skipped"])
	}
	if _, err := os.Stat(filepath.Join(films, "The Matrix (1999)", "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv")); err != nil {
		t.Errorf("the file is no longer where it was: %v", err)
	}
	units, _ := media["units"].([]any)
	if unit, _ := units[0].(map[string]any); unit["status"] != "downloaded" {
		t.Errorf("the film = %v, want it downloaded", unit)
	}

	// The file is no longer listed; the other one can be asked for more.
	_, left := call(t, srv, http.MethodGet, folders+"?kind=movie", "")
	if items, _ := left["items"].([]any); len(items) != 2 {
		t.Errorf("items left = %v, want the two not imported", left)
	}
	resp, result = call(t, srv, http.MethodPost, imports, `{"folder":"The Matrix Reloaded.mkv","kind":"movie","tmdbId":604,"monitoring":"existing"}`)
	media, _ = result["media"].(map[string]any)
	if resp.StatusCode != http.StatusOK || media["monitored"] != true {
		t.Errorf("POST folder-imports with monitoring = %d %v", resp.StatusCode, result)
	}
}

func TestFolderImportProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	writeFile(t, films, "The Matrix (1999)/film.mkv")
	writeFile(t, films, "unavailable.mkv")
	rootID := int(addRootFolder(t, srv, films))
	folders := fmt.Sprintf("/api/v1/root-folders/%d/folders", rootID)
	imports := fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", rootID)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"no kind", http.MethodGet, folders, "", http.StatusBadRequest, "invalid_request"},
		{"an unknown kind", http.MethodGet, folders + "?kind=book", "", http.StatusBadRequest, "invalid_request"},
		{"too many at a time", http.MethodGet, folders + "?kind=movie&limit=51", "", http.StatusBadRequest, "invalid_request"},
		{"a cursor that is none", http.MethodGet, folders + "?kind=movie&cursor=***", "", http.StatusBadRequest, "invalid_request"},
		{"an unknown root folder", http.MethodGet, "/api/v1/root-folders/99/folders?kind=movie", "", http.StatusNotFound, "root_folder_not_found"},
		{"the metadata source down", http.MethodGet, folders + "?kind=movie", "", http.StatusServiceUnavailable, "metadata_unavailable"},
		{"a file that is not there", http.MethodPost, imports, `{"folder":"Absent.mkv","kind":"movie","tmdbId":603}`, http.StatusBadRequest, "folder_not_found"},
		{"a path out of the root folder", http.MethodPost, imports, `{"folder":"../x.mkv","kind":"movie","tmdbId":603}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown monitoring", http.MethodPost, imports, `{"folder":"The Matrix (1999)/film.mkv","kind":"movie","tmdbId":603,"monitoring":"upgrade"}`, http.StatusBadRequest, "invalid_request"},
		{"a title the source does not know", http.MethodPost, imports, `{"folder":"The Matrix (1999)/film.mkv","kind":"movie","tmdbId":999}`, http.StatusNotFound, "title_not_found"},
		{"an unknown root folder to import from", http.MethodPost, "/api/v1/root-folders/99/folder-imports", `{"folder":"The Matrix (1999)/film.mkv","kind":"movie","tmdbId":603}`, http.StatusNotFound, "root_folder_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("%s %s = %d %v, want %d %s", tt.method, tt.path, resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
