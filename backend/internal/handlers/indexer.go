package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/oneindexer"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const oneIndexerSettingsKey = "oneindexer_credentials"

func LoadSavedIndexerCredentials(ctx context.Context, pool *pgxpool.Pool, secret string, client *oneindexer.Client) {
	if client.IsConfiguredInEnv() {
		return
	}
	var encoded string
	err := pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, oneIndexerSettingsKey).Scan(&encoded)
	if err != nil || strings.TrimSpace(encoded) == "" {
		return
	}
	email, password, err := oneindexer.DecryptCredentials(secret, encoded)
	if err != nil || email == "" || password == "" {
		return
	}
	client.SetCredentials(email, password)
}

type IndexerHandler struct {
	pool   *pgxpool.Pool
	client *oneindexer.Client
	cfg    *config.Config
}

func NewIndexerHandler(pool *pgxpool.Pool, client *oneindexer.Client, cfg *config.Config) *IndexerHandler {
	return &IndexerHandler{pool: pool, client: client, cfg: cfg}
}

func maskToken(tok string) string {
	tok = strings.TrimSpace(tok)
	if len(tok) <= 6 {
		if tok == "" {
			return ""
		}
		return "******"
	}
	return strings.Repeat("*", len(tok)-6) + tok[len(tok)-6:]
}

func sanitizeUserInfo(info *oneindexer.UserInfo) *oneindexer.UserInfo {
	if info == nil {
		return nil
	}
	cp := *info
	cp.Token = maskToken(cp.Token)
	return &cp
}

func (h *IndexerHandler) Status(w http.ResponseWriter, r *http.Request) {
	connected, email := h.client.Status()
	defaultEmail := h.cfg.OneIndexerEmail
	if email != "" {
		defaultEmail = email
	}

	if !connected && !h.client.IsConfiguredInEnv() {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected":       false,
			"configuredInEnv": false,
			"defaultEmail":    defaultEmail,
			"email":           email,
			"userInfo":        nil,
		})
		return
	}

	info, err := h.client.GetUserInfo(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected":       false,
			"configuredInEnv": h.client.IsConfiguredInEnv(),
			"defaultEmail":    defaultEmail,
			"email":           email,
			"userInfo":        nil,
			"error":           err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"connected":       true,
		"configuredInEnv": h.client.IsConfiguredInEnv(),
		"defaultEmail":    defaultEmail,
		"email":           info.Email,
		"userInfo":        sanitizeUserInfo(info),
	})
}

func (h *IndexerHandler) Connect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu đăng nhập 1Indexer không hợp lệ")
		return
	}

	info, err := h.client.Connect(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}

	if encoded, encErr := oneindexer.EncryptCredentials(h.cfg.JWTSecret, req.Email, req.Password); encErr == nil {
		_, _ = h.pool.Exec(r.Context(), `
			INSERT INTO app_settings (key, value, updated_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
		`, oneIndexerSettingsKey, encoded)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"connected": true,
		"userInfo":  sanitizeUserInfo(info),
	})
}

func (h *IndexerHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	h.client.Disconnect()
	_, _ = h.pool.Exec(r.Context(), `DELETE FROM app_settings WHERE key = $1`, oneIndexerSettingsKey)
	writeJSON(w, http.StatusOK, map[string]any{
		"connected": false,
	})
}

func (h *IndexerHandler) ListCampaigns(w http.ResponseWriter, r *http.Request) {
	info, err := h.client.GetUserInfo(r.Context())
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, oneindexer.ErrNotConnected) {
			status = http.StatusPreconditionRequired
		}
		writeError(w, status, err.Error())
		return
	}

	campaigns, err := h.client.ListCampaigns(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"userInfo":  sanitizeUserInfo(info),
		"campaigns": campaigns,
	})
}

func (h *IndexerHandler) GetCampaign(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Mã campaign không hợp lệ")
		return
	}

	detail, err := h.client.GetCampaign(r.Context(), id)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, oneindexer.ErrNotConnected) {
			status = http.StatusPreconditionRequired
		}
		writeError(w, status, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"campaign": detail,
	})
}

func (h *IndexerHandler) CreateCampaign(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req struct {
		Name      string `json:"name"`
		NDays     int    `json:"nDays"`
		LinksText string `json:"linksText"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu tạo campaign không hợp lệ")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập tên Campaign")
		return
	}
	if req.NDays < 1 {
		req.NDays = 1
	}

	links := oneindexer.ParseLinks(req.LinksText)
	if len(links) == 0 {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập ít nhất 1 URL hợp lệ (bắt đầu bằng http:// hoặc https://)")
		return
	}

	if err := h.client.CreateCampaign(r.Context(), name, req.NDays, links); err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, oneindexer.ErrNotConnected) {
			status = http.StatusPreconditionRequired
		}
		writeError(w, status, err.Error())
		return
	}

	_, _ = h.pool.Exec(r.Context(), `
		INSERT INTO indexer_logs (user_id, campaign_name, n_days, link_count, status)
		VALUES ($1::uuid, $2, $3, $4, 'submitted')
	`, claims.UserID, name, req.NDays, len(links))

	info, _ := h.client.GetUserInfo(r.Context())

	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":        true,
		"linkCount": len(links),
		"userInfo":  sanitizeUserInfo(info),
	})
}

func (h *IndexerHandler) DeleteCampaign(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Mã campaign không hợp lệ")
		return
	}

	if err := h.client.DeleteCampaign(r.Context(), id); err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, oneindexer.ErrNotConnected) {
			status = http.StatusPreconditionRequired
		}
		writeError(w, status, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
	})
}
