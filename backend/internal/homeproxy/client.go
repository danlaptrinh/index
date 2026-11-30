package homeproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AccountInfo struct {
	ID           string `json:"id"`
	UserName     string `json:"userName"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	FullName     string `json:"fullName"`
	Balance      int64  `json:"balance"`
	MerchantID   string `json:"merchantId"`
	MerchantCode string `json:"merchantCode"`
	SyncedAt     string `json:"syncedAt"`
}

type DepositTransaction struct {
	Code          string `json:"code"`
	AccountName   string `json:"accountName"`
	BankCode      string `json:"bankCode"`
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	Amount        int64  `json:"amount"`
	QRCode        string `json:"qrCode"`
	Status        string `json:"status"`
	Description   string `json:"description"`
	CreatedAt     string `json:"createdAt"`
}

type Product struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Description  string `json:"description"`
	Provider     string `json:"provider"`
	ImageURL     string `json:"imageUrl"`
	Price        int64  `json:"price"`
	OriginPrice  int64  `json:"originPrice"`
	CostPrice    int64  `json:"-"`
	CategoryID   string `json:"categoryId"`
	CategoryName string `json:"categoryName"`
	CategoryType int    `json:"categoryType"`
	TypeLabel    string `json:"typeLabel"`
	Period       string `json:"period"`
	Unit         string `json:"unit"`
	Status       string `json:"status"`
}

type RotateResult struct {
	Status        string `json:"status"`
	Message       string `json:"message"`
	Proxy         string `json:"proxy"`
	Location      string `json:"location"`
	Provider      string `json:"provider"`
	LastRotate    string `json:"lastRotate"`
	TimeRemaining int    `json:"timeRemaining"`
}

type OrderRequest struct {
	OrderCode    string
	Product      Product
	Quantity     int
	Note         string
	CustomerID   string
	CustomerMail string
}

type OrderFulfillment struct {
	Status           string
	Mode             string
	ProxyCredentials []string
	UpstreamResponse json.RawMessage
	Note             string
}

type Client struct {
	baseURL         string
	apiToken        string
	merchantID      string
	markupPercent   float64
	orderMode       string
	staticOrderPath string
	rotateOrderPath string
	httpClient      *http.Client

	mu        sync.RWMutex
	cachedAt  time.Time
	cachedAll []Product

	acctMu       sync.RWMutex
	acctCachedAt time.Time
	cachedAcct   *AccountInfo
}

func NewClient(
	baseURL, apiToken, merchantID string,
	markupPercent float64,
	orderMode, staticOrderPath, rotateOrderPath string,
) *Client {
	return &Client{
		baseURL:         strings.TrimRight(baseURL, "/"),
		apiToken:        apiToken,
		merchantID:      merchantID,
		markupPercent:   markupPercent,
		orderMode:       orderMode,
		staticOrderPath: staticOrderPath,
		rotateOrderPath: rotateOrderPath,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) MarkupPercent() float64 {
	return c.markupPercent
}

func (c *Client) OrderMode() string {
	return c.orderMode
}

type upstreamProductsResp struct {
	Data  []upstreamProduct `json:"data"`
	Total int               `json:"total"`
}

type upstreamProduct struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Provider    string `json:"provider"`
	ImageURL    string `json:"imageUrl"`
	Price       int64  `json:"price"`
	OriginPrice int64  `json:"originPrice"`
	Status      struct {
		Name string `json:"name"`
	} `json:"status"`
	Category struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Description  string `json:"description"`
		Unit         string `json:"unit"`
		Period       string `json:"period"`
		CategoryType struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"categorytype"`
	} `json:"category"`
}

func (c *Client) GetProducts(ctx context.Context, forceRefresh bool) ([]Product, time.Time, error) {
	c.mu.RLock()
	if !forceRefresh && len(c.cachedAll) > 0 && time.Since(c.cachedAt) < 60*time.Second {
		out := make([]Product, len(c.cachedAll))
		copy(out, c.cachedAll)
		ts := c.cachedAt
		c.mu.RUnlock()
		return out, ts, nil
	}
	c.mu.RUnlock()

	if c.apiToken == "" || c.merchantID == "" {
		return nil, time.Time{}, errors.New("HOMEPROXY_API_TOKEN or HOMEPROXY_MERCHANT_ID is not configured")
	}

	staticList, errStatic := c.fetchCategoryProducts(ctx, 1)
	rotateList, errRotate := c.fetchCategoryProducts(ctx, 2)
	if errStatic != nil && errRotate != nil {
		return nil, time.Time{}, fmt.Errorf("upstream products error: static=%v, rotate=%v", errStatic, errRotate)
	}

	combined := make([]Product, 0, len(staticList)+len(rotateList))
	combined = append(combined, staticList...)
	combined = append(combined, rotateList...)

	sort.SliceStable(combined, func(i, j int) bool {
		if combined[i].CategoryType != combined[j].CategoryType {
			return combined[i].CategoryType < combined[j].CategoryType
		}
		return combined[i].Price < combined[j].Price
	})

	now := time.Now().UTC()
	c.mu.Lock()
	c.cachedAll = combined
	c.cachedAt = now
	c.mu.Unlock()

	out := make([]Product, len(combined))
	copy(out, combined)
	return out, now, nil
}

