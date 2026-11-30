package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/homeproxy"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WalletHandler struct {
	pool *pgxpool.Pool
	cfg  *config.Config
	hp   *homeproxy.Client
}

func NewWalletHandler(pool *pgxpool.Pool, cfg *config.Config, hp *homeproxy.Client) *WalletHandler {
	return &WalletHandler{pool: pool, cfg: cfg, hp: hp}
}

type WalletTransactionDTO struct {
	ID            string    `json:"id"`
	TxCode        string    `json:"txCode"`
	Type          string    `json:"type"`
	Amount        int64     `json:"amount"`
	BalanceBefore int64     `json:"balanceBefore"`
	BalanceAfter  int64     `json:"balanceAfter"`
	Status        string    `json:"status"`
	Description   string    `json:"description"`
	RefID         string    `json:"refId"`
	CreatedAt     time.Time `json:"createdAt"`
}

type amountRequest struct {
	Amount int64 `json:"amount"`
}

func (h *WalletHandler) HomeProxyAccount(w http.ResponseWriter, r *http.Request) {
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	acct, err := h.hp.GetAccount(r.Context(), forceRefresh)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Không thể lấy số dư từ HomeProxy: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account": acct,
	})
}

func (h *WalletHandler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, tx_code, type, amount, balance_before, balance_after, status, description, ref_id, created_at
		FROM wallet_transactions
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 100
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được lịch sử giao dịch")
		return
	}
	defer rows.Close()

	txs := make([]WalletTransactionDTO, 0)
	for rows.Next() {
		var t WalletTransactionDTO
		if err := rows.Scan(
			&t.ID, &t.TxCode, &t.Type, &t.Amount, &t.BalanceBefore, &t.BalanceAfter,
			&t.Status, &t.Description, &t.RefID, &t.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu ví")
			return
		}
		txs = append(txs, t)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
	})
}

func (h *WalletHandler) DepositIntent(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req amountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Số tiền nạp không hợp lệ")
		return
	}
	if req.Amount < 10000 || req.Amount > 50000000 {
		writeError(w, http.StatusBadRequest, "Số tiền nạp phải từ 10.000đ đến 50.000.000đ")
		return
	}

	if h.cfg.WalletMode == "homeproxy" {
		tx, err := h.hp.CreateDeposit(r.Context(), req.Amount)
		if err != nil {
			writeError(w, http.StatusBadGateway, "Không tạo được lệnh nạp tiền trên HomeProxy: "+err.Error())
			return
		}
		qrURL := strings.TrimSpace(tx.QRCode)
		if !strings.HasPrefix(qrURL, "http://") && !strings.HasPrefix(qrURL, "https://") && !strings.HasPrefix(qrURL, "data:image") {
			qrURL = fmt.Sprintf(
				"https://img.vietqr.io/image/%s-%s-compact2.png?amount=%d&addInfo=%s&accountName=%s",
				url.PathEscape(tx.BankCode),
				url.PathEscape(tx.AccountNumber),
				tx.Amount,
				url.QueryEscape(tx.Description),
				url.QueryEscape(tx.AccountName),
			)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"source":         "homeproxy",
			"code":           tx.Code,
			"status":         tx.Status,
			"amount":         tx.Amount,
			"bankCode":       tx.BankCode,
			"bankName":       tx.BankName,
			"accountNo":      tx.AccountNumber,
			"accountName":    tx.AccountName,
			"transferMemo":   tx.Description,
			"qrUrl":          qrURL,
			"sandboxEnabled": false,
		})
		return
	}

	shortID := strings.ToUpper(strings.ReplaceAll(claims.UserID, "-", ""))
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	memo := fmt.Sprintf("NAP %s", shortID)
	qrURL := fmt.Sprintf(
		"https://img.vietqr.io/image/%s-%s-compact2.png?amount=%d&addInfo=%s&accountName=%s",
		url.PathEscape(h.cfg.BankCode),
		url.PathEscape(h.cfg.BankAccountNo),
		req.Amount,
		url.QueryEscape(memo),
		url.QueryEscape(h.cfg.BankAccountName),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"source":         "local",
		"amount":         req.Amount,
		"bankCode":       h.cfg.BankCode,
		"bankName":       h.cfg.BankName,
		"accountNo":      h.cfg.BankAccountNo,
		"accountName":    h.cfg.BankAccountName,
		"transferMemo":   memo,
		"qrUrl":          qrURL,
		"sandboxEnabled": h.cfg.AppEnv == "development",
	})
}

func (h *WalletHandler) SandboxTopup(w http.ResponseWriter, r *http.Request) {
	if h.cfg.AppEnv != "development" || h.cfg.WalletMode == "homeproxy" {
		writeError(w, http.StatusForbidden, "Nạp thử Sandbox chỉ khả dụng khi WALLET_MODE=local trong môi trường development")
		return
	}

	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	var req amountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Số tiền nạp thử không hợp lệ")
		return
	}
	if req.Amount < 10000 || req.Amount > 5000000 {
		writeError(w, http.StatusBadRequest, "Số tiền nạp thử phải từ 10.000đ đến 5.000.000đ")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể mở giao dịch nạp ví")
		return
	}
	defer tx.Rollback(r.Context())

	var balanceBefore int64
	err = tx.QueryRow(r.Context(), `
		SELECT balance FROM users WHERE id = $1::uuid FOR UPDATE
	`, claims.UserID).Scan(&balanceBefore)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "Tài khoản không tồn tại")
			return
		}
		writeError(w, http.StatusInternalServerError, "Lỗi đọc số dư ví")
		return
	}

	balanceAfter := balanceBefore + req.Amount
	if _, err := tx.Exec(r.Context(), `
		UPDATE users SET balance = $1, updated_at = NOW() WHERE id = $2::uuid
	`, balanceAfter, claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể cộng số dư ví")
		return
	}

	txCode := generateCode("DEP")
	var txDTO WalletTransactionDTO
	err = tx.QueryRow(r.Context(), `
		INSERT INTO wallet_transactions (tx_code, user_id, type, amount, balance_before, balance_after, status, description, ref_id)
		VALUES ($1, $2::uuid, 'deposit', $3, $4, $5, 'completed', 'Nạp tiền thử nghiệm (Sandbox Dev)', $1)
		RETURNING id::text, tx_code, type, amount, balance_before, balance_after, status, description, ref_id, created_at
	`, txCode, claims.UserID, req.Amount, balanceBefore, balanceAfter).Scan(
		&txDTO.ID, &txDTO.TxCode, &txDTO.Type, &txDTO.Amount, &txDTO.BalanceBefore, &txDTO.BalanceAfter,
		&txDTO.Status, &txDTO.Description, &txDTO.RefID, &txDTO.CreatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể lưu lịch sử nạp tiền")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể hoàn tất giao dịch nạp tiền")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"balance":     balanceAfter,
		"transaction": txDTO,
	})
}
