package oneindexer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientWorkflowAndReauth(t *testing.T) {
	var forceExpired atomic.Bool
	var loginCalls atomic.Int32
	var createdPayload map[string]any
	var deletedID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/login/account":
			loginCalls.Add(1)
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["username"] != "tester@example.com" || req["password"] != "secret123" {
				_, _ = w.Write([]byte(`{"status":"error","type":"account","currentAuthority":"guest"}`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "access-token", Value: "jwt-ok", Path: "/"})
			_, _ = w.Write([]byte(`{"status":"ok","type":"account","currentAuthority":"admin"}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/userInfo":
			c, err := r.Cookie("access-token")
			if err != nil || c.Value != "jwt-ok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if forceExpired.Swap(false) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"email":"tester@example.com","token":"2164fe2e-c749-4d8e-bc05-f4f6bd2cc2ff","credit":3133}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/campaigns":
			_, _ = w.Write([]byte(`[{"id":623207,"name":"SEO Camp 1","nlinks":2,"progress":0,"date_added":"2026-11-28T09:22:25Z","links":null,"submitted":false}]`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/campaigns/623207":
			_, _ = w.Write([]byte(`{"id":623207,"name":"SEO Camp 1","nlinks":2,"progress":0,"date_added":"2026-11-28T09:22:25Z","links":"[{\"url\":\"https://a.example/1\",\"status\":\"scheduled\"},{\"url\":\"https://a.example/2\",\"status\":\"submitted\"}]","submitted":false}`))

		case r.Method == http.MethodPut && r.URL.Path == "/api/campaigns":
			_ = json.NewDecoder(r.Body).Decode(&createdPayload)
			_, _ = w.Write([]byte(`{"ok":true}`))

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/campaigns/"):
			deletedID = strings.TrimPrefix(r.URL.Path, "/api/campaigns/")
			_, _ = w.Write([]byte(`"ok"`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := NewClient(srv.URL, "", "")

	info, err := c.Connect(ctx, "tester@example.com", "secret123")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if info.Credit != 3133 || info.Email != "tester@example.com" {
		t.Fatalf("unexpected userInfo: %+v", info)
	}

	// Verify automatic re-auth when 401 occurs
	forceExpired.Store(true)
	info2, err := c.GetUserInfo(ctx)
	if err != nil {
		t.Fatalf("GetUserInfo after 401 reauth failed: %v", err)
	}
	if info2.Credit != 3133 || loginCalls.Load() != 2 {
		t.Fatalf("expected 2 login calls after reauth, got %d", loginCalls.Load())
	}

	list, err := c.ListCampaigns(ctx)
	if err != nil || len(list) != 1 || list[0].ID != 623207 {
		t.Fatalf("unexpected campaigns list: %+v, err=%v", list, err)
	}

	detail, err := c.GetCampaign(ctx, 623207)
	if err != nil || len(detail.Links) != 2 || detail.Links[0].URL != "https://a.example/1" {
		t.Fatalf("unexpected campaign detail: %+v, err=%v", detail, err)
	}

	if err := c.CreateCampaign(ctx, "Batch #2", 3, []string{"https://x.com/1", "https://x.com/2"}); err != nil {
		t.Fatalf("CreateCampaign failed: %v", err)
	}
	if createdPayload["name"] != "Batch #2" || createdPayload["links"] != "https://x.com/1\nhttps://x.com/2" {
		t.Fatalf("unexpected PUT payload: %+v", createdPayload)
	}
	if int(createdPayload["nDays"].(float64)) != 3 {
		t.Fatalf("expected nDays=3, got %v", createdPayload["nDays"])
	}

	if err := c.DeleteCampaign(ctx, 623207); err != nil || deletedID != "623207" {
		t.Fatalf("DeleteCampaign failed: id=%q err=%v", deletedID, err)
	}
}

func TestParseLinks(t *testing.T) {
	raw := "  https://example.com/a  \r\nnot-a-url\nhttps://example.com/a\nhttp://example.org/b\nftp://bad.com\n"
	got := ParseLinks(raw)
	if len(got) != 2 || got[0] != "https://example.com/a" || got[1] != "http://example.org/b" {
		t.Fatalf("unexpected ParseLinks output: %+v", got)
	}
}

func TestEncryptDecryptCredentials(t *testing.T) {
	secret := "super-secret-jwt-key-for-aes-gcm"
	enc, err := EncryptCredentials(secret, "user@1indexer.com", "MyP@ss!2026")
	if err != nil {
		t.Fatalf("EncryptCredentials failed: %v", err)
	}
	email, pw, err := DecryptCredentials(secret, enc)
	if err != nil {
		t.Fatalf("DecryptCredentials failed: %v", err)
	}
	if email != "user@1indexer.com" || pw != "MyP@ss!2026" {
		t.Fatalf("unexpected decrypted values: email=%q pw=%q", email, pw)
	}
	if _, _, err := DecryptCredentials("wrong-secret", enc); err == nil {
		t.Fatal("expected DecryptCredentials to fail with wrong secret")
	}
}
