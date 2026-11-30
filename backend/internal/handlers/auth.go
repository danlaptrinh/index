package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/homeproxy"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuthHandler struct {
	pool *pgxpool.Pool
	cfg  *config.Config
	hp   *homeproxy.Client
}

func NewAuthHandler(pool *pgxpool.Pool, cfg *config.Config, hp *homeproxy.Client) *AuthHandler {
	return &AuthHandler{pool: pool, cfg: cfg, hp: hp}
}

type UserDTO struct {
	ID        string    `json:"id"`
	FullName  string    `json:"fullName"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Role      string    `json:"role"`
	Balance   int64     `json:"balance"`
	CreatedAt time.Time `json:"createdAt"`
}

type registerRequest struct {
	FullName string `json:"fullName"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) enrichAccountResponse(ctx context.Context, user UserDTO) map[string]any {
	resp := map[string]any{
		"user":          user,
		"balanceSource": "local",
	}
	if h.cfg.WalletMode == "homeproxy" && h.hp != nil {
		if acct, err := h.hp.GetAccount(ctx, false); err == nil && acct != nil {
			user.Balance = acct.Balance
			resp["user"] = user
			resp["balanceSource"] = "homeproxy"
			resp["homeproxyAccount"] = acct
		}
	}
	return resp
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu đăng ký không hợp lệ")
		return
	}

	fullName := strings.TrimSpace(req.FullName)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	phone := strings.TrimSpace(req.Phone)
	password := req.Password

	if len([]rune(fullName)) < 2 {
		writeError(w, http.StatusBadRequest, "Họ và tên phải có ít nhất 2 ký tự")
		return
	}
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, ".") {
		writeError(w, http.StatusBadRequest, "Địa chỉ email không hợp lệ")
		return
	}
	if len(password) < 8 {
		writeError(w, http.StatusBadRequest, "Mật khẩu phải có ít nhất 8 ký tự")
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể mã hóa mật khẩu")
		return
	}

	var user UserDTO
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO users (full_name, email, phone, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, full_name, email, phone, role, balance, created_at
	`, fullName, email, phone, hash).Scan(
		&user.ID, &user.FullName, &user.Email, &user.Phone, &user.Role, &user.Balance, &user.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "Email này đã được đăng ký tài khoản")
			return
		}
		writeError(w, http.StatusInternalServerError, "Không thể tạo tài khoản mới")
		return
	}

	token, err := auth.SignToken(h.cfg.JWTSecret, user.ID, user.Email, user.Role, 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể khởi tạo phiên đăng nhập")
		return
	}
	auth.SetSessionCookie(w, token, h.cfg.AppEnv == "production")

	writeJSON(w, http.StatusCreated, h.enrichAccountResponse(r.Context(), user))
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu đăng nhập không hợp lệ")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "Vui lòng nhập đầy đủ email và mật khẩu")
		return
	}

	var user UserDTO
	var passwordHash string
	err := h.pool.QueryRow(r.Context(), `
		SELECT id::text, full_name, email, phone, role, balance, created_at, password_hash
		FROM users
		WHERE email = $1
	`, email).Scan(
		&user.ID, &user.FullName, &user.Email, &user.Phone, &user.Role, &user.Balance, &user.CreatedAt, &passwordHash,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "Email hoặc mật khẩu không đúng")
			return
		}
		writeError(w, http.StatusInternalServerError, "Lỗi kiểm tra thông tin đăng nhập")
		return
	}

	if !auth.CheckPassword(passwordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "Email hoặc mật khẩu không đúng")
		return
	}

	token, err := auth.SignToken(h.cfg.JWTSecret, user.ID, user.Email, user.Role, 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể khởi tạo phiên đăng nhập")
		return
	}
	auth.SetSessionCookie(w, token, h.cfg.AppEnv == "production")

	writeJSON(w, http.StatusOK, h.enrichAccountResponse(r.Context(), user))
}

func (h *AuthHandler) Logout(w http.ResponseWriter, _ *http.Request) {
	auth.ClearSessionCookie(w, h.cfg.AppEnv == "production")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var user UserDTO
	err := h.pool.QueryRow(r.Context(), `
		SELECT id::text, full_name, email, phone, role, balance, created_at
		FROM users
		WHERE id = $1::uuid
	`, claims.UserID).Scan(
		&user.ID, &user.FullName, &user.Email, &user.Phone, &user.Role, &user.Balance, &user.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			auth.ClearSessionCookie(w, h.cfg.AppEnv == "production")
			writeError(w, http.StatusUnauthorized, "Phiên đăng nhập không còn hợp lệ")
			return
		}
		writeError(w, http.StatusInternalServerError, "Không tải được thông tin tài khoản")
		return
	}

	writeJSON(w, http.StatusOK, h.enrichAccountResponse(r.Context(), user))
}
