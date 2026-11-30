package handlers

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func NewSPAHandler(staticDir string) http.Handler {
	absDir, err := filepath.Abs(staticDir)
	if err != nil {
		absDir = staticDir
	}
	indexPath := filepath.Join(absDir, "index.html")
	fileServer := http.FileServer(http.Dir(absDir))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "API endpoint not found")
			return
		}

		cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if cleanPath == "." || cleanPath == "" {
			serveIndex(w, r, indexPath)
			return
		}

		target := filepath.Join(absDir, cleanPath)
		if !strings.HasPrefix(target, absDir) {
			http.NotFound(w, r)
			return
		}

		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			if strings.HasPrefix(cleanPath, "assets"+string(os.PathSeparator)) || strings.HasPrefix(cleanPath, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		serveIndex(w, r, indexPath)
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, indexPath string) {
	if _, err := os.Stat(indexPath); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Frontend chưa được build. Chạy `npm run build` trong thư mục frontend."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, indexPath)
}
