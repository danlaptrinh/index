package oneindexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrNotConnected = errors.New("chưa kết nối tài khoản 1Indexer")

var (
	reCSRF            = regexp.MustCompile(`<input[^>]*name=["']csrf["'][^>]*value=["']([^"']+)["']`)
	reBigNumber       = regexp.MustCompile(`<p[^>]*class=["'][^"']*big-number[^"']*["'][^>]*>\s*([\d,\s]+)\s*</p>`)
	reCreditValue     = regexp.MustCompile(`<b[^>]*class=["'][^"']*credit-value[^"']*["'][^>]*>\s*([\d,\s]+)\s*</b>`)
	reAPIKey          = regexp.MustCompile(`<code[^>]*id=["']api-key["'][^>]*>([^<]+)</code>`)
	reSignedInTitle   = regexp.MustCompile(`title=["']Signed in as ([^"']+)["']`)
	reTBody           = regexp.MustCompile(`(?is)<tbody>([\s\S]*?)</tbody>`)
	reTR              = regexp.MustCompile(`(?is)<tr[^>]*>([\s\S]*?)</tr>`)
	reCampaignLink    = regexp.MustCompile(`(?is)<td[^>]*class=["'][^"']*name[^"']*["'][^>]*>\s*<a[^>]*href=["']/campaigns/(\d+)["'][^>]*>([\s\S]*?)</a>`)
	reTDNum           = regexp.MustCompile(`(?is)<td[^>]*class=["'][^"']*num[^"']*["'][^>]*>\s*([\d,]+)\s*</td>`)
	reBadge           = regexp.MustCompile(`(?is)<span[^>]*class=["']([^"']*badge[^"']*)["'][^>]*>([\s\S]*?)</span>`)
	reTDTitle         = regexp.MustCompile(`(?is)<td[^>]*title=["']([^"']+)["'][^>]*>`)
	reDetailH1        = regexp.MustCompile(`(?is)<h1[^>]*>([\s\S]*?)</h1>`)
	reDetailLinksProp = regexp.MustCompile(`(?is)<dt>\s*Links\s*</dt>\s*<dd>\s*([\d,]+)`)
	reDetailAddedProp = regexp.MustCompile(`(?is)<dt>\s*Added\s*</dt>\s*<dd>\s*([^<]+)`)
	reDetailURLCell   = regexp.MustCompile(`(?is)<td[^>]*class=["'][^"']*url[^"']*["'][^>]*>\s*<a[^>]*href=["']([^"']+)["']`)
	rePercent         = regexp.MustCompile(`(\d+)\s*%`)
	reErrorAlert      = regexp.MustCompile(`(?is)<(?:p|div)[^>]*class=["'][^"']*(?:error|alert)[^"']*["'][^>]*>([\s\S]*?)</(?:p|div)>`)
	reHTMLTags        = regexp.MustCompile(`<[^>]+>`)
)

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
	mu            sync.Mutex
	baseURL       string
	email         string
	password      string
	apiKey        string
	csrf          string
	envConfigured bool
	connected     bool
	httpClient    *http.Client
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
			Timeout: 20 * time.Second,
			Jar:     jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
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
	c.apiKey = ""
	c.csrf = ""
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
	c.apiKey = ""
	c.csrf = ""
}

func (c *Client) loginLocked(ctx context.Context) error {
	if c.email == "" || c.password == "" {
		return ErrNotConnected
	}

	form := url.Values{}
	form.Set("login", c.email)
	form.Set("password", c.password)
	form.Set("next", "/campaigns")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/login", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Referer", c.baseURL+"/login")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("không kết nối được 1Indexer: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("sai email hoặc mật khẩu 1Indexer")
	}

	// New m.1indexer.com returns 303 See Other -> Location: /campaigns with Set-Cookie: session=...
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if strings.HasPrefix(loc, "/login") {
			return errors.New("sai email hoặc mật khẩu 1Indexer")
		}
		c.connected = true
		c.csrf = ""
		return nil
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		bodyLower := strings.ToLower(string(body))
		if strings.Contains(bodyLower, "wrong email or password") || strings.Contains(bodyLower, "login-error") {
			return errors.New("sai email hoặc mật khẩu 1Indexer")
		}
		if csrf := extractCSRF(string(body)); csrf != "" {
			c.csrf = csrf
		}
		c.connected = true
		return nil
	}

	return fmt.Errorf("1Indexer trả về HTTP %d", resp.StatusCode)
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

func isAuthRedirect(status int, location string) bool {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return true
	}
	if status >= 300 && status < 400 && strings.HasPrefix(strings.TrimSpace(location), "/login") {
		return true
	}
	return false
}

