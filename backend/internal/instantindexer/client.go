package instantindexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type BalanceResponse struct {
	Status  string `json:"status"`
	Credits int64  `json:"credits"`
	KeyName string `json:"key_name"`
}

type SubmitResponse struct {
	Status           string `json:"status"`
	Message          string `json:"message"`
	Project          string `json:"project"`
	Type             string `json:"type"`
	URLsSubmitted    int    `json:"urls_submitted"`
	CreditPerURL     int    `json:"credit_per_url"`
	CreditsUsed      int    `json:"credits_used"`
	CreditsRemaining int64  `json:"credits_remaining"`
}

type apiErrorBody struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Required int64  `json:"required"`
	Balance  int64  `json:"balance"`
}

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  strings.TrimSpace(apiKey),
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (c *Client) IsConfigured() bool {
	return c.apiKey != ""
}

func (c *Client) GetBalance(ctx context.Context) (*BalanceResponse, int, error) {
	if !c.IsConfigured() {
		return nil, http.StatusPreconditionRequired, errors.New("INSTANTINDEXER_API_KEY chưa được cấu hình")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/balance.php", nil)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, http.StatusBadGateway, fmt.Errorf("không kết nối được InstantIndexer: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, parseAPIError(resp.StatusCode, body)
	}

	var parsed BalanceResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, http.StatusBadGateway, fmt.Errorf("không đọc được phản hồi từ InstantIndexer: %w", err)
	}
	if !strings.EqualFold(parsed.Status, "success") {
		return nil, http.StatusBadGateway, parseAPIError(resp.StatusCode, body)
	}
	return &parsed, http.StatusOK, nil
}

func (c *Client) SubmitURLs(ctx context.Context, project string, urls []string, instant bool) (*SubmitResponse, int, error) {
	if !c.IsConfigured() {
		return nil, http.StatusPreconditionRequired, errors.New("INSTANTINDEXER_API_KEY chưa được cấu hình")
	}
	if len(urls) == 0 {
		return nil, http.StatusBadRequest, errors.New("cần ít nhất 1 URL hợp lệ")
	}

	payloadMap := map[string]any{
		"urls":    urls,
		"instant": instant,
	}
	if p := strings.TrimSpace(project); p != "" {
		payloadMap["project"] = p
	}
	rawPayload, _ := json.Marshal(payloadMap)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/submit.php", bytes.NewReader(rawPayload))
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, http.StatusBadGateway, fmt.Errorf("không kết nối được InstantIndexer: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, parseAPIError(resp.StatusCode, body)
	}

	var parsed SubmitResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, http.StatusBadGateway, fmt.Errorf("không đọc được phản hồi từ InstantIndexer: %w", err)
	}
	if !strings.EqualFold(parsed.Status, "success") {
		return nil, http.StatusBadRequest, parseAPIError(resp.StatusCode, body)
	}
	return &parsed, http.StatusOK, nil
}

func parseAPIError(statusCode int, body []byte) error {
	var errBody apiErrorBody
	if err := json.Unmarshal(body, &errBody); err == nil && strings.TrimSpace(errBody.Message) != "" {
		if errBody.Required > 0 {
			return fmt.Errorf("%s (cần %d credit, hiện có %d)", errBody.Message, errBody.Required, errBody.Balance)
		}
		return errors.New(errBody.Message)
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed != "" {
		return fmt.Errorf("InstantIndexer HTTP %d: %s", statusCode, trimmed)
	}
	return fmt.Errorf("InstantIndexer trả về lỗi HTTP %d", statusCode)
}
