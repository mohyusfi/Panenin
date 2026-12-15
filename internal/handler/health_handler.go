package handler

import (
	"context"
	"net/http"

	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

// DBPinger checks whether the database connection is healthy.
type DBPinger func(ctx context.Context) error

type HealthHandler struct {
	ping DBPinger
}

func NewHealthHandler(ping DBPinger) *HealthHandler {
	return &HealthHandler{ping: ping}
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	if err := h.ping(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "Koneksi database gagal")
		return
	}

	response.Success(w, http.StatusOK, "Server berjalan normal", map[string]string{
		"status":   "ok",
		"database": "connected",
	})
}
