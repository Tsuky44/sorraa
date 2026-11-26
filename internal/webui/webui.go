// Package webui serves the web interface embedded in the binary (ADR 0009).
//
// dist holds the production build of web/, copied there by
// `go run ./tools/dev build`. A binary built without it still starts: the
// interface is then answered by a short notice and the API is unaffected.
package webui

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

const notBuilt = "The web interface is not part of this build. Run `go run ./tools/dev build`."

// assetCacheControl lets a browser keep the files of assets/ for good: the
// build names each after a digest of its content (ADR 0044).
const assetCacheControl = "public, max-age=31536000, immutable"

// Handler serves the embedded interface.
func Handler() http.Handler {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		// Unreachable: "dist" is a valid path of the embedded tree.
		panic(err)
	}

	return handler(dist)
}

// handler serves the files of root and answers index.html for any other
// path, so that client-side routes survive a reload.
func handler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(root, name); err == nil && !info.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", assetCacheControl)
				}
				files.ServeHTTP(w, r)

				return
			}
		}

		index, err := fs.ReadFile(root, "index.html")
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, notBuilt, http.StatusNotFound)

			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
