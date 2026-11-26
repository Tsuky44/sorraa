package webui

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, root fs.FS, path string) (int, string) {
	t.Helper()

	rec := httptest.NewRecorder()
	handler(root).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}

	return rec.Code, string(body)
}

func TestHandler(t *testing.T) {
	t.Parallel()
	built := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}

	tests := []struct {
		name     string
		root     fs.FS
		path     string
		wantCode int
		wantBody string
	}{
		{"the root is the application", built, "/", http.StatusOK, "<html>app</html>"},
		{"an asset is served as is", built, "/assets/app.js", http.StatusOK, "console.log(1)"},
		{"a client-side route falls back to the application", built, "/media/12", http.StatusOK, "<html>app</html>"},
		{"a directory is not listed", built, "/assets/", http.StatusOK, "<html>app</html>"},
		{"a build without the interface says so", fstest.MapFS{}, "/", http.StatusNotFound, notBuilt + "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, body := get(t, tt.root, tt.path)
			if code != tt.wantCode || body != tt.wantBody {
				t.Errorf("GET %s = %d %q, want %d %q", tt.path, code, body, tt.wantCode, tt.wantBody)
			}
		})
	}
}

func TestAssetsAreKeptForGood(t *testing.T) {
	t.Parallel()
	built := fstest.MapFS{
		"index.html":             {Data: []byte("<html>app</html>")},
		"assets/index-Bb51lH.js": {Data: []byte("console.log(1)")},
		"favicon.svg":            {Data: []byte("<svg/>")},
	}
	for path, want := range map[string]string{
		"/assets/index-Bb51lH.js": assetCacheControl,
		"/":                       "no-cache",
		"/media/12":               "no-cache",
		"/favicon.svg":            "",
	} {
		rec := httptest.NewRecorder()
		handler(built).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("GET %s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}
