package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"homeproxy-reseller/internal/auth"
	"homeproxy-reseller/internal/config"
	"homeproxy-reseller/internal/homeproxy"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrdersHandler struct {
	pool *pgxpool.Pool
	cfg  *config.Config
	hp   *homeproxy.Client
}

func NewOrdersHandler(pool *pgxpool.Pool, cfg *config.Config, hp *homeproxy.Client) *OrdersHandler {
	return &OrdersHandler{pool: pool, cfg: cfg, hp: hp}
}

type OrderDTO struct {
	ID               string          `json:"id"`
	OrderCode        string          `json:"orderCode"`
	ProductID        string          `json:"productId"`
	ProductName      string          `json:"productName"`
	CategoryType     int             `json:"categoryType"`
	CategoryName     string          `json:"categoryName"`
	Provider         string          `json:"provider"`
	Unit             string          `json:"unit"`
	Period           string          `json:"period"`
	Quantity         int             `json:"quantity"`
	UnitPrice        int64           `json:"unitPrice"`
	TotalAmount      int64           `json:"totalAmount"`
	Status           string          `json:"status"`
	FulfillmentMode  string          `json:"fulfillmentMode"`
	ProxyCredentials json.RawMessage `json:"proxyCredentials"`
	Note             string          `json:"note"`
	CreatedAt        time.Time       `json:"createdAt"`
}

type createOrderRequest struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
	Note      string `json:"note"`
}