func (c *Client) FindProductByID(ctx context.Context, productID string) (Product, bool, error) {
	products, _, err := c.GetProducts(ctx, false)
	if err != nil {
		return Product{}, false, err
	}
	for _, p := range products {
		if p.ID == productID {
			return p, true, nil
		}
	}
	return Product{}, false, nil
}

func (c *Client) fetchCategoryProducts(ctx context.Context, categoryType int) ([]Product, error) {
	filter := fmt.Sprintf(`{"category":{"categorytype":{"id":%d}}}`, categoryType)
	endpoint := fmt.Sprintf("%s/api/v2/products?filters=%s", c.baseURL, url.QueryEscape(filter))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("x-merchant-id", c.merchantID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("homeproxy returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed upstreamProductsResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode products response: %w", err)
	}

	items := make([]Product, 0, len(parsed.Data))
	for _, raw := range parsed.Data {
		items = append(items, normalizeProduct(raw, c.baseURL, c.markupPercent, categoryType))
	}
	return items, nil
}

func normalizeProduct(raw upstreamProduct, baseURL string, markupPercent float64, fallbackCategoryType int) Product {
	catType := raw.Category.CategoryType.ID
	if catType == 0 {
		catType = fallbackCategoryType
	}
	typeLabel := "Proxy Tĩnh"
	if catType == 2 {
		typeLabel = "Proxy Xoay"
	}

	unit := strings.TrimSpace(raw.Category.Unit)
	if strings.EqualFold(unit, "thang") {
		unit = "tháng"
	} else if strings.EqualFold(unit, "ngay") {
		unit = "ngày"
	} else if strings.EqualFold(unit, "tuan") {
		unit = "tuần"
	}
	if unit == "" {
		unit = "tháng"
	}

	period := strings.TrimSpace(raw.Category.Period)
	if period == "" {
		period = "1"
	}

	desc := strings.TrimSpace(raw.Description)
	if len([]rune(desc)) < 4 || strings.EqualFold(desc, "string") {
		catDesc := strings.TrimSpace(raw.Category.Description)
		if catDesc != "" {
			desc = catDesc
		} else if catType == 2 {
			desc = "Proxy xoay IP tự động qua Key API tốc độ cao"
		} else {
			desc = "Proxy tĩnh riêng tư, IP sạch ổn định cao"
		}
	}

	img := strings.TrimSpace(raw.ImageURL)
	if img == "" || strings.EqualFold(img, "string") {
		img = ""
	} else if strings.HasPrefix(img, "/") {
		img = baseURL + img
	}

	sellPrice := applyMarkup(raw.Price, markupPercent)
	originPrice := raw.OriginPrice
	if originPrice <= sellPrice {
		originPrice = sellPrice
	}

	status := strings.TrimSpace(raw.Status.Name)
	if status == "" {
		status = "Active"
	}

	return Product{
		ID:           raw.ID,
		Name:         strings.TrimSpace(raw.Name),
		Slug:         strings.TrimSpace(raw.Slug),
		Description:  desc,
		Provider:     strings.ToUpper(strings.TrimSpace(raw.Provider)),
		ImageURL:     img,
		Price:        sellPrice,
		OriginPrice:  originPrice,
		CostPrice:    raw.Price,
		CategoryID:   raw.Category.ID,
		CategoryName: strings.TrimSpace(raw.Category.Name),
		CategoryType: catType,
		TypeLabel:    typeLabel,
		Period:       period,
		Unit:         unit,
		Status:       status,
	}
}

func applyMarkup(cost int64, markupPercent float64) int64 {
	if markupPercent <= 0 {
		return cost
	}
	raw := float64(cost) * (1.0 + markupPercent/100.0)
	// Round to nearest 100 VND for clean retail pricing
	return int64(math.Round(raw/100.0) * 100)
}

func (c *Client) RotateKey(ctx context.Context, key string, checkOnly bool) (*RotateResult, int, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, http.StatusBadRequest, errors.New("vui lòng nhập Key xoay")
	}
	endpoint := fmt.Sprintf("%s/api/v3/users/rotatev2?token=%s", c.baseURL, url.QueryEscape(key))
	if checkOnly {
		endpoint += "&checkOnly=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}

	var result RotateResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("không đọc được phản hồi từ HomeProxy (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := result.Message
		if msg == "" {
			msg = fmt.Sprintf("HomeProxy trả về lỗi HTTP %d", resp.StatusCode)
		}
		return &result, resp.StatusCode, errors.New(msg)
	}
	return &result, http.StatusOK, nil
}

