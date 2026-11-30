package indexnow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHelpers(t *testing.T) {
	k, err := GenerateKey()
	if err != nil || len(k) != 32 || !ValidateKey(k) {
		t.Fatalf("unexpected generated key: %q err=%v", k, err)
	}
	if ValidateKey("short") || ValidateKey("invalid key!") {
		t.Fatal("ValidateKey should reject invalid keys")
	}
	if got := NormalizeHost("HTTPS://PhimVuiHD.net/path?a=1"); got != "phimvuihd.net" {
		t.Fatalf("NormalizeHost returned %q", got)
	}

	matched, skipped := FilterURLsForHost([]string{
		"https://phimvuihd.net/a",
		"https://other.com/b",
		"http://phimvuihd.net/c",
	}, "phimvuihd.net")
	if len(matched) != 2 || skipped != 1 {
		t.Fatalf("unexpected filter result: matched=%d skipped=%d", len(matched), skipped)
	}
}

func TestVerifyKeyFileAndSubmit(t *testing.T) {
	const testKey = "0123456789abcdef0123456789abcdef"

	keySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + testKey + ".txt":
			_, _ = w.Write([]byte("\xef\xbb\xbf" + testKey + "\n"))
		case "/wrong.txt":
			_, _ = w.Write([]byte("wrong-key"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer keySrv.Close()

	var submitStatus int
	var lastPayload map[string]any
	idxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&lastPayload)
		w.WriteHeader(submitStatus)
	}))
	defer idxSrv.Close()

	c := NewClient()
	c.allowCustomEndpoint = true
	c.customEndpoint = idxSrv.URL

	ctx := context.Background()

	ok, code, _, err := c.VerifyKeyFile(ctx, keySrv.URL+"/"+testKey+".txt", testKey)
	if err != nil || !ok || code != http.StatusOK {
		t.Fatalf("expected VerifyKeyFile ok=true, got ok=%v code=%d err=%v", ok, code, err)
	}

	ok, code, _, err = c.VerifyKeyFile(ctx, keySrv.URL+"/wrong.txt", testKey)
	if err != nil || ok || code != http.StatusOK {
		t.Fatalf("expected mismatch ok=false, got ok=%v code=%d err=%v", ok, code, err)
	}

	ok, code, _, err = c.VerifyKeyFile(ctx, keySrv.URL+"/missing.txt", testKey)
	if err != nil || ok || code != http.StatusNotFound {
		t.Fatalf("expected 404 ok=false, got ok=%v code=%d err=%v", ok, code, err)
	}

	submitStatus = http.StatusOK
	res, err := c.Submit(ctx, "global", "example.com", testKey, "", []string{"https://example.com/p1"})
	if err != nil || res.HTTPStatus != http.StatusOK || res.URLCount != 1 {
		t.Fatalf("expected 200 OK submit, got res=%+v err=%v", res, err)
	}
	if lastPayload["keyLocation"] != "https://example.com/"+testKey+".txt" {
		t.Fatalf("unexpected keyLocation: %v", lastPayload["keyLocation"])
	}

	submitStatus = http.StatusAccepted
	res2, err := c.Submit(ctx, "bing", "example.com", testKey, "", []string{"https://example.com/p2"})
	if err != nil || res2.HTTPStatus != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted submit, got res=%+v err=%v", res2, err)
	}

	submitStatus = http.StatusForbidden
	if _, err := c.Submit(ctx, "global", "example.com", testKey, "", []string{"https://example.com/p3"}); err == nil || !strings.Contains(err.Error(), "403 Forbidden") {
		t.Fatalf("expected 403 error, got %v", err)
	}

	if _, err := c.Submit(ctx, "global", "example.com", testKey, "", []string{"https://other.com/p1"}); err == nil {
		t.Fatal("expected error for mismatched host URL")
	}
}
