package handlers

import (
	"net/http"

	"homeproxy-reseller/internal/homeproxy"
)

type RotateHandler struct {
	hp *homeproxy.Client
}

func NewRotateHandler(hp *homeproxy.Client) *RotateHandler {
	return &RotateHandler{hp: hp}
}

func (h *RotateHandler) Rotate(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	checkOnly := r.URL.Query().Get("checkOnly") == "true"

	res, statusCode, err := h.hp.RotateKey(r.Context(), key, checkOnly)
	if err != nil {
		if statusCode < 400 {
			statusCode = http.StatusBadRequest
		}
		writeError(w, statusCode, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, res)
}
