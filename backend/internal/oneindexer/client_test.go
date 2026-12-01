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
	var deletedCSRF string

	isAuthed := func(r *http.Request) bool {
		c, err := r.Cookie("session")
		if err != nil || c.Value != "sess-ok" {
			return false
		}
		if forceExpired.Swap(false) {
			return false
		}
		return true
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/login":
			loginCalls.Add(1)
			_ = r.ParseForm()
			if r.FormValue("login") != "tester@example.com" || r.FormValue("password") != "secret123" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`<p class="login-error" role="alert">Wrong email or password.</p>`))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "sess-ok", Path: "/"})
			w.Header().Set("Location", "/campaigns")
			w.WriteHeader(http.StatusSeeOther)

		case r.Method == http.MethodGet && r.URL.Path == "/settings":
			if !isAuthed(r) {
				http.Redirect(w, r, "/login?next=%2Fsettings", http.StatusSeeOther)
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<span class="muted small" title="Signed in as tester@example.com">email</span>
				<p class="big-number">3,133</p>
				<code class="key" id="api-key">2164fe2e-c749-4d8e-bc05-f4f6bd2cc2ff</code>
				<form method="post" action="/settings/api-key"><input type="hidden" name="csrf" value="csrf-tok-1"></form>
			</body></html>`))

		case r.Method == http.MethodGet && r.URL.Path == "/campaigns":
			if !isAuthed(r) {
				http.Redirect(w, r, "/login?next=%2Fcampaigns", http.StatusSeeOther)
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<table class="table"><tbody>
				<tr>
					<td class="name"><a dir="auto" href="/campaigns/623207">SEO Camp 1 &#43; Batch</a></td>
					<td class="num">2</td>
					<td><span class="badge badge-submitted">Submitted</span></td>
					<td title="1 Dec 2026 06:02">55 minutes ago</td>
					<td class="num"><a href="/campaigns/623207/delete">Delete</a></td>
				</tr>
				</tbody></table>
			</body></html>`))

		case r.Method == http.MethodGet && r.URL.Path == "/campaigns/623207":
			if !isAuthed(r) {
				http.Redirect(w, r, "/login?next=%2Fcampaigns%2F623207", http.StatusSeeOther)
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<h1 class="break" dir="auto">SEO Camp 1 &#43; Batch</h1>
				<span class="badge badge-submitted">Submitted</span>
				<dl class="props">
					<dt>Links</dt><dd>2 (2 credits)</dd>
					<dt>Added</dt><dd>1 Dec 2026 06:02 <span class="muted">(55 minutes ago)</span></dd>
				</dl>
				<table class="table compact"><tbody>
					<tr><td class="url"><a href="https://a.example/1">https://a.example/1</a></td></tr>
					<tr><td class="url"><a href="https://a.example/2?x=1&amp;y=2">https://a.example/2?x=1&amp;y=2</a></td></tr>
				</tbody></table>
			</body></html>`))

		case r.Method == http.MethodPost && r.URL.Path == "/api2/campaigns":
			_ = json.NewDecoder(r.Body).Decode(&createdPayload)
			_, _ = w.Write([]byte(`ok`))

		case r.Method == http.MethodGet && r.URL.Path == "/campaigns/623207/delete":
			if !isAuthed(r) {
				http.Redirect(w, r, "/login?next=%2Fcampaigns%2F623207%2Fdelete", http.StatusSeeOther)
				return
			}
			_, _ = w.Write([]byte(`<form method="post" action="/campaigns/623207/delete"><input type="hidden" name="csrf" value="csrf-del-99"></form>`))

		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/campaigns/") && strings.HasSuffix(r.URL.Path, "/delete"):
			if !isAuthed(r) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			_ = r.ParseForm()
			deletedCSRF = r.FormValue("csrf")
			trimmed := strings.TrimPrefix(r.URL.Path, "/campaigns/")
			deletedID = strings.TrimSuffix(trimmed, "/delete")
			w.Header().Set("Location", "/campaigns")
			w.WriteHeader(http.StatusSeeOther)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := NewClient(srv.URL, "", "")

	// Wrong password should return clean error
	if _, err := c.Connect(ctx, "tester@example.com", "wrong"); err == nil || !strings.Contains(err.Error(), "sai email") {
		t.Fatalf("expected invalid credentials error, got %v", err)
	}

	info, err := c.Connect(ctx, "tester@example.com", "secret123")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if info.Credit != 3133 || info.Email != "tester@example.com" || info.Token != "2164fe2e-c749-4d8e-bc05-f4f6bd2cc2ff" {
		t.Fatalf("unexpected userInfo: %+v", info)
	}

	// Verify automatic re-auth when 303 redirect to /login occurs
	forceExpired.Store(true)
	info2, err := c.GetUserInfo(ctx)
	if err != nil {
		t.Fatalf("GetUserInfo after 303 reauth failed: %v", err)
	}
	if info2.Credit != 3133 || loginCalls.Load() != 3 {
		t.Fatalf("expected 3 total login calls (1 failed + 1 connect + 1 reauth), got %d", loginCalls.Load())
	}

	list, err := c.ListCampaigns(ctx)
	if err != nil || len(list) != 1 || list[0].ID != 623207 || list[0].Name != "SEO Camp 1 + Batch" || !list[0].Submitted || list[0].Progress != 100 {
		t.Fatalf("unexpected campaigns list: %+v, err=%v", list, err)
	}

	detail, err := c.GetCampaign(ctx, 623207)
	if err != nil || len(detail.Links) != 2 || detail.Links[0].URL != "https://a.example/1" || detail.Links[1].URL != "https://a.example/2?x=1&y=2" {
		t.Fatalf("unexpected campaign detail: %+v, err=%v", detail, err)
	}

	if err := c.CreateCampaign(ctx, "Batch #2", 3, []string{"https://x.com/1", "https://x.com/2"}); err != nil {
		t.Fatalf("CreateCampaign failed: %v", err)
	}
	if createdPayload["key"] != "2164fe2e-c749-4d8e-bc05-f4f6bd2cc2ff" || createdPayload["name"] != "Batch #2" {
		t.Fatalf("unexpected api2 POST payload: %+v", createdPayload)
	}
	if int(createdPayload["nDays"].(float64)) != 3 {
		t.Fatalf("expected nDays=3, got %v", createdPayload["nDays"])
	}
	rawLinks, ok := createdPayload["links"].([]any)
	if !ok || len(rawLinks) != 2 || rawLinks[0] != "https://x.com/1" {
		t.Fatalf("unexpected links array: %+v", createdPayload["links"])
	}

	if err := c.DeleteCampaign(ctx, 623207); err != nil || deletedID != "623207" || deletedCSRF != "csrf-del-99" {
		t.Fatalf("DeleteCampaign failed: id=%q csrf=%q err=%v", deletedID, deletedCSRF, err)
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