func (c *Client) doAuthRequest(ctx context.Context, method, path, contentType string, bodyBytes []byte) ([]byte, int, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureSessionLocked(ctx); err != nil {
		return nil, http.StatusUnauthorized, "", err
	}

	body, status, loc, err := c.execRequestLocked(ctx, method, path, contentType, bodyBytes)
	if err != nil {
		return nil, status, loc, err
	}
	if isAuthRedirect(status, loc) && c.email != "" && c.password != "" {
		if loginErr := c.loginLocked(ctx); loginErr != nil {
			c.connected = false
			return nil, http.StatusUnauthorized, "", loginErr
		}
		body, status, loc, err = c.execRequestLocked(ctx, method, path, contentType, bodyBytes)
		if err != nil {
			return nil, status, loc, err
		}
	}
	if csrf := extractCSRF(string(body)); csrf != "" {
		c.csrf = csrf
	}
	return body, status, loc, nil
}

func (c *Client) execRequestLocked(ctx context.Context, method, path, contentType string, bodyBytes []byte) ([]byte, int, string, error) {
	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, http.StatusInternalServerError, "", err
	}
	req.Header.Set("Accept", "text/html,application/json,*/*")
	req.Header.Set("Referer", c.baseURL+"/")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, http.StatusBadGateway, "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, http.StatusBadGateway, "", err
	}
	return data, resp.StatusCode, resp.Header.Get("Location"), nil
}

func (c *Client) GetUserInfo(ctx context.Context) (*UserInfo, error) {
	body, status, loc, err := c.doAuthRequest(ctx, http.MethodGet, "/settings", "", nil)
	if err != nil {
		return nil, err
	}
	if isAuthRedirect(status, loc) {
		return nil, ErrNotConnected
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /settings HTTP %d", status)
	}

	htmlStr := string(body)
	credit, ok := extractCredit(htmlStr)
	if !ok {
		return nil, errors.New("không đọc được số dư credit từ 1Indexer")
	}

	token := ""
	if m := reAPIKey.FindStringSubmatch(htmlStr); len(m) > 1 {
		token = strings.TrimSpace(html.UnescapeString(m[1]))
	}

	email := c.DefaultEmail()
	if m := reSignedInTitle.FindStringSubmatch(htmlStr); len(m) > 1 {
		if parsed := strings.TrimSpace(html.UnescapeString(m[1])); parsed != "" {
			email = parsed
		}
	}

	if token != "" {
		c.mu.Lock()
		c.apiKey = token
		c.mu.Unlock()
	}

	return &UserInfo{
		Email:  email,
		Token:  token,
		Credit: credit,
	}, nil
}

func (c *Client) ListCampaigns(ctx context.Context) ([]Campaign, error) {
	body, status, loc, err := c.doAuthRequest(ctx, http.MethodGet, "/campaigns", "", nil)
	if err != nil {
		return nil, err
	}
	if isAuthRedirect(status, loc) {
		return nil, ErrNotConnected
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /campaigns HTTP %d", status)
	}

	return parseCampaignsListHTML(string(body)), nil
}

func (c *Client) GetCampaign(ctx context.Context, id int64) (*CampaignDetail, error) {
	body, status, loc, err := c.doAuthRequest(ctx, http.MethodGet, fmt.Sprintf("/campaigns/%d", id), "", nil)
	if err != nil {
		return nil, err
	}
	if isAuthRedirect(status, loc) {
		return nil, ErrNotConnected
	}
	if status == http.StatusNotFound {
		return nil, fmt.Errorf("không tìm thấy campaign #%d trên 1Indexer", id)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("1Indexer /campaigns/%d HTTP %d", id, status)
	}

	return parseCampaignDetailHTML(id, string(body)), nil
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

	// Ensure we have the account API key (from /settings) for /api2/campaigns
	c.mu.Lock()
	apiKey := c.apiKey
	c.mu.Unlock()

	if apiKey == "" {
		info, err := c.GetUserInfo(ctx)
		if err != nil {
			return err
		}
		apiKey = info.Token
	}

	if apiKey != "" {
		err := c.createCampaignViaAPI2(ctx, apiKey, name, nDays, links)
		if err == nil {
			return nil
		}
		// If API key was rotated/rejected, refresh once from /settings and retry
		if errors.Is(err, errAPI2Unauthorized) {
			if info, infoErr := c.GetUserInfo(ctx); infoErr == nil && info.Token != "" && info.Token != apiKey {
				if retryErr := c.createCampaignViaAPI2(ctx, info.Token, name, nDays, links); retryErr == nil {
					return nil
				}
			}
		} else if !errors.Is(err, errAPI2NotFound) {
			return err
		}
	}

	// Fallback to HTML form POST /campaigns
	return c.createCampaignViaForm(ctx, name, nDays, links)
}

