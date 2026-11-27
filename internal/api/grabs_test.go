package api_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const (
	clientPassword = "client-test-password"
	// grabTorrent is a torrent file small enough to read; grabMagnetHash
	// the info hash of the release that only has a magnet link.
	grabTorrent    = "d8:announce22:http://tracker.example4:infod6:lengthi1e4:name1:aee"
	grabMagnetHash = "89abcdef0123456789abcdef0123456789abcdef"
)

// fakeClient is a qBittorrent that lets "admin" in with clientPassword and
// remembers what it was handed.
type fakeClient struct {
	*httptest.Server

	mu    sync.Mutex
	added []map[string]string
	// contentPath is where the client says its downloads are; swarm, the
	// fields of what it says of the sources, in JSON, when it says any.
	contentPath string
	swarm       string
}

func newFakeClient(t *testing.T) *fakeClient {
	t.Helper()

	f := &fakeClient{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("username") != "admin" || r.FormValue("password") != clientPassword {
			_, _ = w.Write([]byte("Fails."))

			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s"})
		_, _ = w.Write([]byte("Ok."))
	})
	mux.HandleFunc("GET /api/v2/app/version", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("SID"); err != nil {
			w.WriteHeader(http.StatusForbidden)

			return
		}
		_, _ = w.Write([]byte("v5.0.2"))
	})
	mux.HandleFunc("GET /api/v2/torrents/info", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		rows := []string{}
		for _, hash := range strings.Split(r.URL.Query().Get("hashes"), "|") {
			swarm := ""
			if f.swarm != "" {
				swarm = "," + f.swarm
			}
			rows = append(rows, fmt.Sprintf(`{"hash":%q,"state":"uploading","progress":1,"content_path":%q%s}`, hash, f.contentPath, swarm))
		}
		_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
	})
	mux.HandleFunc("POST /api/v2/torrents/add", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("SID"); err != nil {
			w.WriteHeader(http.StatusForbidden)

			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("torrents/add: %v", err)
		}
		entry := map[string]string{"category": r.FormValue("category")}
		if urls := r.FormValue("urls"); urls != "" {
			entry["urls"] = urls
		}
		if file, _, err := r.FormFile("torrents"); err == nil {
			data, _ := io.ReadAll(file)
			entry["file"] = string(data)
		}
		f.mu.Lock()
		f.added = append(f.added, entry)
		f.mu.Unlock()
		_, _ = w.Write([]byte("Ok."))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

// grabIndexer is a Torznab indexer offering three releases of The Matrix:
// one with a torrent file, one with a magnet link, one whose file is a
// login page. Its download addresses hold a passkey.
func grabIndexer(t *testing.T) *httptest.Server {
	t.Helper()

	var srv *httptest.Server
	item := func(name, link string, attrs string) string {
		return "<item><title>" + name + "</title><guid>" + name + "</guid><size>1073741824</size>" + link + attrs + "</item>"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		enclosure := func(path string) string {
			return `<enclosure url="` + srv.URL + path + `?passkey=RECORDED-KEY" length="1073741824" type="application/x-bittorrent"/>`
		}
		_, _ = fmt.Fprint(w, `<?xml version="1.0"?><rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`+
			item("The.Matrix.1999.1080p.BluRay.x264-FILE", enclosure("/dl/file"), `<torznab:attr name="seeders" value="30"/>`)+
			item("The.Matrix.1999.1080p.BluRay.x264-MAGNET", "",
				`<torznab:attr name="seeders" value="20"/><torznab:attr name="magneturl" value="magnet:?xt=urn:btih:`+grabMagnetHash+`&amp;dn=x"/>`)+
			item("The.Matrix.1999.1080p.BluRay.x264-PAGE", enclosure("/dl/page"), `<torznab:attr name="seeders" value="10"/>`)+
			`</channel></rss>`)
	})
	mux.HandleFunc("/dl/file", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(grabTorrent)) })
	mux.HandleFunc("/dl/page", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>Please log in</html>")) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

// searchIDs searches media 1 and returns the id of each release by the end
// of its name.
func searchIDs(t *testing.T, srv *httptest.Server) map[string]string {
	t.Helper()

	resp, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("search: status %d, body %v", resp.StatusCode, search)
	}
	ids := map[string]string{}
	for _, item := range search["releases"].([]any) {
		found, _ := item.(map[string]any)
		name, _ := found["name"].(string)
		id, _ := found["id"].(string)
		if id == "" {
			t.Fatalf("release %q has no id", name)
		}
		ids[name[strings.LastIndex(name, "-")+1:]] = id
	}

	return ids
}

