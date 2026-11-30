package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/indexnow"
	"homeproxy-reseller/internal/oneindexer"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type IndexNowHandler struct {
	pool   *pgxpool.Pool
	client *indexnow.Client
}

func NewIndexNowHandler(pool *pgxpool.Pool, client *indexnow.Client) *IndexNowHandler {
	return &IndexNowHandler{pool: pool, client: client}
}

type IndexNowSiteDTO struct {
	ID          string    `json:"id"`
	Host        string    `json:"host"`
	APIKey      string    `json:"apiKey"`
	KeyLocation string    `json:"keyLocation"`
	Verified    bool      `json:"verified"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type IndexNowLogDTO struct {
	ID         string    `json:"id"`
	Host       string    `json:"host"`
	Endpoint   string    `json:"endpoint"`
	URLCount   int       `json:"urlCount"`
	HTTPStatus int       `json:"httpStatus"`
	Message    string    `json:"message"`
	URLs       []string  `json:"urls"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (h *IndexNowHandler) ListSites(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, host, api_key, key_location, verified, created_at, updated_at
		FROM indexnow_sites
		WHERE user_id = $1::uuid
		ORDER BY updated_at DESC
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được danh sách domain IndexNow")
		return
	}
	defer rows.Close()

	sites := make([]IndexNowSiteDTO, 0)
	for rows.Next() {
		var s IndexNowSiteDTO
		if err := rows.Scan(&s.ID, &s.Host, &s.APIKey, &s.KeyLocation, &s.Verified, &s.CreatedAt, &s.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu domain IndexNow")
			return
		}
		sites = append(sites, s)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sites": sites,
	})
}

func (h *IndexNowHandler) SaveSite(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Host        string `json:"host"`
		APIKey      string `json:"apiKey"`
		KeyLocation string `json:"keyLocation"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu domain IndexNow không hợp lệ")
		return
	}

	host := indexnow.NormalizeHost(req.Host)
	if host == "" {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập domain hợp lệ (VD: phimvuihd.net)")
		return
	}

	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		generated, err := indexnow.GenerateKey()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Không thể tạo key IndexNow")
			return
		}
		apiKey = generated
	} else if !indexnow.ValidateKey(apiKey) {
		writeError(w, http.StatusBadRequest, "IndexNow Key phải dài 8–128 ký tự và chỉ gồm chữ, số hoặc dấu '-'")
		return
	}

	keyLocation := strings.TrimSpace(req.KeyLocation)
	if keyLocation == "" {
		keyLocation = indexnow.DefaultKeyLocation(host, apiKey)
	}

	var site IndexNowSiteDTO
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO indexnow_sites (user_id, host, api_key, key_location, verified)
		VALUES ($1::uuid, $2, $3, $4, FALSE)
		ON CONFLICT (user_id, host) DO UPDATE
		SET api_key = EXCLUDED.api_key,
		    key_location = EXCLUDED.key_location,
		    verified = CASE WHEN indexnow_sites.api_key = EXCLUDED.api_key AND indexnow_sites.key_location = EXCLUDED.key_location THEN indexnow_sites.verified ELSE FALSE END,
		    updated_at = NOW()
		RETURNING id::text, host, api_key, key_location, verified, created_at, updated_at
	`, claims.UserID, host, apiKey, keyLocation).Scan(
		&site.ID, &site.Host, &site.APIKey, &site.KeyLocation, &site.Verified, &site.CreatedAt, &site.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không lưu được domain IndexNow")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"site": site,
	})
}

