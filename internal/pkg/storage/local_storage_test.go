package storage

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
)

// Minimal valid 1x1 PNG header + bytes recognized by http.DetectContentType.
var validPNGSample = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
}

var validJPEGSample = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46, 0x00, 0x01}

var validWebPSample = []byte{
	'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00,
	'W', 'E', 'B', 'P', 'V', 'P', '8', ' ',
}

func TestLocalStorage_SaveProductImage_ValidFormats(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalStorage(dir, 2*1024*1024)
	if err != nil {
		t.Fatalf("NewLocalStorage error: %v", err)
	}

	cases := []struct {
		name    string
		payload []byte
		wantExt string
	}{
		{name: "png", payload: validPNGSample, wantExt: ".png"},
		{name: "jpeg", payload: validJPEGSample, wantExt: ".jpg"},
		{name: "webp", payload: validWebPSample, wantExt: ".webp"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pubPath, err := st.SaveProductImage(bytes.NewReader(tc.payload))
			if err != nil {
				t.Fatalf("SaveProductImage unexpected error: %v", err)
			}
			if !strings.HasPrefix(pubPath, "/uploads/") || !strings.HasSuffix(pubPath, tc.wantExt) {
				t.Fatalf("unexpected publicPath: %s", pubPath)
			}

			filename := strings.TrimPrefix(pubPath, "/uploads/")
			absPath, err := st.ResolvePath(filename)
			if err != nil {
				t.Fatalf("ResolvePath error: %v", err)
			}
			saved, err := os.ReadFile(absPath)
			if err != nil {
				t.Fatalf("ReadFile error: %v", err)
			}
			if !bytes.Equal(saved, tc.payload) {
				t.Fatalf("saved bytes mismatch")
			}

			if err := st.DeleteByPublicPath(pubPath); err != nil {
				t.Fatalf("DeleteByPublicPath error: %v", err)
			}
			if _, err := os.Stat(absPath); !os.IsNotExist(err) {
				t.Fatalf("expected file to be deleted, stat err=%v", err)
			}
		})
	}
}

func TestLocalStorage_SaveProductImage_RejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalStorage(dir, 64)
	if err != nil {
		t.Fatalf("NewLocalStorage error: %v", err)
	}

	t.Run("empty", func(t *testing.T) {
		_, err := st.SaveProductImage(bytes.NewReader(nil))
		status, _ := apperror.HTTPStatusAndMessage(err)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d (%v)", status, err)
		}
	})

	t.Run("spoofed_text", func(t *testing.T) {
		_, err := st.SaveProductImage(strings.NewReader("<html>not an image</html>"))
		status, _ := apperror.HTTPStatusAndMessage(err)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d (%v)", status, err)
		}
	})

	t.Run("too_large", func(t *testing.T) {
		oversized := append(append([]byte{}, validPNGSample...), make([]byte, 100)...)
		_, err := st.SaveProductImage(bytes.NewReader(oversized))
		status, _ := apperror.HTTPStatusAndMessage(err)
		if status != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%v)", status, err)
		}
	})
}

func TestLocalStorage_ResolvePath_BlocksTraversal(t *testing.T) {
	dir := t.TempDir()
	st, err := NewLocalStorage(dir, 1024)
	if err != nil {
		t.Fatalf("NewLocalStorage error: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, ".gitkeep"), []byte{}, 0o644); err != nil {
		t.Fatalf("write .gitkeep: %v", err)
	}

	invalidNames := []string{
		"",
		".gitkeep",
		".env",
		"../secret.txt",
		"..\\secret.txt",
		"sub/file.jpg",
		"..",
		".",
	}

	for _, name := range invalidNames {
		if _, err := st.ResolvePath(name); err == nil {
			t.Fatalf("expected ResolvePath(%q) to fail", name)
		}
	}
}
