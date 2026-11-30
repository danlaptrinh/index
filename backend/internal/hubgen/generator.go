package hubgen

import (
	"encoding/xml"
	"fmt"
	"html"
	"strings"
	"time"
)

func GenerateHTML(title string, urls []string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Backlink Index Hub"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n")
	b.WriteString("  <meta charset=\"utf-8\">\n")
	b.WriteString("  <meta name=\"robots\" content=\"index, follow\">\n")
	fmt.Fprintf(&b, "  <title>%s</title>\n", html.EscapeString(title))
	b.WriteString("</head>\n<body>\n")
	fmt.Fprintf(&b, "  <h1>%s</h1>\n", html.EscapeString(title))
	fmt.Fprintf(&b, "  <p>Updated: %s (%d links)</p>\n", html.EscapeString(now), len(urls))
	b.WriteString("  <ol>\n")
	for _, u := range urls {
		esc := html.EscapeString(u)
		fmt.Fprintf(&b, "    <li><a href=\"%s\">%s</a></li>\n", esc, esc)
	}
	b.WriteString("  </ol>\n</body>\n</html>\n")
	return b.String()
}

type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	PubDate     string    `xml:"pubDate"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	GUID    string `xml:"guid"`
	PubDate string `xml:"pubDate"`
}

func GenerateRSS(title, hubURL string, urls []string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Backlink RSS Feed"
	}
	hubURL = strings.TrimSpace(hubURL)
	if hubURL == "" {
		hubURL = "https://example.com/rss.xml"
	}
	now := time.Now().UTC().Format(time.RFC1123Z)

	items := make([]rssItem, 0, len(urls))
	for i, u := range urls {
		items = append(items, rssItem{
			Title:   fmt.Sprintf("%s #%d", title, i+1),
			Link:    u,
			GUID:    u,
			PubDate: now,
		})
	}

	doc := rssDoc{
		Version: "2.0",
		Channel: rssChannel{
			Title:       title,
			Link:        hubURL,
			Description: fmt.Sprintf("Crawl hub containing %d URLs", len(urls)),
			PubDate:     now,
			Items:       items,
		},
	}

	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(raw) + "\n", nil
}

type sitemapDoc struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

func GenerateSitemap(urls []string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	entries := make([]sitemapURL, 0, len(urls))
	for _, u := range urls {
		entries = append(entries, sitemapURL{
			Loc:     u,
			LastMod: now,
		})
	}
	doc := sitemapDoc{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  entries,
	}
	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(raw) + "\n", nil
}
