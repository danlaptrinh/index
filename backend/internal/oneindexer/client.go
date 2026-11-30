package oneindexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrNotConnected = errors.New("chưa kết nối tài khoản 1Indexer")

type UserInfo struct {
	Email  string `json:"email"`
	Token  string `json:"token"`
	Credit int64  `json:"credit"`
}

type Campaign struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	NLinks    int    `json:"nlinks"`
	Progress  int    `json:"progress"`
	DateAdded string `json:"date_added"`
	Submitted bool   `json:"submitted"`
}

type CampaignLink struct {
	URL    string `json:"url"`
	Status string `json:"status"`
}

type CampaignDetail struct {
	Campaign
	Links []CampaignLink `json:"links"`
}

type Client struct {
	mu          sync.Mutex
	baseURL     string
	email       string
	password    string
	envConfigured bool
	connected   bool
	httpClient  *http.Client
}

func NewClient(baseURL, email, password string) *Client {
	jar, _ := cookiejar.New(nil)
	trimmedEmail := strings.TrimSpace(email)
	return &Client{
		baseURL:       strings.TrimRight(baseURL, "/"),
		email:         trimmedEmail,
		password:      password,
		envConfigured: trimmedEmail != "" && password != "",
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
			Jar:     jar,
		},
	}
}

func (c *Client) DefaultEmail() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.email
}

func (c *Client) IsConfiguredInEnv() bool {
	return c.envConfigured
}

func (c *Client) Status() (bool, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected, c.email
}

func (c *Client) SetCredentials(email, password string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	email = strings.TrimSpace(email)
	if email != "" && password != "" {
		c.email = email
		c.password = password
		c.envConfigured = true
	}
}

func (c *Client) Connect(ctx context.Context, email, password string) (*UserInfo, error) {
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return nil, errors.New("vui lòng nhập đầy đủ email và mật khẩu 1Indexer")
	}

	c.mu.Lock()
	jar, _ := cookiejar.New(nil)
	c.httpClient.Jar = jar
	c.email = email
	c.password = password
	c.connected = false

	if err := c.loginLocked(ctx); err != nil {
		c.password = ""
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Unlock()

	info, err := c.GetUserInfo(ctx)
	if err != nil {
		c.Disconnect()
		return nil, err
	}
	return info, nil
}

func (c *Client) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	jar, _ := cookiejar.New(nil)
	c.httpClient.Jar = jar
	c.connected = false
	c.password = ""
}

func (c *Client) loginLocked(ctx context.Context) error {
	if c.email == "" || c.password == "" {
		return ErrNotConnected
	}

	payload, _ := json.Marshal(map[string]any{
		"username":  c.email,
		"password":  c.password,
		"autoLogin": true,
		"type":      "account",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/login/account", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("không kết nối được 1Indexer: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("1Indexer trả về HTTP %d", resp.StatusCode)
	}

	var loginResp struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &loginResp); err != nil {
		return fmt.Errorf("không đọc được phản hồi đăng nhập 1Indexer: %w", err)
	}
	if !strings.EqualFold(loginResp.Status, "ok") {
		return errors.New("sai email hoặc mật khẩu 1Indexer")
	}

	c.connected = true
	return nil
}

func (c *Client) ensureSessionLocked(ctx context.Context) error {
	if c.connected {
		return nil
	}
	if c.email != "" && c.password != "" {
		return c.loginLocked(ctx)
	}
	return ErrNotConnected
}

func (c *Client) doAuthRequest(ctx context.Context, method, path string, payload any) ([]byte, int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureSessionLocked(ctx); err != nil {
		return nil, http.StatusUnauthorized, err
	}

	body, status, err := c.execRequestLocked(ctx, method, path, payload)
	if err != nil {
		return nil, status, err
	}
	if (status == http.StatusUnauthorized || status == http.StatusForbidden) && c.email != "" && c.password != "" {
		if loginErr := c.loginLocked(ctx); loginErr != nil {
			c.connected = false
			return nil, http.StatusUnauthorized, loginErr
		}
		return c.execRequestLocked(ctx, method, path, payload)
	}
	return body, status, nil
}

func (c *Client) execRequestLocked(ctx context.Context, method, path string, payload any) ([]byte, int, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", c.baseURL+"/")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	return data, resp.StatusCode, nil
}

func (c *Client) GetUserInfo(ctx context.Context) (*UserInfo, error) {
	body, status, err := c.doAuthRequest(ctx, http.MethodGet, "/api/userInfo", nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /api/userInfo HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}

	var info UserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("decode 1Indexer userInfo: %w", err)
	}
	return &info, nil
}

func (c *Client) ListCampaigns(ctx context.Context) ([]Campaign, error) {
	body, status, err := c.doAuthRequest(ctx, http.MethodGet, "/api/campaigns", nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /api/campaigns HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}

	var list []Campaign
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("decode 1Indexer campaigns: %w", err)
	}
	if list == nil {
		list = []Campaign{}
	}
	return list, nil
}

func (c *Client) GetCampaign(ctx context.Context, id int64) (*CampaignDetail, error) {
	body, status, err := c.doAuthRequest(ctx, http.MethodGet, fmt.Sprintf("/api/campaigns/%d", id), nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /api/campaigns/%d HTTP %d: %s", id, status, strings.TrimSpace(string(body)))
	}

	var raw struct {
		Campaign
		LinksRaw json.RawMessage `json:"links"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode 1Indexer campaign detail: %w", err)
	}

	detail := &CampaignDetail{
		Campaign: raw.Campaign,
		Links:    []CampaignLink{},
	}

	trimmed := strings.TrimSpace(string(raw.LinksRaw))
	if trimmed != "" && trimmed != "null" {
		if strings.HasPrefix(trimmed, `"`) {
			var encoded string
			if err := json.Unmarshal(raw.LinksRaw, &encoded); err == nil && strings.TrimSpace(encoded) != "" {
				var parsed []CampaignLink
				if err := json.Unmarshal([]byte(encoded), &parsed); err == nil {
					detail.Links = parsed
				}
			}
		} else if strings.HasPrefix(trimmed, "[") {
			var parsed []CampaignLink
			if err := json.Unmarshal(raw.LinksRaw, &parsed); err == nil {
				detail.Links = parsed
			}
		}
	}

	return detail, nil
}

func (c *Client) CreateCampaign(ctx context.Context, name string, nDays int, links []string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("tên campaign không được để trống")
	}
	if nDays < 1 {
		nDays = 1
	}
	if len(links) == 0 {
		return errors.New("cần ít nhất 1 URL hợp lệ")
	}

	payload := map[string]any{
		"name":  name,
		"nDays": nDays,
		"links": strings.Join(links, "\n"),
	}
	body, status, err := c.doAuthRequest(ctx, http.MethodPut, "/api/campaigns", payload)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("1Indexer tạo campaign thất bại (HTTP %d): %s", status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) DeleteCampaign(ctx context.Context, id int64) error {
	body, status, err := c.doAuthRequest(ctx, http.MethodDelete, fmt.Sprintf("/api/campaigns/%d", id), nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("1Indexer xóa campaign thất bại (HTTP %d): %s", status, strings.TrimSpace(string(body)))
	}
	return nil
}

// ParseLinks splits newline-separated URLs, trims whitespace, keeps only valid http(s) URLs, and deduplicates preserving order.
func ParseLinks(raw string) []string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	seen := make(map[string]struct{}, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		u, err := url.ParseRequestURI(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
