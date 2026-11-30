package googleindex

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const defaultPublishURL = "https://indexing.googleapis.com/v3/urlNotifications:publish"
const defaultTokenURI = "https://oauth2.googleapis.com/token"
const indexingScope = "https://www.googleapis.com/auth/indexing"

type ServiceAccountJSON struct {
	Type        string `json:"type"`
	ProjectID   string `json:"project_id"`
	PrivateKey  string `json:"private_key"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

type PublishResult struct {
	URL        string `json:"url"`
	ActionType string `json:"actionType"`
	HTTPStatus int    `json:"httpStatus"`
	Message    string `json:"message"`
}

type cachedToken struct {
	token     string
	expiresAt time.Time
}

type Client struct {
	httpClient      *http.Client
	publishEndpoint string

	mu     sync.Mutex
	tokens map[string]cachedToken
}

func NewClient() *Client {
	return &Client{
		httpClient:      &http.Client{Timeout: 15 * time.Second},
		publishEndpoint: defaultPublishURL,
		tokens:          make(map[string]cachedToken),
	}
}

func ParseAndValidateServiceAccount(rawJSON string) (*ServiceAccountJSON, error) {
	var sa ServiceAccountJSON
	if err := json.Unmarshal([]byte(strings.TrimSpace(rawJSON)), &sa); err != nil {
		return nil, fmt.Errorf("JSON Service Account không hợp lệ: %w", err)
	}
	if sa.Type != "service_account" {
		return nil, errors.New("file JSON phải có \"type\": \"service_account\"")
	}
	sa.ClientEmail = strings.TrimSpace(sa.ClientEmail)
	if sa.ClientEmail == "" {
		return nil, errors.New("thiếu trường client_email trong Service Account JSON")
	}
	if _, err := parseRSAPrivateKey(sa.PrivateKey); err != nil {
		return nil, fmt.Errorf("private_key không hợp lệ: %w", err)
	}
	if strings.TrimSpace(sa.TokenURI) == "" {
		sa.TokenURI = defaultTokenURI
	}
	return &sa, nil
}

func parseRSAPrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemStr)))
	if block == nil {
		return nil, errors.New("không giải mã được khối PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rsaKey, ok := k.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("khóa không phải RSA")
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("định dạng private key không được hỗ trợ")
}

func deriveKey(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func EncryptJSON(secret, rawJSON string) (string, error) {
	block, err := aes.NewCipher(deriveKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(rawJSON), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func DecryptJSON(secret, encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(deriveKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(data) < ns {
		return "", errors.New("dữ liệu mã hóa không hợp lệ")
	}
	plain, err := gcm.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (c *Client) getAccessToken(ctx context.Context, sa *ServiceAccountJSON) (string, error) {
	c.mu.Lock()
	if cached, ok := c.tokens[sa.ClientEmail]; ok && time.Now().Before(cached.expiresAt) {
		tok := cached.token
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	rsaKey, err := parseRSAPrivateKey(sa.PrivateKey)
	if err != nil {
		return "", err
	}

	tokenURI := strings.TrimSpace(sa.TokenURI)
	if tokenURI == "" {
		tokenURI = defaultTokenURI
	}

	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"iss":   sa.ClientEmail,
		"scope": indexingScope,
		"aud":   tokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	assertion, err := tok.SignedString(rsaKey)
	if err != nil {
		return "", fmt.Errorf("ký JWT thất bại: %w", err)
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("lỗi lấy Google OAuth token: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Google OAuth HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil || tokenResp.AccessToken == "" {
		return "", errors.New("không nhận được access_token từ Google OAuth")
	}

	c.mu.Lock()
	c.tokens[sa.ClientEmail] = cachedToken{
		token:     tokenResp.AccessToken,
		expiresAt: time.Now().Add(50 * time.Minute),
	}
	c.mu.Unlock()

	return tokenResp.AccessToken, nil
}

func (c *Client) Publish(ctx context.Context, sa *ServiceAccountJSON, targetURL, actionType string) (*PublishResult, error) {
	if actionType != "URL_DELETED" {
		actionType = "URL_UPDATED"
	}

	accessToken, err := c.getAccessToken(ctx, sa)
	if err != nil {
		return &PublishResult{URL: targetURL, ActionType: actionType, HTTPStatus: 401, Message: err.Error()}, err
	}

	payload, _ := json.Marshal(map[string]string{
		"url":  targetURL,
		"type": actionType,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.publishEndpoint, strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &PublishResult{URL: targetURL, ActionType: actionType, HTTPStatus: 502, Message: err.Error()}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	res := &PublishResult{
		URL:        targetURL,
		ActionType: actionType,
		HTTPStatus: resp.StatusCode,
	}

	switch resp.StatusCode {
	case http.StatusOK:
		res.Message = "Gửi Google Indexing API thành công (200 OK)"
		return res, nil
	case http.StatusTooManyRequests:
		res.Message = "Vượt quota ngày (429 Too Many Requests)"
		return res, errors.New(res.Message)
	case http.StatusForbidden:
		res.Message = fmt.Sprintf("Chưa cấp quyền Owner cho %s trong Google Search Console (403)", sa.ClientEmail)
		return res, errors.New(res.Message)
	default:
		res.Message = fmt.Sprintf("Google API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		return res, errors.New(res.Message)
	}
}
