package handler

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/storage"
)

type MediaHandler struct {
	storage storage.ImageStorage
}

func NewMediaHandler(imageStorage storage.ImageStorage) *MediaHandler {
	return &MediaHandler{storage: imageStorage}
}

func (h *MediaHandler) ServeUpload(w http.ResponseWriter, r *http.Request) {
	filename := chi.URLParam(r, "filename")
	absPath, err := h.storage.ResolvePath(filename)
	if err != nil {
		response.Error(w, http.StatusNotFound, "File gambar tidak ditemukan")
		return
	}

	file, err := os.Open(absPath)
	if err != nil {
		response.Error(w, http.StatusNotFound, "File gambar tidak ditemukan")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		response.Error(w, http.StatusNotFound, "File gambar tidak ditemukan")
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
