// Package spa serves the embedded Vite single-page app, falling back to
// index.html for any path that isn't a file so the client-side router handles
// deep links and refreshes.
package spa

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

// Handler serves the SPA in distFS's "dist" subdirectory.
func Handler(distFS embed.FS) (http.Handler, error) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("sub dist: %w", err)
	}

	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read dist/index.html: %w", err)
	}

	fileServer := http.FileServerFS(sub)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestedFileExists(sub, r.URL.Path) {
			fileServer.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	}), nil
}

func requestedFileExists(sub fs.FS, urlPath string) bool {
	name := strings.TrimPrefix(urlPath, "/")
	if name == "" {
		return false
	}

	info, err := fs.Stat(sub, name)
	if err != nil {
		return false
	}

	return !info.IsDir()
}
