// Package compress compresses the responses of the server with gzip for the
// clients that accept it (ADR 0044): JSON, text and scripts, which shrink
// several times, and nothing else.
package compress

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// minLength is the smallest body of known length worth compressing.
const minLength = 1024

// writers keeps the gzip writers between responses: one costs hundreds of
// kilobytes to make.
var writers = sync.Pool{New: func() any {
	// BestSpeed is a valid level: the error cannot happen.
	w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)

	return w
}}

// Handler compresses what next answers when the request accepts gzip and
// the response is of a type that shrinks. A request for a range of bytes, a
// HEAD and a response already encoded go through as they are.
func Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method == http.MethodHead || r.Header.Get("Range") != "" || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)

			return
		}
		cw := &writer{ResponseWriter: w}
		defer cw.close()
		next.ServeHTTP(cw, r)
	})
}

// acceptsGzip reads an Accept-Encoding header: gzip, or any encoding, not
// refused with a weight of zero.
func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "*" {
			continue
		}
		if q, found := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q="); found {
			if weight, err := strconv.ParseFloat(q, 64); err == nil && weight == 0 {
				continue
			}
		}

		return true
	}

	return false
}

// compressible tells the types that shrink.
func compressible(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch {
	case strings.HasPrefix(mediaType, "text/"):
		return true
	case mediaType == "application/json", strings.HasSuffix(mediaType, "+json"),
		mediaType == "application/javascript", mediaType == "application/xml", mediaType == "image/svg+xml":
		return true
	}

	return false
}

// writer compresses the body once the headers say it is worth it.
type writer struct {
	http.ResponseWriter

	gz      *gzip.Writer
	decided bool
}

func (w *writer) WriteHeader(status int) {
	if !w.decided {
		w.decided = true
		if w.worthIt(status) {
			header := w.Header()
			header.Del("Content-Length")
			header.Del("Accept-Ranges")
			header.Set("Content-Encoding", "gzip")
			gz, _ := writers.Get().(*gzip.Writer)
			gz.Reset(w.ResponseWriter)
			w.gz = gz
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *writer) worthIt(status int) bool {
	header := w.Header()
	if status < http.StatusOK || status == http.StatusNoContent || status == http.StatusNotModified ||
		header.Get("Content-Encoding") != "" || !compressible(header.Get("Content-Type")) {
		return false
	}
	if length, err := strconv.Atoi(header.Get("Content-Length")); err == nil && length < minLength {
		return false
	}

	return true
}

func (w *writer) Write(b []byte) (int, error) {
	if !w.decided {
		if w.Header().Get("Content-Type") == "" {
			// What net/http would do on this first write, done first so that
			// the type is known before deciding.
			w.Header().Set("Content-Type", http.DetectContentType(b))
		}
		w.WriteHeader(http.StatusOK)
	}
	if w.gz != nil {
		return w.gz.Write(b)
	}

	return w.ResponseWriter.Write(b)
}

// Flush sends what is compressed so far.
func (w *writer) Flush() {
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap lets http.ResponseController reach the connection.
func (w *writer) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *writer) close() {
	if w.gz == nil {
		return
	}
	// The client may have gone: there is no one left to tell.
	_ = w.gz.Close()
	w.gz.Reset(io.Discard)
	writers.Put(w.gz)
	w.gz = nil
}
