package compress_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/compress"
)

func TestHandlerCompressesWhatShrinks(t *testing.T) {
	t.Parallel()
	page := `{"items":[` + strings.Repeat(`{"title":"The Matrix"},`, 200) + `{}]}`
	answer := func(contentType string, status int, length bool) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if contentType != "" {
				w.Header().Set("Content-Type", contentType)
			}
			if length {
				w.Header().Set("Content-Length", strconv.Itoa(len(page)))
			}
			if status != http.StatusOK {
				w.WriteHeader(status)
			}
			if status != http.StatusNotModified {
				_, _ = io.WriteString(w, page)
			}
		})
	}
	tests := []struct {
		name     string
		next     http.Handler
		accept   string
		header   map[string]string
		method   string
		wantGzip bool
	}{
		{"JSON for a client that accepts gzip", answer("application/json", http.StatusOK, false), "gzip, deflate, br", nil, http.MethodGet, true},
		{"a problem document", answer("application/problem+json", http.StatusBadRequest, false), "gzip", nil, http.MethodGet, true},
		{"a script of known length", answer("text/javascript; charset=utf-8", http.StatusOK, true), "br;q=1, gzip;q=0.8", nil, http.MethodGet, true},
		{"a type left to sniffing", answer("", http.StatusOK, false), "*", nil, http.MethodGet, true},
		{"a client that does not accept it", answer("application/json", http.StatusOK, false), "br", nil, http.MethodGet, false},
		{"a client that refuses it", answer("application/json", http.StatusOK, false), "gzip;q=0", nil, http.MethodGet, false},
		{"an image", answer("image/jpeg", http.StatusOK, false), "gzip", nil, http.MethodGet, false},
		{"not modified", answer("application/json", http.StatusNotModified, false), "gzip", nil, http.MethodGet, false},
		{"a range of bytes", answer("text/javascript", http.StatusOK, true), "gzip", map[string]string{"Range": "bytes=0-9"}, http.MethodGet, false},
		{"a HEAD", answer("application/json", http.StatusOK, true), "gzip", nil, http.MethodHead, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(tt.method, "/", nil)
			req.Header.Set("Accept-Encoding", tt.accept)
			for key, value := range tt.header {
				req.Header.Set(key, value)
			}
			rec := httptest.NewRecorder()
			compress.Handler(tt.next).ServeHTTP(rec, req)
			resp := rec.Result()

			if got := resp.Header.Get("Content-Encoding") == "gzip"; got != tt.wantGzip {
				t.Fatalf("compressed = %t, want %t (headers %v)", got, tt.wantGzip, resp.Header)
			}
			if resp.Header.Get("Vary") != "Accept-Encoding" {
				t.Errorf("Vary = %q, want Accept-Encoding", resp.Header.Get("Vary"))
			}
			if !tt.wantGzip {
				return
			}
			if resp.Header.Get("Content-Length") != "" || resp.Header.Get("Accept-Ranges") != "" {
				t.Errorf("a compressed body keeps the length or the ranges of the plain one: %v", resp.Header)
			}
			reader, err := gzip.NewReader(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(reader)
			if err != nil || string(body) != page {
				t.Errorf("decompressed body = %q, %v; want the page", body, err)
			}
			if rec.Body.Len() >= len(page)/4 {
				t.Errorf("%d bytes compressed of %d: hardly smaller", rec.Body.Len(), len(page))
			}
		})
	}
}

func TestHandlerLeavesSmallBodiesOfKnownLength(t *testing.T) {
	t.Parallel()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		_, _ = io.WriteString(w, "{}")
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	compress.Handler(next).ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != "{}" {
		t.Errorf("a body of 2 bytes = %q (encoding %q), want it as it is", rec.Body.String(), rec.Header().Get("Content-Encoding"))
	}
}
