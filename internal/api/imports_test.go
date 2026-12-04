package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

func quote(t *testing.T, text string) string {
	t.Helper()

	encoded, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}

func TestACompletedDownloadIsImported(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)
	indexer := grabIndexer(t)
	client := newFakeClient(t)
	ctx := context.Background()

	library, downloads := filepath.Join(t.TempDir(), "library"), filepath.Join(t.TempDir(), "downloads")
	for _, dir := range []string{library, downloads} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(downloads, "the.matrix.1999.1080p.bluray.x264-file.mkv"), []byte("the film"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The client is in a container: it calls the downloads /remote.
	client.contentPath = "/remote/the.matrix.1999.1080p.bluray.x264-file.mkv"

	for _, request := range [][2]string{
		{"/root-folders", `{"path":` + quote(t, library) + `}`},
		{"/media", `{"kind":"movie","tmdbId":603,"rootFolderId":1}`},
		{"/indexers", `{"name":"Tracker","protocol":"torznab","url":"` + indexer.URL + `"}`},
		{"/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"` + client.URL + `","username":"admin","password":"` + clientPassword + `"}`},
	} {
		if resp, body := call(t, srv, http.MethodPost, "/api/v1"+request[0], request[1]); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: status %d, body %v", request[0], resp.StatusCode, body)
		}
	}
	ids := searchIDs(t, srv)
	if resp, grab := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["FILE"]+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("grab: status %d, body %v", resp.StatusCode, grab)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", ""); resp.StatusCode != http.StatusConflict || problem["code"] != "grab_not_importable" {
		t.Errorf("import before the download completed: status %d, body %v; want 409 grab_not_importable", resp.StatusCode, problem)
	}

	// What the service does every few seconds: ask the client.
	grabs, isGrabs := services.Grabs.(*app.Grabs)
	if !isGrabs {
		t.Fatal("the grab use cases are not *app.Grabs")
	}
	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() error = %v", err)
	}

	// Without a mapping sorraa looks for /remote on its own disk.
	resp, failed := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", "")
	failedGrab, _ := failed["grab"].(map[string]any)
	message, _ := failedGrab["message"].(string)
	if resp.StatusCode != http.StatusOK || failedGrab["status"] != "import_failed" || !strings.Contains(message, "path mapping") {
		t.Fatalf("import without mapping: status %d, body %v; want it failed, pointing at the path mappings", resp.StatusCode, failed)
	}

	resp, mapping := call(t, srv, http.MethodPost, "/api/v1/path-mappings", `{"downloadClientId":1,"remotePath":"/remote/","localPath":`+quote(t, downloads)+`}`)
	wantMapping := map[string]any{"id": 1.0, "downloadClientId": 1.0, "remotePath": "/remote", "localPath": downloads}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(mapping, wantMapping) {
		t.Fatalf("POST path mapping: status %d, body %v\nwant %v", resp.StatusCode, mapping, wantMapping)
	}

	const name = "The Matrix (1999) Bluray-1080p.mkv"
	resp, imported := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", "")
	importedGrab, _ := imported["grab"].(map[string]any)
	files, _ := imported["imported"].([]any)
	if resp.StatusCode != http.StatusOK || importedGrab["status"] != "imported" || importedGrab["message"] != nil || len(files) != 1 {
		t.Fatalf("import: status %d, body %v; want the grab imported with one file", resp.StatusCode, imported)
	}
	if file, _ := files[0].(map[string]any); file["path"] != name || !reflect.DeepEqual(file["unitIds"], []any{1.0}) {
		t.Errorf("imported file = %v, want %q for the film", files[0], name)
	}
	if content, err := os.ReadFile(filepath.Join(library, filepath.FromSlash(name))); err != nil || string(content) != "the film" {
		t.Errorf("the library holds %q, %v; want the film under its name", content, err)
	}

	// The media says what it holds, and the film is downloaded.
	_, media := call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	held, _ := media["files"].([]any)
	unit, _ := media["units"].([]any)[0].(map[string]any)
	wantFile := map[string]any{
		"id": 1.0, "unitId": 1.0, "versionId": 1.0, "path": name, "absolutePath": core.AbsolutePath(library, name), "size": 8.0, "quality": "bluray-1080p",
		"releaseName": "The.Matrix.1999.1080p.BluRay.x264-FILE", "importedAt": "2026-10-09T10:00:00Z",
	}
	if len(held) != 1 || !reflect.DeepEqual(held[0], wantFile) || unit["status"] != "downloaded" {
		t.Errorf("media: files %v, status %v\nwant %v and downloaded", held, unit["status"], wantFile)
	}

	// A search now weighs releases against that file: the same quality is
	// no upgrade.
	_, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", "")
	for _, item := range search["releases"].([]any) {
		found, _ := item.(map[string]any)
		if got := reasons(found); len(got) == 0 {
			t.Errorf("release %v is accepted although a file of the same quality is held", found["name"])
		}
	}

	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", ""); resp.StatusCode != http.StatusConflict || problem["code"] != "grab_not_importable" {
		t.Errorf("import again: status %d, body %v; want 409 grab_not_importable", resp.StatusCode, problem)
	}

	// The history of the film tells it all, the latest first.
	_, history := call(t, srv, http.MethodGet, "/api/v1/events?mediaId=1", "")
	events, _ := history["items"].([]any)
	var kinds []string
	for _, item := range events {
		event, _ := item.(map[string]any)
		kinds = append(kinds, event["kind"].(string))
	}
	if want := []string{"imported", "import_failed", "grabbed"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("history = %v, want %v", kinds, want)
	}
	wantImported := map[string]any{
		// The start of the import is the event before it, which nobody reads
		// (ADR 0062).
		"id": 4.0, "mediaId": 1.0, "mediaTitle": "The Matrix", "unitId": 1.0, "kind": "imported",
		"releaseName": "The.Matrix.1999.1080p.BluRay.x264-FILE", "quality": "bluray-1080p", "indexer": "Tracker", "downloadClient": "qBit",
		"message": name, "at": "2026-10-09T10:00:00Z",
		// A first file replaces nothing (ADR 0039).
		"replacement": map[string]any{
			"file": map[string]any{"quality": "bluray-1080p", "revision": 1.0, "languages": []any{}, "formatScore": 0.0}, "gains": []any{},
		},
	}
	if !reflect.DeepEqual(events[0], wantImported) {
		t.Errorf("latest event = %v\nwant %v", events[0], wantImported)
	}
	if failed, _ := events[1].(map[string]any); !strings.Contains(failed["message"].(string), "path mapping") {
		t.Errorf("the failed import says %v, want why", failed["message"])
	}
	_, page := call(t, srv, http.MethodGet, "/api/v1/events?limit=1", "")
	if items, _ := page["items"].([]any); len(items) != 1 || page["nextCursor"] == nil {
		t.Errorf("GET events, one at a time = %v; want one event and a cursor", page)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/events?limit=500", ""); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
		t.Errorf("GET events, too many: status %d, body %v; want 400", resp.StatusCode, problem)
	}

	// The history of the film alone, and the file in detail (ADR 0046).
	var aboutFilm []any
	for _, item := range events {
		if event, _ := item.(map[string]any); event["unitId"] == 1.0 {
			aboutFilm = append(aboutFilm, item)
		}
	}
	if _, ofFilm := call(t, srv, http.MethodGet, "/api/v1/events?mediaId=1&unitId=1", ""); len(aboutFilm) == 0 || !reflect.DeepEqual(ofFilm["items"], aboutFilm) {
		t.Errorf("GET events of the film = %v; want those about its unit, %v", ofFilm["items"], aboutFilm)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/events?unitId=0", ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET events of unit 0: status %d, body %v; want 400", resp.StatusCode, problem)
	}
	resp, detailed := call(t, srv, http.MethodGet, "/api/v1/media/1/files", "")
	items, _ := detailed["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 1 {
		t.Fatalf("GET files: status %d, body %v; want the one file", resp.StatusCode, detailed)
	}
	detail, _ := items[0].(map[string]any)
	release, _ := detail["name"].(map[string]any)
	if detail["path"] != name || detail["nameFrom"] != "release" || release["group"] != "FILE" || release["videoCodec"] != "h264" ||
		detail["upgraded"] != false || detail["mediaInfo"] != nil || detail["revision"] != 1.0 {
		t.Errorf("GET files: item %v; want the file, what its release says, never probed", detail)
	}
	versions, _ := detailed["versions"].([]any)
	if terms, _ := versions[0].(map[string]any); len(versions) != 1 || terms["versionId"] != 1.0 || terms["profile"] == nil {
		t.Errorf("GET files: versions %v; want the terms of the profile of the version", versions)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/media/99/files", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET files of an unknown media: status %d, body %v; want 404", resp.StatusCode, problem)
	}

	// A wrong file is taken out, to the trash; the film is looked for again (ADR 0068).
	fileID := strconv.FormatFloat(detail["id"].(float64), 'f', 0, 64)
	if resp, media := call(t, srv, http.MethodDelete, "/api/v1/media/1/files/"+fileID, ""); resp.StatusCode != http.StatusOK || media["files"] != nil {
		t.Errorf("DELETE the file: status %d, body %v; want the film without its file", resp.StatusCode, media)
	}
	if resp, listed := call(t, srv, http.MethodGet, "/api/v1/trash/files", ""); resp.StatusCode != http.StatusOK || len(listed["items"].([]any)) != 1 {
		t.Errorf("GET trash files: status %d, body %v; want the file in the trash", resp.StatusCode, listed)
	}
	if resp, problem := call(t, srv, http.MethodDelete, "/api/v1/media/1/files/"+fileID, ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "media_file_not_found" {
		t.Errorf("DELETE the file twice: status %d, body %v; want 404 media_file_not_found", resp.StatusCode, problem)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"an unknown grab to import", http.MethodPost, "/grabs/42/import", "", http.StatusNotFound, "grab_not_found"},
		{"a remote path already mapped", http.MethodPost, "/path-mappings", `{"downloadClientId":1,"remotePath":"/remote","localPath":"/other"}`, http.StatusConflict, "path_mapping_exists"},
		{"a mapping for an unknown client", http.MethodPost, "/path-mappings", `{"downloadClientId":42,"remotePath":"/a","localPath":"/b"}`, http.StatusNotFound, "download_client_not_found"},
		{"a relative path", http.MethodPost, "/path-mappings", `{"downloadClientId":1,"remotePath":"downloads","localPath":"/b"}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown mapping to remove", http.MethodDelete, "/path-mappings/42", "", http.StatusNotFound, "path_mapping_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestPathMappingsAreListedAndRemoved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"http://127.0.0.1:1"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST client: status %d, body %v", resp.StatusCode, created)
	}
	for _, body := range []string{
		`{"downloadClientId":1,"remotePath":"/downloads/series","localPath":"E:\\Series"}`,
		`{"downloadClientId":1,"remotePath":"/downloads","localPath":"D:\\Torrents\\"}`,
	} {
		if resp, created := call(t, srv, http.MethodPost, "/api/v1/path-mappings", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST mapping: status %d, body %v", resp.StatusCode, created)
		}
	}
	_, list := call(t, srv, http.MethodGet, "/api/v1/path-mappings", "")
	want := []any{
		map[string]any{"id": 2.0, "downloadClientId": 1.0, "remotePath": "/downloads", "localPath": `D:\Torrents`},
		map[string]any{"id": 1.0, "downloadClientId": 1.0, "remotePath": "/downloads/series", "localPath": `E:\Series`},
	}
	if !reflect.DeepEqual(list["items"], want) {
		t.Errorf("GET = %v\nwant %v", list["items"], want)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/path-mappings/2"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/path-mappings", ""); len(list["items"].([]any)) != 1 {
		t.Errorf("GET after the removal = %v, want one mapping", list["items"])
	}
}

func TestAPathMappingIsReplaced(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"http://127.0.0.1:1"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST client: status %d, body %v", resp.StatusCode, created)
	}
	for _, body := range []string{
		`{"downloadClientId":1,"remotePath":"/data","localPath":"/downloads"}`,
		`{"downloadClientId":1,"remotePath":"/series","localPath":"/tv"}`,
	} {
		if resp, created := call(t, srv, http.MethodPost, "/api/v1/path-mappings", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST mapping: status %d, body %v", resp.StatusCode, created)
		}
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/path-mappings/1", `{"downloadClientId":1,"remotePath":"/data/complete/","localPath":"/mnt/downloads"}`)
	want := map[string]any{"id": 1.0, "downloadClientId": 1.0, "remotePath": "/data/complete", "localPath": "/mnt/downloads"}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(replaced, want) {
		t.Errorf("PUT: status %d, body %v\nwant %v", resp.StatusCode, replaced, want)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/path-mappings", ""); !reflect.DeepEqual(list["items"].([]any)[0], want) {
		t.Errorf("GET after the change = %v, want the mapping changed in place", list["items"])
	}

	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"the remote path of another mapping", "/path-mappings/1", `{"downloadClientId":1,"remotePath":"/series","localPath":"/x"}`, http.StatusConflict, "path_mapping_exists"},
		{"an unknown mapping", "/path-mappings/42", `{"downloadClientId":1,"remotePath":"/a","localPath":"/b"}`, http.StatusNotFound, "path_mapping_not_found"},
		{"an unknown client", "/path-mappings/1", `{"downloadClientId":42,"remotePath":"/a","localPath":"/b"}`, http.StatusNotFound, "download_client_not_found"},
		{"a relative path", "/path-mappings/1", `{"downloadClientId":1,"remotePath":"data","localPath":"/b"}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, http.MethodPut, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestImportSettings(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	_, defaults := call(t, srv, http.MethodGet, "/api/v1/settings/import", "")
	wantNaming := map[string]any{
		"movieFolder": "", "movieFile": "{title} ({year}) {quality}", "seriesFolder": "{title} ({year})",
		"seasonFolder": "Season {season:00}", "specialsFolder": "Specials",
		"episodeFile": "{title} - S{season:00}E{episode:00} - {episode_title} {quality}",
		"movieRename": true, "movieReplaceIllegal": true, "movieColon": "space_dash",
		"seriesRename": true, "seriesReplaceIllegal": true, "seriesColon": "space_dash", "multiEpisodeStyle": "scene",
	}
	wantExamples := map[string]any{
		"movie":        "The Matrix (1999) Bluray-1080p.mkv",
		"episode":      "Breaking Bad (2008)/Season 02/Breaking Bad - S02E12 - Phoenix WEB-DL-1080p.mkv",
		"multiEpisode": "Breaking Bad (2008)/Season 02/Breaking Bad - S02E12-E13 - Phoenix + ABQ WEB-DL-1080p.mkv",
		"special":      "Breaking Bad (2008)/Specials/Breaking Bad - S00E01 - Good Cop - Bad Cop WEB-DL-1080p.mkv",
	}
	if tokens, _ := defaults["tokens"].([]any); len(tokens) != 20 || tokens[0] != "title" || tokens[19] != "release" {
		t.Errorf("GET: tokens = %v, want the tokens a template may use", defaults["tokens"])
	}
	if defaults["mode"] != "hardlink" || !reflect.DeepEqual(defaults["naming"], wantNaming) || !reflect.DeepEqual(defaults["examples"], wantExamples) {
		t.Fatalf("GET = %v\nwant hard links, %v and %v", defaults, wantNaming, wantExamples)
	}

	const templates = `{"movieFolder":"{title}","movieFile":"{title}.{year}.{quality}-{group}","seriesFolder":"{title}","seasonFolder":"S{season:00}","episodeFile":"{title}.S{season:00}E{episode:00}"}`
	resp, changed := call(t, srv, http.MethodPut, "/api/v1/settings/import", `{"mode":"copy","naming":`+templates+`}`)
	examples, _ := changed["examples"].(map[string]any)
	if resp.StatusCode != http.StatusOK || changed["mode"] != "copy" || examples["movie"] != "The Matrix/The Matrix.1999.Bluray-1080p-GROUP.mkv" ||
		examples["episode"] != "Breaking Bad/S02/Breaking Bad.S02E12.mkv" {
		t.Errorf("PUT: status %d, body %v; want the copy mode and the examples of the new templates", resp.StatusCode, changed)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/settings/import", ""); !reflect.DeepEqual(read, changed) {
		t.Errorf("GET after the change = %v, want %v", read, changed)
	}

	// The folder of the specials is a template like the others; a client
	// that does not send it gets the default one.
	if changed["naming"].(map[string]any)["specialsFolder"] != "Specials" {
		t.Errorf("PUT without specialsFolder: naming = %v, want the default folder", changed["naming"])
	}
	specials := strings.Replace(templates, `"seasonFolder"`, `"specialsFolder":"S{season:00} extras [{resolution}]","seasonFolder"`, 1)
	if resp, shown := call(t, srv, http.MethodPost, "/api/v1/naming-previews", specials); resp.StatusCode != http.StatusOK ||
		shown["special"] != "Breaking Bad/S00 extras [1080p]/Breaking Bad.S00E01.mkv" {
		t.Errorf("preview of a specials folder: status %d, body %v", resp.StatusCode, shown)
	}

	// A preview saves nothing.
	resp, preview := call(t, srv, http.MethodPost, "/api/v1/naming-previews", strings.Replace(templates, `"{title}.{year}.{quality}-{group}"`, `"{title} [{edition}]"`, 1))
	if resp.StatusCode != http.StatusOK || preview["movie"] != "The Matrix/The Matrix [remastered].mkv" {
		t.Errorf("preview: status %d, body %v; want the film under the previewed template", resp.StatusCode, preview)
	}
	// An empty or omitted movieFolder places the film directly in the root folder.
	flat := strings.Replace(templates, `"movieFolder":"{title}",`, "", 1)
	if resp, flatPreview := call(t, srv, http.MethodPost, "/api/v1/naming-previews", flat); resp.StatusCode != http.StatusOK ||
		flatPreview["movie"] != "The Matrix.1999.Bluray-1080p-GROUP.mkv" {
		t.Errorf("preview without movieFolder: status %d, body %v", resp.StatusCode, flatPreview)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/settings/import", ""); !reflect.DeepEqual(read, changed) {
		t.Errorf("GET after a preview = %v, want the settings unchanged", read)
	}

	for name, body := range map[string]string{
		"an unknown mode":               `{"mode":"symlink","naming":` + templates + `}`,
		"an unknown token":              `{"mode":"copy","naming":` + strings.Replace(templates, "{group}", "{nope}", 1) + `}`,
		"an episode without number":     `{"mode":"copy","naming":` + strings.Replace(templates, "E{episode:00}", "", 1) + `}`,
		"a folder that leaves its root": `{"mode":"copy","naming":` + strings.Replace(templates, `"movieFolder":"{title}"`, `"movieFolder":"../{title}"`, 1) + `}`,
	} {
		if resp, problem := call(t, srv, http.MethodPut, "/api/v1/settings/import", body); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("PUT %s: status %d, body %v; want 400 invalid_request", name, resp.StatusCode, problem)
		}
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/naming-previews", strings.Replace(templates, "{group}", "{nope}", 1)); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
		t.Errorf("preview of an unknown token: status %d, body %v; want 400", resp.StatusCode, problem)
	}
}

func TestNamingOptionsAndTokensOfSonarrAndRadarr(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	const users = `{"movieFolder":"{Movie Title} ({Release Year})","movieFile":"{Movie Title} ({Release Year}) {MediaInfo AudioLanguages} - {Quality Full}",` +
		`"seriesFolder":"{Series TitleYear}","seasonFolder":"Season {season:00}","episodeFile":"{Series Title} - S{season:00} E{episode:00} {MediaInfo AudioLanguages} {Quality Full}"`
	resp, changed := call(t, srv, http.MethodPut, "/api/v1/settings/import",
		`{"mode":"hardlink","naming":`+users+`,"seriesColon":"smart","multiEpisodeStyle":"prefixed_range","movieRename":false}}`)
	examples, _ := changed["examples"].(map[string]any)
	naming, _ := changed["naming"].(map[string]any)
	if resp.StatusCode != http.StatusOK || naming["seriesColon"] != "smart" || naming["multiEpisodeStyle"] != "prefixed_range" || naming["movieRename"] != false ||
		examples["movie"] != "The Matrix (1999)/The.Matrix.1999.REMASTERED.MULTi.1080p.BluRay.DTS-HD.5.1.x264-GROUP.mkv" ||
		examples["multiEpisode"] != "Breaking Bad (2008)/Season 02/Breaking Bad - S02 E12- E13 [EN+FR] WEBDL-1080p.mkv" {
		t.Fatalf("PUT: status %d, body %v; want the options saved and the examples in the user's formats", resp.StatusCode, changed)
	}

	// A client that does not send the options leaves them as they are.
	resp, kept := call(t, srv, http.MethodPut, "/api/v1/settings/import", `{"mode":"hardlink","naming":`+users+`}}`)
	if naming, _ := kept["naming"].(map[string]any); resp.StatusCode != http.StatusOK || naming["seriesColon"] != "smart" || naming["movieRename"] != false {
		t.Errorf("PUT without options: status %d, naming %v; want the options kept", resp.StatusCode, kept["naming"])
	}
	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/settings/import", `{"mode":"hardlink","naming":`+users+`,"movieColon":"comma"}}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT of an unknown colon replacement: status %d, body %v; want 400", resp.StatusCode, problem)
	}

	resp, catalog := call(t, srv, http.MethodGet, "/api/v1/naming-tokens?separator=dot&case=upper", "")
	found := false
	for _, entry := range catalog["tokens"].([]any) {
		token := entry.(map[string]any)
		if token["token"] == "{MOVIE.TITLE}" {
			found = token["movieExample"] == "THE.MATRIX" && token["group"] == "movie" && token["known"] == true
		}
	}
	if resp.StatusCode != http.StatusOK || !found || len(catalog["formats"].([]any)) == 0 {
		t.Errorf("GET /naming-tokens: status %d, body %v; want {MOVIE.TITLE} giving THE.MATRIX and ready formats", resp.StatusCode, catalog)
	}
}

