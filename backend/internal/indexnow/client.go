package indexnow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var Endpoints = map[string]string{
	"global": "https://api.indexnow.org/indexnow",
	"bing":   "https://www.bing.com/indexnow",
	"yandex": "https://yandex.com/indexnow",
}

var validKeyRegex = regexp.MustCompile(`^[a-zA-Z0-9-]{8,128}$`)

type SubmitResult struct {
	Endpoint   string `json:"endpoint"`
	Host       string `json:"host"`
	URLCount   int    `json:"urlCount"`
	HTTPStatus int    `json:"httpStatus"`
	Message    string `json:"message"`
}

type Client struct {
	httpClient          *http.Client
	allowCustomEndpoint bool
	customEndpoint      string
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func GenerateKey() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func ValidateKey(key string) bool {
	return validKeyRegex.MatchString(strings.TrimSpace(key))
}

func NormalizeHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		s = u.Hostname()
	} else {
		if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
			s = s[:idx]
		}
		if u, err := url.Parse("https://" + s); err == nil {
			s = u.Hostname()
		}
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return ""
	}
	return s
}

func DefaultKeyLocation(host, key string) string {
	return fmt.Sprintf("https://%s/%s.txt", host, key)
}

func FilterURLsForHost(urls []string, host string) (matched []string, skipped int) {
	normHost := NormalizeHost(host)
	matched = make([]string, 0, len(urls))
	for _, raw := range urls {
		u, err := url.ParseRequestURI(raw)
		if err != nil {
			skipped++
			continue
		}
		if strings.EqualFold(u.Hostname(), normHost) {
			matched = append(matched, raw)
		} else {
			skipped++
		}
	}
	return matched, skipped
}

func (c *Client) VerifyKeyFile(ctx context.Context, keyLocation, expectedKey string) (bool, int, string, error) {
	keyLocation = strings.TrimSpace(keyLocation)
	expectedKey = strings.TrimSpace(expectedKey)
	u, err := url.ParseRequestURI(keyLocation)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false, 0, "", errors.New("keyLocation phải là URL http:// hoặc https:// hợp lệ")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, keyLocation, nil)
	if err != nil {
		return false, 0, "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, 0, "", fmt.Errorf("không truy cập được file key: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return false, resp.StatusCode, "", err
	}

	content := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	content = strings.TrimSpace(content)

	if resp.StatusCode != http.StatusOK {
		return false, resp.StatusCode, fmt.Sprintf("Trang web trả về HTTP %d khi đọc %s", resp.StatusCode, keyLocation), nil
	}
	if content != expectedKey {
		return false, resp.StatusCode, "Nội dung file .txt không khớp với IndexNow Key", nil
	}
	return true, resp.StatusCode, "Xác minh file key thành công (200 OK)", nil
}

func (c *Client) Submit(ctx context.Context, engineKey, host, apiKey, keyLocation string, urls []string) (*SubmitResult, error) {
	normHost := NormalizeHost(host)
	if normHost == "" {
		return nil, errors.New("domain (host) không hợp lệ")
	}
	apiKey = strings.TrimSpace(apiKey)
	if !ValidateKey(apiKey) {
		return nil, errors.New("IndexNow Key phải dài 8–128 ký tự và chỉ gồm chữ, số hoặc dấu '-'")
	}
	if len(urls) == 0 {
		return nil, errors.New("cần ít nhất 1 URL thuộc domain đã chọn")
	}
	if len(urls) > 10000 {
		return nil, errors.New("IndexNow hỗ trợ tối đa 10.000 URL mỗi lần gửi")
	}

	matched, skipped := FilterURLsForHost(urls, normHost)
	if skipped > 0 || len(matched) != len(urls) {
		return nil, fmt.Errorf("có %d URL không thuộc domain %s", skipped, normHost)
	}

	keyLocation = strings.TrimSpace(keyLocation)
	if keyLocation == "" {
		keyLocation = DefaultKeyLocation(normHost, apiKey)
	}

	endpoint, ok := Endpoints[strings.ToLower(strings.TrimSpace(engineKey))]
	if !ok {
		endpoint = Endpoints["global"]
	}
	if c.allowCustomEndpoint && c.customEndpoint != "" {
		endpoint = c.customEndpoint
	}

	payload, _ := json.Marshal(map[string]any{
		"host":        normHost,
		"key":         apiKey,
		"keyLocation": keyLocation,
		"urlList":     matched,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không kết nối được IndexNow: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	res := &SubmitResult{
		Endpoint:   endpoint,
		Host:       normHost,
		URLCount:   len(matched),
		HTTPStatus: resp.StatusCode,
	}

	switch resp.StatusCode {
	case http.StatusOK:
		res.Message = "Gửi thành công (200 OK — IndexNow đã xác nhận key và nhận URL)"
		return res, nil
	case http.StatusAccepted:
		res.Message = "Đã tiếp nhận (202 Accepted — IndexNow đang xác minh file key)"
		return res, nil
	case http.StatusBadRequest:
		return res, errors.New("Dữ liệu gửi lên IndexNow không hợp lệ (400 Bad Request)")
	case http.StatusForbidden:
		return res, fmt.Errorf("Key không hợp lệ hoặc chưa upload file %s.txt lên website (403 Forbidden)", apiKey)
	case http.StatusUnprocessableEntity:
		return res, fmt.Errorf("URL không khớp với domain %s hoặc file key sai định dạng (422)", normHost)
	case http.StatusTooManyRequests:
		return res, errors.New("Gửi quá nhanh tới IndexNow, vui lòng thử lại sau (429 Too Many Requests)")
	default:
		return res, fmt.Errorf("IndexNow trả về HTTP %d", resp.StatusCode)
	}
}