var (
	errAPI2Unauthorized = errors.New("1Indexer API key không hợp lệ")
	errAPI2NotFound     = errors.New("1Indexer /api2/campaigns không tồn tại")
)

func (c *Client) createCampaignViaAPI2(ctx context.Context, apiKey, name string, nDays int, links []string) error {
	payload, err := json.Marshal(map[string]any{
		"key":   apiKey,
		"name":  name,
		"nDays": nDays,
		"links": links,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api2/campaigns", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json,text/plain,*/*")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("không kết nối được 1Indexer: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	msg := strings.TrimSpace(string(body))

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted:
		return nil
	case http.StatusUnauthorized:
		return errAPI2Unauthorized
	case http.StatusNotFound:
		return errAPI2NotFound
	case http.StatusInsufficientStorage: // 507 Not enough credit
		return errors.New("không đủ credit trên 1Indexer để tạo campaign này")
	case http.StatusTooManyRequests:
		return errors.New("1Indexer đang giới hạn tốc độ (HTTP 429), vui lòng thử lại sau")
	default:
		if msg != "" && !strings.HasPrefix(msg, "<") {
			return fmt.Errorf("1Indexer tạo campaign thất bại (HTTP %d): %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("1Indexer tạo campaign thất bại (HTTP %d)", resp.StatusCode)
	}
}

func (c *Client) createCampaignViaForm(ctx context.Context, name string, nDays int, links []string) error {
	body, status, loc, err := c.doAuthRequest(ctx, http.MethodGet, "/campaigns/new", "", nil)
	if err != nil {
		return err
	}
	if isAuthRedirect(status, loc) {
		return ErrNotConnected
	}
	csrf := extractCSRF(string(body))
	if csrf == "" {
		c.mu.Lock()
		csrf = c.csrf
		c.mu.Unlock()
	}

	form := url.Values{}
	if csrf != "" {
		form.Set("csrf", csrf)
	}
	form.Set("name", name)
	form.Set("drip_days", strconv.Itoa(nDays))
	form.Set("links", strings.Join(links, "\n"))

	postBody, postStatus, postLoc, err := c.doAuthRequest(ctx, http.MethodPost, "/campaigns", "application/x-www-form-urlencoded", []byte(form.Encode()))
	if err != nil {
		return err
	}
	if isAuthRedirect(postStatus, postLoc) {
		return ErrNotConnected
	}
	if postStatus >= 300 && postStatus < 400 {
		return nil
	}
	if postStatus >= 200 && postStatus < 300 {
		if errText := extractErrorAlert(string(postBody)); errText != "" {
			return fmt.Errorf("1Indexer tạo campaign thất bại: %s", errText)
		}
		return nil
	}
	return fmt.Errorf("1Indexer tạo campaign thất bại (HTTP %d)", postStatus)
}

func (c *Client) DeleteCampaign(ctx context.Context, id int64) error {
	delPath := fmt.Sprintf("/campaigns/%d/delete", id)
	body, status, loc, err := c.doAuthRequest(ctx, http.MethodGet, delPath, "", nil)
	if err != nil {
		return err
	}
	if isAuthRedirect(status, loc) {
		return ErrNotConnected
	}
	if status == http.StatusNotFound {
		return fmt.Errorf("không tìm thấy campaign #%d trên 1Indexer", id)
	}
	csrf := extractCSRF(string(body))
	if csrf == "" {
		c.mu.Lock()
		csrf = c.csrf
		c.mu.Unlock()
	}

	form := url.Values{}
	if csrf != "" {
		form.Set("csrf", csrf)
	}

	_, postStatus, postLoc, err := c.doAuthRequest(ctx, http.MethodPost, delPath, "application/x-www-form-urlencoded", []byte(form.Encode()))
	if err != nil {
		return err
	}
	if isAuthRedirect(postStatus, postLoc) {
		return ErrNotConnected
	}
	if postStatus >= 200 && postStatus < 400 {
		return nil
	}
	return fmt.Errorf("1Indexer xóa campaign thất bại (HTTP %d)", postStatus)
}

func extractCSRF(htmlStr string) string {
	if m := reCSRF.FindStringSubmatch(htmlStr); len(m) > 1 {
		return strings.TrimSpace(html.UnescapeString(m[1]))
	}
	return ""
}

func extractCredit(htmlStr string) (int64, bool) {
	for _, re := range []*regexp.Regexp{reBigNumber, reCreditValue} {
		if m := re.FindStringSubmatch(htmlStr); len(m) > 1 {
			clean := strings.ReplaceAll(strings.TrimSpace(m[1]), ",", "")
			clean = strings.ReplaceAll(clean, " ", "")
			if v, err := strconv.ParseInt(clean, 10, 64); err == nil {
				return v, true
			}
		}
	}
	return 0, false
}

func extractErrorAlert(htmlStr string) string {
	if m := reErrorAlert.FindStringSubmatch(htmlStr); len(m) > 1 {
		cleaned := reHTMLTags.ReplaceAllString(m[1], " ")
		return strings.Join(strings.Fields(html.UnescapeString(cleaned)), " ")
	}
	return ""
}

func parseOneIndexerDate(raw string) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" {
		return ""
	}
	for _, layout := range []string{
		"2 Jan 2006 15:04",
		"02 Jan 2006 15:04",
		"2 Jan 2006 15:04:05",
		time.RFC3339,
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return raw
}

func parseBadgeStatus(badgeClass, badgeText string) (submitted bool, progress int) {
	combined := strings.ToLower(badgeClass + " " + badgeText)
	if strings.Contains(combined, "submitted") || strings.Contains(combined, "done") || strings.Contains(combined, "completed") {
		return true, 100
	}
	if m := rePercent.FindStringSubmatch(badgeText); len(m) > 1 {
		if p, err := strconv.Atoi(m[1]); err == nil {
			return p >= 100, p
		}
	}
	return false, 0
}

func parseCampaignsListHTML(htmlStr string) []Campaign {
	list := []Campaign{}
	tbodyMatch := reTBody.FindStringSubmatch(htmlStr)
	if len(tbodyMatch) < 2 {
		return list
	}

	rows := reTR.FindAllStringSubmatch(tbodyMatch[1], -1)
	for _, row := range rows {
		rowHTML := row[1]
		nameMatch := reCampaignLink.FindStringSubmatch(rowHTML)
		if len(nameMatch) < 3 {
			continue
		}
		id, err := strconv.ParseInt(nameMatch[1], 10, 64)
		if err != nil {
			continue
		}
		name := strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(nameMatch[2], "")))

		nLinks := 0
		if m := reTDNum.FindStringSubmatch(rowHTML); len(m) > 1 {
			clean := strings.ReplaceAll(strings.TrimSpace(m[1]), ",", "")
			nLinks, _ = strconv.Atoi(clean)
		}

		submitted, progress := false, 0
		if m := reBadge.FindStringSubmatch(rowHTML); len(m) > 2 {
			submitted, progress = parseBadgeStatus(m[1], m[2])
		}

		dateAdded := ""
		if m := reTDTitle.FindStringSubmatch(rowHTML); len(m) > 1 {
			dateAdded = parseOneIndexerDate(m[1])
		}

		list = append(list, Campaign{
			ID:        id,
			Name:      name,
			NLinks:    nLinks,
			Progress:  progress,
			DateAdded: dateAdded,
			Submitted: submitted,
		})
	}
	return list
}

