package urlcheck

import (
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Result struct {
	URL               string `json:"url"`
	FinalURL          string `json:"finalUrl"`
	HTTPStatus        int    `json:"httpStatus"`
	Indexable         bool   `json:"indexable"`
	NoIndex           bool   `json:"noIndex"`
	CanonicalMismatch bool   `json:"canonicalMismatch"`
	RedirectedToRoot  bool   `json:"redirectedToRoot"`
	Reason            string `json:"reason"`
	DurationMs        int64  `json:"durationMs"`
}

type SitemapURL struct {
	Loc     string `json:"loc"`
	LastMod string `json:"lastmod,omitempty"`
}

type Checker struct {
	client *http.Client
}

func NewChecker() *Checker {
	return &Checker{
		client: &http.Client{
			Timeout: 8 * time.Second,
		},
	}
}

var (
	metaTagRe      = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	linkTagRe      = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrNameRe     = regexp.MustCompile(`(?is)\bname\s*=\s*["']([^"']+)["']`)
	attrContentRe  = regexp.MustCompile(`(?is)\bcontent\s*=\s*["']([^"']*)["']`)
	attrRelRe      = regexp.MustCompile(`(?is)\brel\s*=\s*["']([^"']+)["']`)
	attrHrefRe     = regexp.MustCompile(`(?is)\bhref\s*=\s*["']([^"']*)["']`)
)

func (c *Checker) CheckBatch(ctx context.Context, urls []string, concurrency int) []Result {
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 20 {
		concurrency = 20
	}

	results := make([]Result, len(urls))
	jobs := make(chan int, len(urls))
	for i := range urls {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	workers := concurrency
	if len(urls) < workers {
		workers = len(urls)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results[idx] = c.checkOne(ctx, urls[idx])
			}
		}()
	}
	wg.Wait()
	return results
}