func TestImportSettingsKeepTheSeedRulesAndTheRoomKeptFree(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	_, defaults := call(t, srv, http.MethodGet, "/api/v1/settings/import", "")
	if defaults["seedMinRatio"] != float64(0) || defaults["seedMinHours"] != float64(0) || defaults["minFreeGB"] != float64(0) {
		t.Errorf("GET = %v, want no seed rule and no room kept", defaults)
	}

	naming, _ := json.Marshal(defaults["naming"])
	body := func(extra string) string { return `{"mode":"move","naming":` + string(naming) + extra + `}` }
	resp, changed := call(t, srv, http.MethodPut, "/api/v1/settings/import", body(`,"seedMinRatio":1.5,"seedMinHours":72,"minFreeGB":20`))
	if resp.StatusCode != http.StatusOK || changed["seedMinRatio"] != 1.5 || changed["seedMinHours"] != float64(72) || changed["minFreeGB"] != float64(20) {
		t.Fatalf("PUT: status %d, body %v; want the rules kept", resp.StatusCode, changed)
	}
	// A client that does not know the rules leaves them as they are.
	if resp, kept := call(t, srv, http.MethodPut, "/api/v1/settings/import", body("")); resp.StatusCode != http.StatusOK ||
		kept["seedMinRatio"] != 1.5 || kept["seedMinHours"] != float64(72) || kept["minFreeGB"] != float64(20) {
		t.Errorf("PUT without the rules: status %d, body %v; want them kept", resp.StatusCode, kept)
	}
	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/settings/import", body(`,"seedMinHours":-1`)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT of a negative duration: status %d, body %v; want 400", resp.StatusCode, problem)
	}
}

func TestMetadataSettings(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if _, defaults := call(t, srv, http.MethodGet, "/api/v1/settings/metadata", ""); defaults["language"] != "en-US" {
		t.Fatalf("GET = %v, want en-US until a language is chosen", defaults)
	}
	resp, changed := call(t, srv, http.MethodPut, "/api/v1/settings/metadata", `{"language":"fr-FR"}`)
	if resp.StatusCode != http.StatusOK || changed["language"] != "fr-FR" {
		t.Errorf("PUT: status %d, body %v; want fr-FR", resp.StatusCode, changed)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/settings/metadata", ""); read["language"] != "fr-FR" {
		t.Errorf("GET after the change = %v, want fr-FR", read)
	}
	if resp, _ := call(t, srv, http.MethodPut, "/api/v1/settings/metadata", `{"language":"french"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT of a language that is no code: status %d, want 400", resp.StatusCode)
	}
}
