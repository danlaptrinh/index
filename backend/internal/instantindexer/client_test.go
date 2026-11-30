package instantindexer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetBalanceAndSubmit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "iix_test_key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":"error","message":"Invalid API key."}`))
			return
		}

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/balance.php":
			_, _ = w.Write([]byte(`{"status":"success","credits":20000,"key_name":"123"}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api/submit.php":
			var req struct {
				URLs    []string `json:"urls"`
				Project string   `json:"project"`
				Instant bool     `json:"instant"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Project == "insufficient" {
				w.WriteHeader(http.StatusPaymentRequired)
				_, _ = w.Write([]byte(`{"status":"error","message":"Insufficient credits.","required":10,"balance":4}`))
				return
			}
			perURL := 1
			mode := "normal"
			if req.Instant {
				perURL = 10
				mode = "instant"
			}
			used := len(req.URLs) * perURL
			_ = json.NewEncoder(w).Encode(SubmitResponse{
				Status:           "success",
				Message:          "URLs submitted successfully.",
				Project:          req.Project,
				Type:             mode,
				URLsSubmitted:    len(req.URLs),
				CreditPerURL:     perURL,
				CreditsUsed:      used,
				CreditsRemaining: 20000 - int64(used),
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := NewClient(srv.URL, "iix_test_key")

	bal, status, err := c.GetBalance(ctx)
	if err != nil || status != http.StatusOK {
		t.Fatalf("GetBalance failed: status=%d err=%v", status, err)
	}
	if bal.Credits != 20000 || bal.KeyName != "123" {
		t.Fatalf("unexpected balance: %+v", bal)
	}

	resNormal, status, err := c.SubmitURLs(ctx, "camp-1", []string{"https://a.com/1", "https://a.com/2"}, false)
	if err != nil || status != http.StatusOK {
		t.Fatalf("SubmitURLs normal failed: status=%d err=%v", status, err)
	}
	if resNormal.Type != "normal" || resNormal.CreditsUsed != 2 || resNormal.CreditsRemaining != 19998 {
		t.Fatalf("unexpected normal submit response: %+v", resNormal)
	}

	resInstant, status, err := c.SubmitURLs(ctx, "camp-2", []string{"https://a.com/1"}, true)
	if err != nil || status != http.StatusOK {
		t.Fatalf("SubmitURLs instant failed: status=%d err=%v", status, err)
	}
	if resInstant.Type != "instant" || resInstant.CreditPerURL != 10 || resInstant.CreditsUsed != 10 {
		t.Fatalf("unexpected instant submit response: %+v", resInstant)
	}

	_, status, err = c.SubmitURLs(ctx, "insufficient", []string{"https://a.com/1"}, true)
	if err == nil || status != http.StatusPaymentRequired || !strings.Contains(err.Error(), "Insufficient credits.") {
		t.Fatalf("expected 402 Insufficient credits error, got status=%d err=%v", status, err)
	}
}