func (c *Checker) checkOne(ctx context.Context, rawURL string) Result {
	start := time.Now()
	res := Result{
		URL:      rawURL,
		FinalURL: rawURL,
	}

	origParsed, err := url.ParseRequestURI(rawURL)
	if err != nil {
		res.Reason = "URL không hợp lệ"
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		res.Reason = err.Error()
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ProxyIndexChecker/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.client.Do(req)
	if err != nil {
		res.Reason = "Không kết nối được"
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}
	defer resp.Body.Close()

	res.HTTPStatus = resp.StatusCode
	if resp.Request != nil && resp.Request.URL != nil {
		res.FinalURL = resp.Request.URL.String()
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.Reason = fmt.Sprintf("Lỗi HTTP %d", resp.StatusCode)
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	// Check deep path redirecting to root '/'
	if resp.Request != nil && resp.Request.URL != nil {
		origPath := strings.TrimRight(origParsed.Path, "/")
		finalPath := strings.TrimRight(resp.Request.URL.Path, "/")
		if origPath != "" && finalPath == "" {
			res.RedirectedToRoot = true
			res.Reason = "Redirect về trang chủ (/)"
			res.DurationMs = time.Since(start).Milliseconds()
			return res
		}
	}

	// Check X-Robots-Tag headers
	for _, h := range resp.Header.Values("X-Robots-Tag") {
		if containsNoIndex(h) {
			res.NoIndex = true
			res.Reason = "Chặn bởi X-Robots-Tag: noindex"
			res.DurationMs = time.Since(start).Milliseconds()
			return res
		}
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	html := string(bodyBytes)

	if checkMetaNoIndex(html) {
		res.NoIndex = true
		res.Reason = "Chặn bởi thẻ <meta noindex>"
		res.DurationMs = time.Since(start).Milliseconds()
		return res
	}

	if canonical := extractCanonical(html); canonical != "" {
		if cu, err := url.Parse(canonical); err == nil {
			resolved := resp.Request.URL.ResolveReference(cu)
			if !sameNormalizedTarget(resolved, resp.Request.URL) {
				res.CanonicalMismatch = true
			}
		}
	}

	res.Indexable = true
	if res.CanonicalMismatch {
		res.Reason = "200 OK (Cảnh báo: Canonical trỏ URL khác)"
	} else {
		res.Reason = "200 OK — Hợp lệ"
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func containsNoIndex(val string) bool {
	lower := strings.ToLower(val)
	return strings.Contains(lower, "noindex") || strings.Contains(lower, "none")
}

func checkMetaNoIndex(html string) bool {
	for _, tag := range metaTagRe.FindAllString(html, 40) {
		nm := attrNameRe.FindStringSubmatch(tag)
		if len(nm) < 2 {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(nm[1]))
		if nameLower != "robots" && nameLower != "googlebot" {
			continue
		}
		ct := attrContentRe.FindStringSubmatch(tag)
		if len(ct) >= 2 && containsNoIndex(ct[1]) {
			return true
		}
	}
	return false
}

func extractCanonical(html string) string {
	for _, tag := range linkTagRe.FindAllString(html, 60) {
		rel := attrRelRe.FindStringSubmatch(tag)
		if len(rel) < 2 || !strings.EqualFold(strings.TrimSpace(rel[1]), "canonical") {
			continue
		}
		href := attrHrefRe.FindStringSubmatch(tag)
		if len(href) >= 2 {
			return strings.TrimSpace(href[1])
		}
	}
	return ""
}

func sameNormalizedTarget(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Hostname(), b.Hostname()) &&
		strings.TrimRight(a.Path, "/") == strings.TrimRight(b.Path, "/")
}

type xmlSitemapIndex struct {
	Sitemaps []struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
	} `xml:"sitemap"`
}

type xmlURLSet struct {
	URLs []struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
	} `xml:"url"`
}

func (c *Checker) ParseSitemap(ctx context.Context, sitemapURL string, maxURLs int, recentDays int) ([]SitemapURL, error) {
	sitemapURL = strings.TrimSpace(sitemapURL)
	u, err := url.ParseRequestURI(sitemapURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("URL sitemap không hợp lệ")
	}
	if maxURLs <= 0 {
		maxURLs = 500
	}
	if maxURLs > 5000 {
		maxURLs = 5000
	}

	var cutoff time.Time
	if recentDays > 0 {
		cutoff = time.Now().UTC().AddDate(0, 0, -recentDays)
	}

	seen := make(map[string]struct{})
	out := make([]SitemapURL, 0, 128)
	childCount := 0

	if err := c.walkSitemap(ctx, sitemapURL, 0, maxURLs, cutoff, &childCount, seen, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Checker) walkSitemap(
	ctx context.Context,
	sitemapURL string,
	depth int,
	maxURLs int,
	cutoff time.Time,
	childCount *int,
	seen map[string]struct{},
	out *[]SitemapURL,
) error {
	if depth > 2 || len(*out) >= maxURLs {
		return nil
	}

	raw, err := c.fetchXMLBytes(ctx, sitemapURL)
	if err != nil {
		return err
	}

	var idx xmlSitemapIndex
	if err := xml.Unmarshal(raw, &idx); err == nil && len(idx.Sitemaps) > 0 {
		for _, child := range idx.Sitemaps {
			if len(*out) >= maxURLs || *childCount >= 20 {
				break
			}
			loc := strings.TrimSpace(child.Loc)
			if loc == "" {
				continue
			}
			*childCount++
			_ = c.walkSitemap(ctx, loc, depth+1, maxURLs, cutoff, childCount, seen, out)
		}
		return nil
	}

	var set xmlURLSet
	if err := xml.Unmarshal(raw, &set); err != nil {
		return fmt.Errorf("không đọc được XML sitemap: %w", err)
	}

	for _, item := range set.URLs {
		if len(*out) >= maxURLs {
			break
		}
		loc := strings.TrimSpace(item.Loc)
		if loc == "" {
			continue
		}
		if !cutoff.IsZero() && strings.TrimSpace(item.LastMod) != "" {
			if lm, ok := parseLastMod(item.LastMod); ok && lm.Before(cutoff) {
				continue
			}
		}
		if _, dup := seen[loc]; dup {
			continue
		}
		seen[loc] = struct{}{}
		*out = append(*out, SitemapURL{
			Loc:     loc,
			LastMod: strings.TrimSpace(item.LastMod),
		})
	}
	return nil
}

func (c *Checker) fetchXMLBytes(ctx context.Context, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ProxyIndexChecker/1.0)")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không tải được sitemap: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("sitemap trả về HTTP %d", resp.StatusCode)
	}

	var reader io.Reader = resp.Body
	if strings.HasSuffix(strings.ToLower(targetURL), ".gz") || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err == nil {
			defer gz.Close()
			reader = gz
		}
	}

	return io.ReadAll(io.LimitReader(reader, 10<<20))
}

func parseLastMod(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
