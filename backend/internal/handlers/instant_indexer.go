package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/instantindexer"
	"homeproxy-reseller/internal/oneindexer"

	"github.com/jackc/pgx/v5/pgxpool"
)

type InstantIndexerHandler struct {
	pool   *pgxpool.Pool
	client *instantindexer.Client
}

func NewInstantIndexerHandler(pool *pgxpool.Pool, client *instantindexer.Client) *InstantIndexerHandler {
	return &InstantIndexerHandler{pool: pool, client: client}
}

type InstantIndexerLogDTO struct {
	ID               string    `json:"id"`
	Project          string    `json:"project"`
	Mode             string    `json:"mode"`
	URLsSubmitted    int       `json:"urlsSubmitted"`
	CreditPerURL     int       `json:"creditPerUrl"`
	CreditsUsed      int       `json:"creditsUsed"`
	CreditsRemaining int64     `json:"creditsRemaining"`
	URLs             []string  `json:"urls"`
	CreatedAt        time.Time `json:"createdAt"`
}

func (h *InstantIndexerHandler) Balance(w http.ResponseWriter, r *http.Request) {
	if !h.client.IsConfigured() {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured": false,
			"credits":    0,
			"keyName":    "",
		})
		return
	}

	bal, statusCode, err := h.client.GetBalance(r.Context())
	if err != nil {
		if statusCode < 400 {
			statusCode = http.StatusBadGateway
		}
		writeError(w, statusCode, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true,
		"credits":    bal.Credits,
		"keyName":    bal.KeyName,
	})
}

func (h *InstantIndexerHandler) History(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, project, mode, urls_submitted, credit_per_url, credits_used, credits_remaining, urls, created_at
		FROM instant_indexer_logs
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 50
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được lịch sử gửi link InstantIndexer")
		return
	}
	defer rows.Close()

	logs := make([]InstantIndexerLogDTO, 0)
	for rows.Next() {
		var item InstantIndexerLogDTO
		var rawURLs json.RawMessage
		if err := rows.Scan(
			&item.ID, &item.Project, &item.Mode, &item.URLsSubmitted, &item.CreditPerURL,
			&item.CreditsUsed, &item.CreditsRemaining, &rawURLs, &item.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu lịch sử")
			return
		}
		item.URLs = []string{}
		_ = json.Unmarshal(rawURLs, &item.URLs)
		logs = append(logs, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"logs": logs,
	})
}

func (h *InstantIndexerHandler) Submit(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Project   string `json:"project"`
		LinksText string `json:"linksText"`
		Instant   bool   `json:"instant"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi link không hợp lệ")
		return
	}

	urls := oneindexer.ParseLinks(req.LinksText)
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập ít nhất 1 URL hợp lệ (http:// hoặc https://)")
		return
	}
	if len(urls) > 1000 {
		writeError(w, http.StatusBadRequest, "Mỗi lần gửi tối đa 1.000 URL")
		return
	}

	project := strings.TrimSpace(req.Project)
	res, statusCode, err := h.client.SubmitURLs(r.Context(), project, urls, req.Instant)
	if err != nil {
		if statusCode < 400 {
			statusCode = http.StatusBadGateway
		}
		writeError(w, statusCode, err.Error())
		return
	}

	finalProject := strings.TrimSpace(res.Project)
	if finalProject == "" {
		finalProject = project
	}
	if finalProject == "" {
		finalProject = "instant_campaign"
	}
	mode := strings.TrimSpace(res.Type)
	if mode == "" {
		if req.Instant {
			mode = "instant"
		} else {
			mode = "normal"
		}
	}

	urlsJSON, _ := json.Marshal(urls)
	var logItem InstantIndexerLogDTO
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO instant_indexer_logs (
			user_id, project, mode, urls_submitted, credit_per_url, credits_used, credits_remaining, urls
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::jsonb)
		RETURNING id::text, project, mode, urls_submitted, credit_per_url, credits_used, credits_remaining, created_at
	`,
		claims.UserID, finalProject, mode, res.URLsSubmitted, res.CreditPerURL, res.CreditsUsed, res.CreditsRemaining, string(urlsJSON),
	).Scan(
		&logItem.ID, &logItem.Project, &logItem.Mode, &logItem.URLsSubmitted, &logItem.CreditPerURL,
		&logItem.CreditsUsed, &logItem.CreditsRemaining, &logItem.CreatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Đã gửi link thành công nhưng không lưu được lịch sử cục bộ")
		return
	}
	logItem.URLs = urls

	writeJSON(w, http.StatusCreated, map[string]any{
		"result": res,
		"log":    logItem,
	})
}
