package storage

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
)

const publicUploadPrefix = "/uploads/"

// ImageStorage defines operations for storing, deleting, and resolving local product images.
type ImageStorage interface {
	SaveProductImage(r io.Reader) (publicPath string, err error)
	DeleteByPublicPath(publicPath string) error
	ResolvePath(filename string) (absPath string, err error)
}

type LocalStorage struct {
	dir     string
	maxSize int64
}

func NewLocalStorage(dir string, maxSize int64) (*LocalStorage, error) {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		cleaned = "uploads"
	}
	absDir, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, fmt.Errorf("gagal menentukan path direktori upload: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("gagal membuat direktori upload: %w", err)
	}
	return &LocalStorage{
		dir:     absDir,
		maxSize: maxSize,
	}, nil
}

func (s *LocalStorage) SaveProductImage(r io.Reader) (string, error) {
	if r == nil {
		return "", apperror.Unprocessable("Validasi input gagal", map[string]string{
			"image": "file gambar wajib diisi",
		})
	}

	data, err := io.ReadAll(io.LimitReader(r, s.maxSize+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return "", apperror.BadRequest(fmt.Sprintf("Ukuran gambar maksimal %d MB", s.maxSize/(1024*1024)))
		}
		return "", apperror.Internal("Gagal membaca file gambar", err)
	}

	if len(data) == 0 {
		return "", apperror.Unprocessable("Validasi input gagal", map[string]string{
			"image": "file gambar tidak boleh kosong",
		})
	}
	if int64(len(data)) > s.maxSize {
		return "", apperror.BadRequest(fmt.Sprintf("Ukuran gambar maksimal %d MB", s.maxSize/(1024*1024)))
	}

	sniffLen := len(data)
	if sniffLen > 512 {
		sniffLen = 512
	}
	mimeType := http.DetectContentType(data[:sniffLen])
	ext, ok := mimeToExt(mimeType)
	if !ok {
		return "", apperror.Unprocessable("Validasi input gagal", map[string]string{
			"image": "format gambar harus JPEG, PNG, atau WebP",
		})
	}

	id, err := newUUIDv4()
	if err != nil {
		return "", apperror.Internal("Gagal membuat nama file gambar", err)
	}

	filename := id + ext
	destPath := filepath.Join(s.dir, filename)
	if err := os.WriteFile(destPath, data, 0o644); err != nil {
		return "", apperror.Internal("Gagal menyimpan file gambar", err)
	}

	return publicUploadPrefix + filename, nil
}

func (s *LocalStorage) DeleteByPublicPath(publicPath string) error {
	trimmed := strings.TrimSpace(publicPath)
	if trimmed == "" {
		return nil
	}
	if !strings.HasPrefix(trimmed, publicUploadPrefix) {
		return nil
	}

	filename := strings.TrimPrefix(trimmed, publicUploadPrefix)
	absPath, err := s.ResolvePath(filename)
	if err != nil {
		return nil
	}

	if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("gagal menghapus file lama: %w", err)
	}
	return nil
}

func (s *LocalStorage) ResolvePath(filename string) (string, error) {
	if filename == "" || strings.HasPrefix(filename, ".") {
		return "", apperror.NotFound("File gambar tidak ditemukan")
	}
	if strings.ContainsAny(filename, "/\\") || strings.Contains(filename, "..") {
		return "", apperror.NotFound("File gambar tidak ditemukan")
	}
	if filepath.Base(filename) != filename {
		return "", apperror.NotFound("File gambar tidak ditemukan")
	}

	candidate := filepath.Join(s.dir, filename)
	absCandidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", apperror.NotFound("File gambar tidak ditemukan")
	}

	rel, err := filepath.Rel(s.dir, absCandidate)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", apperror.NotFound("File gambar tidak ditemukan")
	}

	return absCandidate, nil
}

func mimeToExt(mimeType string) (string, bool) {
	switch mimeType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
