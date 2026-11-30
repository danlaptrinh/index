package hubgen

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestGenerators(t *testing.T) {
	urls := []string{"https://example.com/1?a=1&b=2", "https://web2.site/post"}

	htmlOut := GenerateHTML(`My <Hub>`, urls)
	if !strings.Contains(htmlOut, "My &lt;Hub&gt;") || !strings.Contains(htmlOut, `content="index, follow"`) {
		t.Fatalf("unexpected HTML output: %s", htmlOut)
	}

	rssOut, err := GenerateRSS("RSS Hub", "https://mysite.com/rss.xml", urls)
	if err != nil {
		t.Fatalf("GenerateRSS failed: %v", err)
	}
	var parsedRSS rssDoc
	if err := xml.Unmarshal([]byte(rssOut), &parsedRSS); err != nil || len(parsedRSS.Channel.Items) != 2 {
		t.Fatalf("invalid RSS XML: %v", err)
	}

	smOut, err := GenerateSitemap(urls)
	if err != nil {
		t.Fatalf("GenerateSitemap failed: %v", err)
	}
	var parsedSM sitemapDoc
	if err := xml.Unmarshal([]byte(smOut), &parsedSM); err != nil || len(parsedSM.URLs) != 2 {
		t.Fatalf("invalid Sitemap XML: %v", err)
	}
}
