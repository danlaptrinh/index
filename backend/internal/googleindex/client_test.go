package googleindex

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func generateTestServiceAccountJSON(t *testing.T, tokenURI string) string {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})

	raw, _ := json.Marshal(ServiceAccountJSON{
		Type:        "service_account",
		ProjectID:   "seo-project-1",
		PrivateKey:  string(pemBytes),
		ClientEmail: "bot@seo-project-1.iam.gserviceaccount.com",
		TokenURI:    tokenURI,
	})
	return string(raw)
}

func TestGoogleIndexClientAndCrypto(t *testing.T) {
	var oauthCalls atomic.Int32
	var publishStatus int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			oauthCalls.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"goog-tok-123","expires_in":3600}`))
		case "/publish":
			if r.Header.Get("Authorization") != "Bearer goog-tok-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(publishStatus)
			_, _ = w.Write([]byte(`{"urlNotificationMetadata":{"url":"https://site.com/a"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rawJSON := generateTestServiceAccountJSON(t, srv.URL+"/token")
	sa, err := ParseAndValidateServiceAccount(rawJSON)
	if err != nil {
		t.Fatalf("ParseAndValidateServiceAccount failed: %v", err)
	}

	enc, err := EncryptJSON("test-secret-32-chars", rawJSON)
	if err != nil {
		t.Fatalf("EncryptJSON failed: %v", err)
	}
	dec, err := DecryptJSON("test-secret-32-chars", enc)
	if err != nil || dec != rawJSON {
		t.Fatalf("DecryptJSON mismatch: err=%v", err)
	}

	c := NewClient()
	c.publishEndpoint = srv.URL + "/publish"
	ctx := context.Background()

	publishStatus = http.StatusOK
	res, err := c.Publish(ctx, sa, "https://site.com/a", "URL_UPDATED")
	if err != nil || res.HTTPStatus != 200 {
		t.Fatalf("expected 200 OK, got res=%+v err=%v", res, err)
	}

	// Second call should reuse cached OAuth token
	publishStatus = http.StatusTooManyRequests
	res429, err := c.Publish(ctx, sa, "https://site.com/b", "URL_UPDATED")
	if err == nil || res429.HTTPStatus != 429 || !strings.Contains(res429.Message, "429") {
		t.Fatalf("expected 429 error, got res=%+v err=%v", res429, err)
	}
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected OAuth token to be cached (1 call), got %d", oauthCalls.Load())
	}

	publishStatus = http.StatusForbidden
	res403, err := c.Publish(ctx, sa, "https://site.com/c", "URL_UPDATED")
	if err == nil || res403.HTTPStatus != 403 {
		t.Fatalf("expected 403 error, got res=%+v err=%v", res403, err)
	}
}
