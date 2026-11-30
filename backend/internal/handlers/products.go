package handlers

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"homeproxy-reseller/internal/homeproxy"
)

type ProductsHandler struct {
	hp *homeproxy.Client
}

func NewProductsHandler(hp *homeproxy.Client) *ProductsHandler {
	return &ProductsHandler{hp: hp}
}

func (h *ProductsHandler) List(w http.ResponseWriter, r *http.Request) {
	typeFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	forceRefresh := r.URL.Query().Get("refresh") == "1"

	products, syncedAt, err := h.hp.GetProducts(r.Context(), forceRefresh)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Không thể đồng bộ danh sách gói proxy từ HomeProxy: "+err.Error())
		return
	}

	staticCount := 0
	rotateCount := 0
	providerSet := make(map[string]struct{})
	filtered := make([]homeproxy.Product, 0, len(products))

	for _, p := range products {
		if p.CategoryType == 1 {
			staticCount++
		} else if p.CategoryType == 2 {
			rotateCount++
		}
		if p.Provider != "" {
			providerSet[p.Provider] = struct{}{}
		}
		switch typeFilter {
		case "static", "1":
			if p.CategoryType != 1 {
				continue
			}
		case "rotate", "2":
			if p.CategoryType != 2 {
				continue
			}
		}
		filtered = append(filtered, p)
	}

	providers := make([]string, 0, len(providerSet))
	for k := range providerSet {
		providers = append(providers, k)
	}
	sort.Strings(providers)

	writeJSON(w, http.StatusOK, map[string]any{
		"products": filtered,
		"summary": map[string]any{
			"total":         len(products),
			"staticCount":   staticCount,
			"rotateCount":   rotateCount,
			"providers":     providers,
			"syncedAt":      syncedAt.Format(time.RFC3339),
			"markupPercent": h.hp.MarkupPercent(),
			"orderMode":     h.hp.OrderMode(),
		},
	})
}
