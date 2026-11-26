package api_test

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

func TestTheLanguagesOfAFileNamedByAnotherToolAreReadAndReadAgain(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	const matrixFile = "The Matrix (1999)/The Matrix (1999) [FR+EN] - Bluray-1080p.mkv"
	writeFile(t, films, matrixFile)
	rootID := int(addRootFolder(t, srv, films, "movie"))

	imports := fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", rootID)
	if resp, result := call(t, srv, http.MethodPost, imports, fmt.Sprintf(`{"folder":%q,"kind":"movie","tmdbId":603}`, matrixFile)); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST folder-imports = %d %v", resp.StatusCode, result)
	}
	_, page := call(t, srv, http.MethodGet, "/api/v1/media?kind=movie", "")
	items, _ := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("GET media = %v, want the film", page)
	}
	film, _ := items[0].(map[string]any)
	if summary, _ := film["summary"].(map[string]any); !reflect.DeepEqual(summary["audioLanguages"], []any{"en", "fr"}) {
		t.Errorf("audio languages = %v, want those of [FR+EN]", summary["audioLanguages"])
	}

	// Read at the import: reading the names again changes nothing.
	resp, reading := call(t, srv, http.MethodPost, "/api/v1/library/name-readings", "")
	if resp.StatusCode != http.StatusOK || reading["read"] != float64(1) || reading["changed"] != float64(0) || reading["probed"] != float64(0) {
		t.Errorf("POST name-readings = %d %v, want one file read and none changed", resp.StatusCode, reading)
	}
}