func (h *IndexNowHandler) DeleteSite(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	siteID := strings.TrimSpace(chi.URLParam(r, "id"))
	if siteID == "" {
		writeError(w, http.StatusBadRequest, "Thiếu ID domain")
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM indexnow_sites WHERE id = $1::uuid AND user_id = $2::uuid
	`, siteID, claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Không xóa được domain IndexNow")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Không tìm thấy domain")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *IndexNowHandler) VerifyKey(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		SiteID      string `json:"siteId"`
		Host        string `json:"host"`
		APIKey      string `json:"apiKey"`
		KeyLocation string `json:"keyLocation"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu kiểm tra key không hợp lệ")
		return
	}

	host := indexnow.NormalizeHost(req.Host)
	apiKey := strings.TrimSpace(req.APIKey)
	keyLocation := strings.TrimSpace(req.KeyLocation)
	if keyLocation == "" && host != "" && apiKey != "" {
		keyLocation = indexnow.DefaultKeyLocation(host, apiKey)
	}

	verified, statusCode, detail, err := h.client.VerifyKeyFile(r.Context(), keyLocation, apiKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if strings.TrimSpace(req.SiteID) != "" {
		_, _ = h.pool.Exec(r.Context(), `
			UPDATE indexnow_sites SET verified = $1, updated_at = NOW()
			WHERE id = $2::uuid AND user_id = $3::uuid
		`, verified, strings.TrimSpace(req.SiteID), claims.UserID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"verified":    verified,
		"statusCode":  statusCode,
		"detail":      detail,
		"keyLocation": keyLocation,
	})
}

func (h *IndexNowHandler) Submit(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Host        string `json:"host"`
		APIKey      string `json:"apiKey"`
		KeyLocation string `json:"keyLocation"`
		Engine      string `json:"engine"`
		LinksText   string `json:"linksText"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu gửi IndexNow không hợp lệ")
		return
	}

	host := indexnow.NormalizeHost(req.Host)
	if host == "" {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập domain (host) hợp lệ")
		return
	}

	parsed := oneindexer.ParseLinks(req.LinksText)
	if len(parsed) == 0 {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập ít nhất 1 URL hợp lệ (http:// hoặc https://)")
		return
	}

	matched, skipped := indexnow.FilterURLsForHost(parsed, host)
	if len(matched) == 0 {
		writeError(w, http.StatusBadRequest, "Không có URL nào thuộc domain "+host)
		return
	}

	res, err := h.client.Submit(r.Context(), req.Engine, host, req.APIKey, req.KeyLocation, matched)
	if err != nil {
		statusCode := http.StatusBadGateway
		if res != nil && res.HTTPStatus >= 400 {
			statusCode = res.HTTPStatus
		}
		writeError(w, statusCode, err.Error())
		return
	}

	urlsJSON, _ := json.Marshal(matched)
	var logItem IndexNowLogDTO
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO indexnow_logs (user_id, host, endpoint, url_count, http_status, message, urls)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb)
		RETURNING id::text, host, endpoint, url_count, http_status, message, created_at
	`, claims.UserID, res.Host, res.Endpoint, res.URLCount, res.HTTPStatus, res.Message, string(urlsJSON)).Scan(
		&logItem.ID, &logItem.Host, &logItem.Endpoint, &logItem.URLCount, &logItem.HTTPStatus, &logItem.Message, &logItem.CreatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Đã gửi IndexNow nhưng không lưu được lịch sử cục bộ")
		return
	}
	logItem.URLs = matched

	writeJSON(w, http.StatusCreated, map[string]any{
		"result":       res,
		"skippedCount": skipped,
		"log":          logItem,
	})
}

func (h *IndexNowHandler) History(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, host, endpoint, url_count, http_status, message, urls, created_at
		FROM indexnow_logs
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 50
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được lịch sử IndexNow")
		return
	}
	defer rows.Close()

	logs := make([]IndexNowLogDTO, 0)
	for rows.Next() {
		var item IndexNowLogDTO
		var rawURLs json.RawMessage
		if err := rows.Scan(
			&item.ID, &item.Host, &item.Endpoint, &item.URLCount, &item.HTTPStatus,
			&item.Message, &rawURLs, &item.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu lịch sử IndexNow")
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