func (c *Client) FulfillOrder(ctx context.Context, req OrderRequest) (*OrderFulfillment, error) {
	if c.orderMode != "live" {
		note := "Đơn hàng đã ghi nhận và trừ số dư ví. Hệ thống đang chạy ở chế độ Sandbox (chờ cấu hình endpoint POST Tạo đơn của HomeProxy)."
		raw, _ := json.Marshal(map[string]any{
			"mode":      "sandbox",
			"orderCode": req.OrderCode,
			"productId": req.Product.ID,
			"quantity":  req.Quantity,
		})
		return &OrderFulfillment{
			Status:           "pending_upstream",
			Mode:             "sandbox",
			ProxyCredentials: []string{},
			UpstreamResponse: raw,
			Note:             note,
		}, nil
	}

	orderPath := c.staticOrderPath
	if req.Product.CategoryType == 2 {
		orderPath = c.rotateOrderPath
	}
	if orderPath == "" {
		return nil, errors.New("chưa cấu hình HOMEPROXY_STATIC_ORDER_PATH / HOMEPROXY_ROTATE_ORDER_PATH cho chế độ live")
	}

	endpoint := c.baseURL + "/" + strings.TrimLeft(orderPath, "/")
	payload, _ := json.Marshal(map[string]any{
		"productId": req.Product.ID,
		"quantity":  req.Quantity,
		"note":      req.Note,
	})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiToken)
	httpReq.Header.Set("x-merchant-id", c.merchantID)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream order HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return &OrderFulfillment{
		Status:           "completed",
		Mode:             "live",
		ProxyCredentials: []string{},
		UpstreamResponse: json.RawMessage(body),
		Note:             "Đặt mua thành công từ HomeProxy.",
	}, nil
}

type upstreamAccountResp struct {
	ID        string          `json:"id"`
	Coin      json.RawMessage `json:"coin"`
	Phone     string          `json:"phone"`
	UserName  string          `json:"userName"`
	Email     string          `json:"email"`
	FullName  string          `json:"fullName"`
	FirstName string          `json:"firstName"`
	LastName  string          `json:"lastName"`
	Merchant  struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	} `json:"merchant"`
}

func (c *Client) GetAccount(ctx context.Context, forceRefresh bool) (*AccountInfo, error) {
	c.acctMu.RLock()
	if !forceRefresh && c.cachedAcct != nil && time.Since(c.acctCachedAt) < 15*time.Second {
		cp := *c.cachedAcct
		c.acctMu.RUnlock()
		return &cp, nil
	}
	c.acctMu.RUnlock()

	if c.apiToken == "" {
		return nil, errors.New("HOMEPROXY_API_TOKEN is not configured")
	}

	endpoint := c.baseURL + "/api/v2/auth/me"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("homeproxy auth/me HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed upstreamAccountResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode homeproxy auth/me: %w", err)
	}

	acct, err := normalizeAccount(parsed, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	c.acctMu.Lock()
	c.cachedAcct = acct
	c.acctCachedAt = time.Now().UTC()
	c.acctMu.Unlock()

	cp := *acct
	return &cp, nil
}

func normalizeAccount(raw upstreamAccountResp, now time.Time) (*AccountInfo, error) {
	balance, err := parseCoin(raw.Coin)
	if err != nil {
		return nil, fmt.Errorf("parse coin: %w", err)
	}
	fullName := strings.TrimSpace(raw.FullName)
	if fullName == "" {
		fullName = strings.TrimSpace(strings.TrimSpace(raw.FirstName) + " " + strings.TrimSpace(raw.LastName))
	}
	return &AccountInfo{
		ID:           strings.TrimSpace(raw.ID),
		UserName:     strings.TrimSpace(raw.UserName),
		Email:        strings.TrimSpace(raw.Email),
		Phone:        strings.TrimSpace(raw.Phone),
		FullName:     fullName,
		Balance:      balance,
		MerchantID:   strings.TrimSpace(raw.Merchant.ID),
		MerchantCode: strings.TrimSpace(raw.Merchant.Code),
		SyncedAt:     now.Format(time.RFC3339),
	}, nil
}

func parseCoin(raw json.RawMessage) (int64, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, nil
	}
	if strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		trimmed = strings.TrimSpace(s)
	}
	if trimmed == "" {
		return 0, nil
	}
	if v, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return v, nil
	}
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(f)), nil
}

func (c *Client) CreateDeposit(ctx context.Context, amount int64) (*DepositTransaction, error) {
	if c.apiToken == "" {
		return nil, errors.New("HOMEPROXY_API_TOKEN is not configured")
	}
	endpoint := c.baseURL + "/api/v2/transactions"
	payload, _ := json.Marshal(map[string]any{"amount": amount})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("homeproxy transactions HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tx DepositTransaction
	if err := json.Unmarshal(body, &tx); err != nil {
		return nil, fmt.Errorf("decode homeproxy transaction: %w", err)
	}
	return &tx, nil
}
