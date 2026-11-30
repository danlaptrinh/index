package homeproxy

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalizeProduct(t *testing.T) {
	var raw upstreamProduct
	raw.ID = "prod-1"
	raw.Name = "Proxy Xoay 1 tháng"
	raw.Description = "qq"
	raw.Provider = "homeproxy"
	raw.ImageURL = "string"
	raw.Price = 90000
	raw.OriginPrice = 90000
	raw.Category.Name = "Proxy xoay 1 tháng"
	raw.Category.Description = "proxy xoay 1 tháng"
	raw.Category.Unit = "thang"
	raw.Category.Period = "1"
	raw.Category.CategoryType.ID = 2

	p := normalizeProduct(raw, "https://app.homeproxy.vn", 10, 2)
	if p.Price != 99000 {
		t.Fatalf("expected price 99000 with 10%% markup, got %d", p.Price)
	}
	if p.Unit != "tháng" {
		t.Fatalf("expected normalized unit 'tháng', got %q", p.Unit)
	}
	if p.Description != "proxy xoay 1 tháng" {
		t.Fatalf("expected fallback category description, got %q", p.Description)
	}
	if p.ImageURL != "" {
		t.Fatalf("expected placeholder 'string' imageUrl to be cleared, got %q", p.ImageURL)
	}
	if p.TypeLabel != "Proxy Xoay" {
		t.Fatalf("expected 'Proxy Xoay', got %q", p.TypeLabel)
	}
}

func TestParseCoinAndNormalizeAccount(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{`"1787000"`, 1787000},
		{`"1787000.00"`, 1787000},
		{`500000`, 500000},
		{`null`, 0},
	}
	for _, tc := range cases {
		got, err := parseCoin(json.RawMessage(tc.raw))
		if err != nil {
			t.Fatalf("parseCoin(%s) error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("parseCoin(%s) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	var raw upstreamAccountResp
	raw.ID = "acc-1"
	raw.Coin = json.RawMessage(`"1787000"`)
	raw.FirstName = "nguyen"
	raw.LastName = "van"
	raw.Merchant.ID = "m-1"
	raw.Merchant.Code = "homepx42152"

	acct, err := normalizeAccount(raw, time.Unix(1700000000, 0).UTC())
	if err != nil {
		t.Fatalf("normalizeAccount error: %v", err)
	}
	if acct.Balance != 1787000 {
		t.Fatalf("expected balance 1787000, got %d", acct.Balance)
	}
	if acct.FullName != "nguyen van" {
		t.Fatalf("expected fullName 'nguyen van', got %q", acct.FullName)
	}
}
