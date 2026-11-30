package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/googleindex"
	"homeproxy-reseller/internal/oneindexer"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type GoogleIndexHandler struct {
	pool   *pgxpool.Pool
	cfg    *config.Config
	client *googleindex.Client
}

func NewGoogleIndexHandler(pool *pgxpool.Pool, cfg *config.Config, client *googleindex.Client) *GoogleIndexHandler {
	return &GoogleIndexHandler{pool: pool, cfg: cfg, client: client}
}

type GoogleAccountDTO struct {
	ID          string    `json:"id"`
	Label       string    `json:"label"`
	ClientEmail string    `json:"clientEmail"`
	ProjectID   string    `json:"projectId"`
	DailyLimit  int       `json:"dailyLimit"`
	UsedToday   int       `json:"usedToday"`
	Remaining   int       `json:"remaining"`
	CreatedAt   time.Time `json:"createdAt"`
}

type GoogleLogDTO struct {
	ID           string    `json:"id"`
	AccountEmail string    `json:"accountEmail"`
	URL          string    `json:"url"`
	ActionType   string    `json:"actionType"`
	HTTPStatus   int       `json:"httpStatus"`
	Message      string    `json:"message"`
	CreatedAt    time.Time `json:"createdAt"`
}

func (h *GoogleIndexHandler) resetStaleQuotas(ctx context.Context, userID string) {
	_, _ = h.pool.Exec(ctx, `
		UPDATE google_service_accounts
		SET used_today = 0, quota_date = CURRENT_DATE
		WHERE user_id = $1::uuid AND quota_date < CURRENT_DATE
	`, userID)
}

func (h *GoogleIndexHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	h.resetStaleQuotas(r.Context(), claims.UserID)

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, label, client_email, project_id, daily_limit, used_today, created_at
		FROM google_service_accounts
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được danh sách Google Service Account")
		return
	}
	defer rows.Close()

	accounts := make([]GoogleAccountDTO, 0)
	totalLimit := 0
	totalUsed := 0
	for rows.Next() {
		var a GoogleAccountDTO
		if err := rows.Scan(&a.ID, &a.Label, &a.ClientEmail, &a.ProjectID, &a.DailyLimit, &a.UsedToday, &a.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu Service Account")
			return
		}
		a.Remaining = a.DailyLimit - a.UsedToday
		if a.Remaining < 0 {
			a.Remaining = 0
		}
		totalLimit += a.DailyLimit
		totalUsed += a.UsedToday
		accounts = append(accounts, a)
	}

	totalRemaining := totalLimit - totalUsed
	if totalRemaining < 0 {
		totalRemaining = 0
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":        accounts,
		"totalDailyLimit": totalLimit,
		"totalUsedToday":  totalUsed,
		"totalRemaining":  totalRemaining,
	})
}

func (h *GoogleIndexHandler) AddAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Label              string `json:"label"`
		ServiceAccountJSON string `json:"serviceAccountJson"`
		DailyLimit         int    `json:"dailyLimit"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu Service Account không hợp lệ")
		return
	}

	sa, err := googleindex.ParseAndValidateServiceAccount(req.ServiceAccountJSON)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.DailyLimit <= 0 || req.DailyLimit > 5000 {
		req.DailyLimit = 200
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = sa.ProjectID
	}

	encrypted, err := googleindex.EncryptJSON(h.cfg.JWTSecret, req.ServiceAccountJSON)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể mã hóa Service Account JSON")
		return
	}

	var acc GoogleAccountDTO
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO google_service_accounts (user_id, label, client_email, project_id, encrypted_json, daily_limit)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, client_email) DO UPDATE
		SET label = EXCLUDED.label,
		    project_id = EXCLUDED.project_id,
		    encrypted_json = EXCLUDED.encrypted_json,
		    daily_limit = EXCLUDED.daily_limit
		RETURNING id::text, label, client_email, project_id, daily_limit, used_today, created_at
	`, claims.UserID, label, sa.ClientEmail, sa.ProjectID, encrypted, req.DailyLimit).Scan(
		&acc.ID, &acc.Label, &acc.ClientEmail, &acc.ProjectID, &acc.DailyLimit, &acc.UsedToday, &acc.CreatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể lưu Google Service Account")
		return
	}
	acc.Remaining = acc.DailyLimit - acc.UsedToday
	if acc.Remaining < 0 {
		acc.Remaining = 0
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"account": acc,
	})
}

