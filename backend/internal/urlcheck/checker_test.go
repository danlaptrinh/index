package urlcheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheckBatchAndSitemap(t *testing.T) {
	var baseURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte(`<html><head><title>Home</title></head><body>Home</body></html>`))
		case "/ok":
			_, _ = w.Write([]byte(`<html><head><meta name="robots" content="index, follow"></head><body>OK</body></html>`))
		case "/meta-noindex":
			_, _ = w.Write([]byte(`<html><head><meta name="robots" content="noindex, follow"></head><body>No</body></html>`))
		case "/header-noindex":
			w.Header().Set("X-Robots-Tag", "noindex")
			_, _ = w.Write([]byte(`<html><body>Header blocked</body></html>`))
		case "/redirect-root":
			http.Redirect(w, r, baseURL+"/", http.StatusFound)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/sitemap_index.xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>%s/child-sitemap.xml</loc></sitemap>
</sitemapindex>`, baseURL)
		case "/child-sitemap.xml":
			w.Header().Set("Content-Type", "application/xml")
			recent := time.Now().UTC().Format(time.RFC3339)
			old := "2020-01-01T00:00:00Z"
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/ok</loc><lastmod>%s</lastmod></url>
  <url><loc>%s/old-post</loc><lastmod>%s</lastmod></url>
</urlset>`, baseURL, recent, baseURL, old)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL

	checker := NewChecker()
	ctx := context.Background()

	urls := []string{
		baseURL + "/ok",
		baseURL + "/meta-noindex",
		baseURL + "/header-noindex",
		baseURL + "/redirect-root",
		baseURL + "/missing",
	}
	results := checker.CheckBatch(ctx, urls, 4)
	if len(results) != 5 {
		t.Fatalf("expected 5 results, got %d", len(results))
	}
	if !results[0].Indexable || results[0].HTTPStatus != 200 {
		t.Fatalf("expected /ok to be indexable, got %+v", results[0])
	}
	if results[1].Indexable || !results[1].NoIndex {
		t.Fatalf("expected /meta-noindex to be blocked, got %+v", results[1])
	}
	if results[2].Indexable || !results[2].NoIndex {
		t.Fatalf("expected /header-noindex to be blocked, got %+v", results[2])
	}
	if results[3].Indexable || !results[3].RedirectedToRoot {
		t.Fatalf("expected /redirect-root to be flagged, got %+v", results[3])
	}
	if results[4].Indexable || results[4].HTTPStatus != 404 {
		t.Fatalf("expected /missing to be 404 non-indexable, got %+v", results[4])
	}

	allItems, err := checker.ParseSitemap(ctx, baseURL+"/sitemap_index.xml", 100, 0)
	if err != nil || len(allItems) != 2 {
		t.Fatalf("expected 2 sitemap URLs, got %+v err=%v", allItems, err)
	}

	recentItems, err := checker.ParseSitemap(ctx, baseURL+"/sitemap_index.xml", 100, 7)
	if err != nil || len(recentItems) != 1 || recentItems[0].Loc != baseURL+"/ok" {
		t.Fatalf("expected 1 recent sitemap URL, got %+v err=%v", recentItems, err)
	}
}