func parseCampaignDetailHTML(id int64, htmlStr string) *CampaignDetail {
	detail := &CampaignDetail{
		Campaign: Campaign{ID: id},
		Links:    []CampaignLink{},
	}

	if m := reDetailH1.FindStringSubmatch(htmlStr); len(m) > 1 {
		detail.Name = strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(m[1], "")))
	}
	if m := reBadge.FindStringSubmatch(htmlStr); len(m) > 2 {
		detail.Submitted, detail.Progress = parseBadgeStatus(m[1], m[2])
	}
	if m := reDetailLinksProp.FindStringSubmatch(htmlStr); len(m) > 1 {
		clean := strings.ReplaceAll(strings.TrimSpace(m[1]), ",", "")
		detail.NLinks, _ = strconv.Atoi(clean)
	}
	if m := reDetailAddedProp.FindStringSubmatch(htmlStr); len(m) > 1 {
		detail.DateAdded = parseOneIndexerDate(m[1])
	}

	linkStatus := "scheduled"
	if detail.Submitted {
		linkStatus = "submitted"
	}

	matches := reDetailURLCell.FindAllStringSubmatch(htmlStr, -1)
	for _, m := range matches {
		if len(m) > 1 {
			u := strings.TrimSpace(html.UnescapeString(m[1]))
			if u != "" {
				detail.Links = append(detail.Links, CampaignLink{
					URL:    u,
					Status: linkStatus,
				})
			}
		}
	}
	if detail.NLinks == 0 && len(detail.Links) > 0 {
		detail.NLinks = len(detail.Links)
	}

	return detail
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