func TestGrabARelease(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	indexer := grabIndexer(t)
	client := newFakeClient(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers", `{"name":"Tracker","protocol":"torznab","url":"`+indexer.URL+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST indexer: status %d, body %v", resp.StatusCode, created)
	}
	if resp, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST media: status %d, body %v", resp.StatusCode, added)
	}
	ids := searchIDs(t, srv)

	// Without a download client there is nowhere to send the release.
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["FILE"]+`"}`); resp.StatusCode != http.StatusConflict || problem["code"] != "no_download_client" {
		t.Fatalf("grab without client: status %d, body %v; want 409 no_download_client", resp.StatusCode, problem)
	}

	resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients",
		`{"name":"qBit","kind":"qbittorrent","url":"`+client.URL+`","username":"admin","password":"wrong"}`)
	wantClient := map[string]any{
		"id": 1.0, "name": "qBit", "kind": "qbittorrent", "protocol": "torrent", "url": client.URL, "username": "admin", "hasPassword": true,
		"enabled": true, "priority": 1.0, "movieCategory": "sorraa-movies", "seriesCategory": "sorraa-series", "maxActiveDownloads": 50.0,
	}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, wantClient) || resp.Header.Get("Location") != "/api/v1/download-clients/1" {
		t.Fatalf("POST client: status %d, body %v\nwant %v", resp.StatusCode, created, wantClient)
	}

	// A client that refuses the password: an outcome of its test, and a
	// failed grab.
	if _, test := call(t, srv, http.MethodPost, "/api/v1/download-clients/1/test", ""); test["ok"] != false || test["failure"] != "unauthorized" {
		t.Errorf("test with a wrong password = %v, want the unauthorized failure", test)
	}
	resp, problem := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["FILE"]+`"}`)
	if resp.StatusCode != http.StatusBadGateway || problem["code"] != "download_client_unavailable" {
		t.Errorf("grab with a wrong password: status %d, body %v; want 502 download_client_unavailable", resp.StatusCode, problem)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/download-clients/1",
		`{"name":"qBit","kind":"qbittorrent","url":"`+client.URL+`","username":"admin","password":"`+clientPassword+`","movieCategory":"films"}`)
	if resp.StatusCode != http.StatusOK || replaced["movieCategory"] != "films" {
		t.Fatalf("PUT client: status %d, body %v", resp.StatusCode, replaced)
	}
	// Settings that state no password keep the one there is.
	if resp, kept := call(t, srv, http.MethodPut, "/api/v1/download-clients/1",
		`{"name":"qBit","kind":"qbittorrent","url":"`+client.URL+`","username":"admin","movieCategory":"films"}`); resp.StatusCode != http.StatusOK || kept["hasPassword"] != true {
		t.Fatalf("PUT client without password: status %d, body %v", resp.StatusCode, kept)
	}
	if _, test := call(t, srv, http.MethodPost, "/api/v1/download-clients/1/test", ""); test["ok"] != true || test["version"] != "v5.0.2" {
		t.Errorf("test with the right password = %v, want a success and the version", test)
	}

	resp, grab := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["FILE"]+`"}`)
	// A release taken by hand says so, with what the engine thought of it
	// (ADR 0039); the rest of its choice is the engine's own test.
	choice, _ := grab["choice"].(map[string]any)
	decision, _ := choice["decision"].(map[string]any)
	if choice["trigger"] != "manual" || choice["weighed"] != 0.0 || decision["quality"] != "bluray-1080p" {
		t.Errorf("choice of the grab = %v, want taken by hand, with its decision", choice)
	}
	delete(grab, "choice")
	wantGrab := map[string]any{
		"id": 1.0, "mediaId": 1.0, "versionId": 1.0, "indexerId": 1.0, "indexer": "Tracker", "downloadClientId": 1.0, "downloadClient": "qBit",
		"releaseName": "The.Matrix.1999.1080p.BluRay.x264-FILE", "protocol": "torrent", "size": 1073741824.0,
		"status": "sent", "grabbedAt": "2026-10-09T10:00:00Z", "progress": 0.0, "sizeLeft": 0.0, "speed": 0.0,
		// Sent since it was taken (ADR 0054).
		"statusSince": "2026-10-09T10:00:00Z",
	}
	// The info hash is not worked out here: any 40 hexadecimal digits.
	hash, _ := grab["downloadId"].(string)
	wantGrab["downloadId"] = hash
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(grab, wantGrab) || len(hash) != 40 {
		t.Fatalf("grab: status %d, body %v\nwant %v", resp.StatusCode, grab, wantGrab)
	}
	_, magnet := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["MAGNET"]+`"}`)
	if magnet["downloadId"] != grabMagnetHash {
		t.Errorf("grab of a magnet link = %v, want the hash of the link as download id", magnet)
	}

	// The client got the file itself, then the magnet link, each filed
	// under the category of films.
	client.mu.Lock()
	wantAdded := []map[string]string{
		{"category": "films", "file": grabTorrent},
		{"category": "films", "urls": "magnet:?xt=urn:btih:" + grabMagnetHash + "&dn=x"},
	}
	if !reflect.DeepEqual(client.added, wantAdded) {
		t.Errorf("the client was handed %v\nwant %v", client.added, wantAdded)
	}
	client.mu.Unlock()

	// What the indexer serves in place of the file is not handed over.
	resp, problem = call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["PAGE"]+`"}`)
	detail, _ := problem["detail"].(string)
	if resp.StatusCode != http.StatusBadGateway || problem["code"] != "indexer_unavailable" || strings.Contains(detail, "RECORDED-KEY") || strings.Contains(detail, "://") {
		t.Errorf("grab of a page: status %d, body %v; want 502 indexer_unavailable, without the address", resp.StatusCode, problem)
	}
	resp, problem = call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"NOTANID"}`)
	if resp.StatusCode != http.StatusGone || problem["code"] != "release_expired" {
		t.Errorf("grab of an unknown release: status %d, body %v; want 410 release_expired", resp.StatusCode, problem)
	}

	// The grabs, the latest first, a page at a time.
	_, list := call(t, srv, http.MethodGet, "/api/v1/grabs?mediaId=1&limit=1", "")
	items, _ := list["items"].([]any)
	cursor, _ := list["nextCursor"].(string)
	if len(items) != 1 || items[0].(map[string]any)["id"] != 2.0 || cursor == "" {
		t.Fatalf("GET grabs = %v, want the latest grab and a cursor", list)
	}
	_, next := call(t, srv, http.MethodGet, "/api/v1/grabs?limit=1&cursor="+cursor, "")
	// A listed grab also says which media it is for, and, never heard of,
	// that its client is asked about it at once.
	listed := map[string]any{"mediaTitle": "The Matrix", "nextCheckAt": "2026-10-09T10:00:00Z"}
	for key, value := range grab {
		listed[key] = value
	}
	if items, _ := next["items"].([]any); len(items) == 1 {
		delete(items[0].(map[string]any), "choice")
	}
	if items, _ := next["items"].([]any); len(items) != 1 || !reflect.DeepEqual(items[0], listed) || next["nextCursor"] != nil {
		t.Errorf("GET next grabs = %v, want the first grab and no cursor", next)
	}
	// Both were just handed over: they are the queue.
	if _, queue := call(t, srv, http.MethodGet, "/api/v1/grabs?active=true", ""); len(queue["items"].([]any)) != 2 {
		t.Errorf("GET active grabs = %v, want the two grabs", queue)
	}
	if _, none := call(t, srv, http.MethodGet, "/api/v1/grabs?mediaId=42", ""); len(none["items"].([]any)) != 0 {
		t.Errorf("GET grabs of another media = %v, want none", none)
	}

	// Giving up on the first grab puts its release on the blocklist: the
	// next search rejects it, until it is taken off.
	resp, failed := call(t, srv, http.MethodPost, "/api/v1/grabs/1/fail", "")
	if resp.StatusCode != http.StatusOK || failed["status"] != "failed" || failed["message"] == nil {
		t.Fatalf("fail grab: status %d, body %v; want the grab failed, with why", resp.StatusCode, failed)
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/grabs/1/fail", ""); resp.StatusCode != http.StatusConflict || problem["code"] != "grab_not_active" {
		t.Errorf("fail grab again: status %d, body %v; want 409 grab_not_active", resp.StatusCode, problem)
	}
	_, blocklist := call(t, srv, http.MethodGet, "/api/v1/blocked-releases?mediaId=1", "")
	wantBlocked := []any{map[string]any{
		"id": 1.0, "mediaId": 1.0, "mediaTitle": "The Matrix", "releaseName": "The.Matrix.1999.1080p.BluRay.x264-FILE",
		"indexer": "Tracker", "reason": "marked as failed by the user", "blockedAt": "2026-10-09T10:00:00Z",
		// What identifies it under another name (ADR 0035).
		"infoHash": "8aa9d3c65b0164d222d9b2527a70f125668575ef", "guid": "The.Matrix.1999.1080p.BluRay.x264-FILE",
	}}
	if !reflect.DeepEqual(blocklist["items"], wantBlocked) {
		t.Errorf("GET blocklist = %v\nwant %v", blocklist["items"], wantBlocked)
	}
	rejections := func() []string {
		_, search := call(t, srv, http.MethodPost, "/api/v1/media/1/release-searches", "")
		for _, item := range search["releases"].([]any) {
			if found, _ := item.(map[string]any); strings.HasSuffix(found["name"].(string), "-FILE") {
				return reasons(found)
			}
		}
		t.Fatal("the release is no longer offered")

		return nil
	}
	if got := rejections(); len(got) != 1 || got[0] != "blocklisted" {
		t.Errorf("the blocked release is rejected for %v, want blocklisted", got)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/blocked-releases/1"); code != http.StatusNoContent {
		t.Errorf("DELETE blocked release: status %d, want 204", code)
	}
	if got := rejections(); len(got) != 0 {
		t.Errorf("once off the blocklist the release is rejected for %v, want it accepted", got)
	}

	// No answer ever shows the password or the passkey.
	_, clients := call(t, srv, http.MethodGet, "/api/v1/download-clients", "")
	raw, err := json.Marshal([]any{clients, list, next, grab})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{clientPassword, "RECORDED-KEY", "passkey"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("an answer holds %q: %s", secret, raw)
		}
	}
}

func TestDownloadClientProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"http://127.0.0.1:1"}`); resp.StatusCode != http.StatusCreated || created["hasPassword"] != false {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, created)
	}
	if _, test := call(t, srv, http.MethodPost, "/api/v1/download-clients/1/test", ""); test["ok"] != false || test["failure"] != "unreachable" {
		t.Errorf("test of a client that is not there = %v, want the unreachable failure", test)
	}

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"Gone","kind":"qbittorrent","url":"http://127.0.0.1:1"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, created)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/download-clients/2"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"a removed client to test", http.MethodPost, "/download-clients/2/test", "", http.StatusNotFound, "download_client_not_found"},
		{"a name already used", http.MethodPost, "/download-clients", `{"name":"QBIT","kind":"qbittorrent","url":"http://x.example"}`, http.StatusConflict, "download_client_exists"},
		{"an unknown client software", http.MethodPost, "/download-clients", `{"name":"Other","kind":"utorrent","url":"http://x.example"}`, http.StatusBadRequest, "invalid_request"},
		{"a URL with credentials", http.MethodPost, "/download-clients", `{"name":"Cred","kind":"qbittorrent","url":"http://admin:pw@x.example"}`, http.StatusBadRequest, "invalid_request"},
		{"a priority of zero", http.MethodPost, "/download-clients", `{"name":"Zero","kind":"qbittorrent","url":"http://x.example","priority":0}`, http.StatusBadRequest, "invalid_request"},
		{"a category that is a path", http.MethodPost, "/download-clients", `{"name":"Path","kind":"qbittorrent","url":"http://x.example","seriesCategory":"a/b"}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown client to replace", http.MethodPut, "/download-clients/42", `{"name":"X","kind":"qbittorrent","url":"http://x.example"}`, http.StatusNotFound, "download_client_not_found"},
		{"an unknown client to test", http.MethodPost, "/download-clients/42/test", "", http.StatusNotFound, "download_client_not_found"},
		{"an unknown client to remove", http.MethodDelete, "/download-clients/42", "", http.StatusNotFound, "download_client_not_found"},
		{"an unknown grab to fail", http.MethodPost, "/grabs/42/fail", "", http.StatusNotFound, "grab_not_found"},
		{"an unknown blocked release", http.MethodDelete, "/blocked-releases/42", "", http.StatusNotFound, "blocked_release_not_found"},
		{"a page of the blocklist too large", http.MethodGet, "/blocked-releases?limit=500", "", http.StatusBadRequest, "invalid_request"},
		{"a grab without release", http.MethodPost, "/grabs", `{"releaseId":""}`, http.StatusBadRequest, "invalid_request"},
		{"a page of grabs too large", http.MethodGet, "/grabs?limit=500", "", http.StatusBadRequest, "invalid_request"},
		{"a cursor that is not one", http.MethodGet, "/grabs?cursor=!!", "", http.StatusBadRequest, "invalid_request"},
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