func (h *GoogleIndexHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	id := strings.TrimSpace(chi.URLParam(r, "id"))
	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM google_service_accounts WHERE id = $1::uuid AND user_id = $2::uuid
	`, id, claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Không xóa được Service Account")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Không tìm thấy Service Account")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type saRow struct {
	id            string
	clientEmail   string
	encryptedJSON string
}

func (h *GoogleIndexHandler) PublishWithRotation(
	ctx context.Context,
	userID, targetURL, actionType string,
) (accountEmail string, httpStatus int, msg string, quotaExhausted bool, err error) {
	h.resetStaleQuotas(ctx, userID)

	rows, err := h.pool.Query(ctx, `
		SELECT id::text, client_email, encrypted_json
		FROM google_service_accounts
		WHERE user_id = $1::uuid AND used_today < daily_limit
		ORDER BY used_today ASC, created_at ASC
	`, userID)
	if err != nil {
		return "", 500, "Lỗi truy vấn Service Account", false, err
	}

	var candidates []saRow
	for rows.Next() {
		var r saRow
		if scanErr := rows.Scan(&r.id, &r.clientEmail, &r.encryptedJSON); scanErr == nil {
			candidates = append(candidates, r)
		}
	}
	rows.Close()

	if len(candidates) == 0 {
		return "", 429, "Không còn Service Account nào còn quota hôm nay (thêm key JSON hoặc chờ ngày mới)", true, errors.New("quota exhausted")
	}

	for _, cand := range candidates {
		rawJSON, decErr := googleindex.DecryptJSON(h.cfg.JWTSecret, cand.encryptedJSON)
		if decErr != nil {
			continue
		}
		sa, parseErr := googleindex.ParseAndValidateServiceAccount(rawJSON)
		if parseErr != nil {
			continue
		}

		res, pubErr := h.client.Publish(ctx, sa, targetURL, actionType)
		if res != nil && res.HTTPStatus == http.StatusTooManyRequests {
			_, _ = h.pool.Exec(ctx, `
				UPDATE google_service_accounts SET used_today = daily_limit WHERE id = $1::uuid
			`, cand.id)
			continue
		}

		statusCode := 500
		message := ""
		if res != nil {
			statusCode = res.HTTPStatus
			message = res.Message
		} else if pubErr != nil {
			message = pubErr.Error()
		}

		_, _ = h.pool.Exec(ctx, `
			UPDATE google_service_accounts SET used_today = used_today + 1 WHERE id = $1::uuid
		`, cand.id)
		_, _ = h.pool.Exec(ctx, `
			INSERT INTO google_indexing_logs (user_id, account_email, url, action_type, http_status, message)
			VALUES ($1::uuid, $2, $3, $4, $5, $6)
		`, userID, cand.clientEmail, targetURL, actionType, statusCode, message)

		return cand.clientEmail, statusCode, message, false, pubErr
	}

	return "", 429, "Tất cả Service Account đều đã chạm giới hạn 429 hôm nay", true, errors.New("all accounts hit 429")
}

func (h *GoogleIndexHandler) PublishBatch(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		LinksText  string `json:"linksText"`
		ActionType string `json:"actionType"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi Google Indexing không hợp lệ")
		return
	}

	urls := oneindexer.ParseLinks(req.LinksText)
	if len(urls) == 0 {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập ít nhất 1 URL hợp lệ")
		return
	}
	if len(urls) > 200 {
		writeError(w, http.StatusBadRequest, "Gửi trực tiếp tối đa 200 URL/lần. Với danh sách lớn hơn, hãy dùng nút 'Đưa vào Hàng đợi'.")
		return
	}

	actionType := req.ActionType
	if actionType != "URL_DELETED" {
		actionType = "URL_UPDATED"
	}

	type itemResult struct {
		URL          string `json:"url"`
		AccountEmail string `json:"accountEmail"`
		HTTPStatus   int    `json:"httpStatus"`
		Success      bool   `json:"success"`
		Message      string `json:"message"`
	}

	results := make([]itemResult, 0, len(urls))
	succeeded := 0
	failed := 0
	quotaExhausted := false

	for _, u := range urls {
		accEmail, code, msg, exhausted, err := h.PublishWithRotation(r.Context(), claims.UserID, u, actionType)
		okItem := err == nil && code >= 200 && code < 300
		if okItem {
			succeeded++
		} else {
			failed++
		}
		results = append(results, itemResult{
			URL:          u,
			AccountEmail: accEmail,
			HTTPStatus:   code,
			Success:      okItem,
			Message:      msg,
		})
		if exhausted {
			quotaExhausted = true
			break
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"submitted":      len(results),
		"succeeded":      succeeded,
		"failed":         failed,
		"quotaExhausted": quotaExhausted,
		"results":        results,
	})
}

func (h *GoogleIndexHandler) ListLogs(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, account_email, url, action_type, http_status, message, created_at
		FROM google_indexing_logs
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 100
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được lịch sử Google Indexing")
		return
	}
	defer rows.Close()

	logs := make([]GoogleLogDTO, 0)
	for rows.Next() {
		var l GoogleLogDTO
		if err := rows.Scan(&l.ID, &l.AccountEmail, &l.URL, &l.ActionType, &l.HTTPStatus, &l.Message, &l.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc lịch sử Google Indexing")
			return
		}
		logs = append(logs, l)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"logs": logs,
	})
}
