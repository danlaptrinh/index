package handlers

import (
	"net/http"
	"strings"

	"homeproxy-reseller/internal/hubgen"
	"homeproxy-reseller/internal/oneindexer"
	"homeproxy-reseller/internal/urlcheck"
)

type ToolsHandler struct {
	checker *urlcheck.Checker
}

func NewToolsHandler(checker *urlcheck.Checker) *ToolsHandler {
	return &ToolsHandler{checker: checker}
}

func (h *ToolsHandler) Precheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LinksText string `json:"linksText"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu kiểm tra URL không hợp lệ")
		return
	}

	urls := oneindexer.ParseLinks(req.LinksText)
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập ít nhất 1 URL hợp lệ (http:// hoặc https://)")
		return
	}
	if len(urls) > 200 {
		urls = urls[:200]
	}

	results := h.checker.CheckBatch(r.Context(), urls, 10)
	clean := make([]string, 0, len(results))
	blocked := 0
	for _, res := range results {
		if res.Indexable {
			clean = append(clean, res.URL)
		} else {
			blocked++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total":          len(results),
		"indexableCount": len(clean),
		"blockedCount":   blocked,
		"results":        results,
		"cleanLinksText": strings.Join(clean, "\n"),
	})
}

func (h *ToolsHandler) ParseSitemap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SitemapURL string `json:"sitemapUrl"`
		MaxURLs    int    `json:"maxUrls"`
		RecentDays int    `json:"recentDays"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu sitemap không hợp lệ")
		return
	}

	items, err := h.checker.ParseSitemap(r.Context(), req.SitemapURL, req.MaxURLs, req.RecentDays)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	locs := make([]string, 0, len(items))
	for _, item := range items {
		locs = append(locs, item.Loc)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"totalFound": len(items),
		"urls":       items,
		"linksText":  strings.Join(locs, "\n"),
	})
}

func (h *ToolsHandler) GenerateHub(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Format    string `json:"format"`
		Title     string `json:"title"`
		HubURL    string `json:"hubUrl"`
		LinksText string `json:"linksText"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu tạo trang Hub không hợp lệ")
		return
	}

	urls := oneindexer.ParseLinks(req.LinksText)
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "Cần ít nhất 1 URL hợp lệ để tạo Hub")
		return
	}
	if len(urls) > 2000 {
		urls = urls[:2000]
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	var filename, contentType, content string
	var err error

	switch format {
	case "rss":
		filename = "backlink-hub-rss.xml"
		contentType = "application/rss+xml; charset=utf-8"
		content, err = hubgen.GenerateRSS(req.Title, req.HubURL, urls)
	case "sitemap":
		filename = "backlink-sitemap.xml"
		contentType = "application/xml; charset=utf-8"
		content, err = hubgen.GenerateSitemap(urls)
	default:
		filename = "backlink-hub.html"
		contentType = "text/html; charset=utf-8"
		content = hubgen.GenerateHTML(req.Title, urls)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể tạo nội dung Hub: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"filename":    filename,
		"contentType": contentType,
		"content":     content,
		"urlCount":    len(urls),
	})
}