func (h *OrdersHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn cần đăng nhập để mua proxy")
		return
	}

	var req createOrderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Dữ liệu đặt đơn không hợp lệ")
		return
	}
	req.ProductID = strings.TrimSpace(req.ProductID)
	req.Note = strings.TrimSpace(req.Note)
	if req.ProductID == "" {
		writeError(w, http.StatusBadRequest, "Thiếu mã sản phẩm cần mua")
		return
	}
	if req.Quantity < 1 || req.Quantity > 50 {
		writeError(w, http.StatusBadRequest, "Số lượng mỗi đơn phải từ 1 đến 50")
		return
	}

	product, found, err := h.hp.FindProductByID(r.Context(), req.ProductID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Không thể xác minh thông tin gói proxy từ HomeProxy")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Không tìm thấy gói proxy hoặc gói đã ngừng bán")
		return
	}
	if !strings.EqualFold(product.Status, "active") {
		writeError(w, http.StatusBadRequest, "Gói proxy này hiện đang tạm ngưng")
		return
	}

	totalAmount := product.Price * int64(req.Quantity)
	orderCode := generateCode("ORD")
	txCode := generateCode("TXP")

	var balanceBefore int64
	var balanceAfter int64

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể mở giao dịch thanh toán")
		return
	}
	defer tx.Rollback(r.Context())

	if h.cfg.WalletMode == "homeproxy" {
		acct, acctErr := h.hp.GetAccount(r.Context(), true)
		if acctErr != nil {
			writeError(w, http.StatusBadGateway, "Không thể kiểm tra số dư ví HomeProxy: "+acctErr.Error())
			return
		}
		balanceBefore = acct.Balance
		if balanceBefore < totalAmount {
			writeJSON(w, http.StatusPaymentRequired, map[string]any{
				"error":          "Số dư ví HomeProxy không đủ để thanh toán đơn hàng này",
				"balance":        balanceBefore,
				"requiredAmount": totalAmount,
				"shortfall":      totalAmount - balanceBefore,
			})
			return
		}
		balanceAfter = balanceBefore
	} else {
		err = tx.QueryRow(r.Context(), `
			SELECT balance FROM users WHERE id = $1::uuid FOR UPDATE
		`, claims.UserID).Scan(&balanceBefore)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "Tài khoản không tồn tại")
				return
			}
			writeError(w, http.StatusInternalServerError, "Lỗi kiểm tra số dư ví")
			return
		}

		if balanceBefore < totalAmount {
			writeJSON(w, http.StatusPaymentRequired, map[string]any{
				"error":          "Số dư ví không đủ để thanh toán đơn hàng này",
				"balance":        balanceBefore,
				"requiredAmount": totalAmount,
				"shortfall":      totalAmount - balanceBefore,
			})
			return
		}

		balanceAfter = balanceBefore - totalAmount
		if _, err := tx.Exec(r.Context(), `
			UPDATE users SET balance = $1, updated_at = NOW() WHERE id = $2::uuid
		`, balanceAfter, claims.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "Không thể cập nhật số dư ví")
			return
		}
	}

	fulfillment, fulfillErr := h.hp.FulfillOrder(r.Context(), homeproxy.OrderRequest{
		OrderCode:    orderCode,
		Product:      product,
		Quantity:     req.Quantity,
		Note:         req.Note,
		CustomerID:   claims.UserID,
		CustomerMail: claims.Email,
	})
	if fulfillErr != nil {
		writeError(w, http.StatusBadGateway, "Đặt hàng sang HomeProxy thất bại: "+fulfillErr.Error())
		return
	}

	if h.cfg.WalletMode == "homeproxy" && fulfillment.Mode == "live" {
		if refreshed, err := h.hp.GetAccount(r.Context(), true); err == nil && refreshed != nil {
			balanceAfter = refreshed.Balance
		}
	}

	credsJSON, _ := json.Marshal(fulfillment.ProxyCredentials)
	noteCombined := req.Note
	if noteCombined == "" {
		noteCombined = fulfillment.Note
	} else if fulfillment.Note != "" {
		noteCombined = noteCombined + " — " + fulfillment.Note
	}

	var order OrderDTO
	err = tx.QueryRow(r.Context(), `
		INSERT INTO orders (
			order_code, user_id, product_id, product_name, category_type, category_name,
			provider, unit, period, quantity, unit_price, cost_price, total_amount,
			status, fulfillment_mode, proxy_credentials, upstream_response, note
		)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::jsonb, $17::jsonb, $18)
		RETURNING id::text, order_code, product_id, product_name, category_type, category_name,
			provider, unit, period, quantity, unit_price, total_amount,
			status, fulfillment_mode, proxy_credentials, note, created_at
	`,
		orderCode, claims.UserID, product.ID, product.Name, product.CategoryType, product.CategoryName,
		product.Provider, product.Unit, product.Period, req.Quantity, product.Price, product.CostPrice, totalAmount,
		fulfillment.Status, fulfillment.Mode, string(credsJSON), string(fulfillment.UpstreamResponse), noteCombined,
	).Scan(
		&order.ID, &order.OrderCode, &order.ProductID, &order.ProductName, &order.CategoryType, &order.CategoryName,
		&order.Provider, &order.Unit, &order.Period, &order.Quantity, &order.UnitPrice, &order.TotalAmount,
		&order.Status, &order.FulfillmentMode, &order.ProxyCredentials, &order.Note, &order.CreatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể lưu đơn hàng vào cơ sở dữ liệu")
		return
	}

	desc := "Mua " + product.Name + " (" + orderCode + ")"
	txAmount := -totalAmount
	txStatus := "completed"
	if h.cfg.WalletMode == "homeproxy" && fulfillment.Mode == "sandbox" {
		txAmount = 0
		txStatus = "pending_upstream"
		desc = "[Sandbox] " + desc + " — chưa trừ tiền thật trên HomeProxy"
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO wallet_transactions (tx_code, user_id, type, amount, balance_before, balance_after, status, description, ref_id)
		VALUES ($1, $2::uuid, 'purchase', $3, $4, $5, $6, $7, $8)
	`, txCode, claims.UserID, txAmount, balanceBefore, balanceAfter, txStatus, desc, orderCode); err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể ghi nhận biến động số dư")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "Không thể hoàn tất giao dịch đặt đơn")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"order":   order,
		"balance": balanceAfter,
	})
}

func (h *OrdersHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Bạn chưa đăng nhập")
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, order_code, product_id, product_name, category_type, category_name,
			provider, unit, period, quantity, unit_price, total_amount,
			status, fulfillment_mode, proxy_credentials, note, created_at
		FROM orders
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 100
	`, claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Không tải được danh sách đơn hàng")
		return
	}
	defer rows.Close()

	orders := make([]OrderDTO, 0)
	for rows.Next() {
		var o OrderDTO
		if err := rows.Scan(
			&o.ID, &o.OrderCode, &o.ProductID, &o.ProductName, &o.CategoryType, &o.CategoryName,
			&o.Provider, &o.Unit, &o.Period, &o.Quantity, &o.UnitPrice, &o.TotalAmount,
			&o.Status, &o.FulfillmentMode, &o.ProxyCredentials, &o.Note, &o.CreatedAt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "Lỗi đọc dữ liệu đơn hàng")
			return
		}
		orders = append(orders, o)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"orders": orders,
	})
}
