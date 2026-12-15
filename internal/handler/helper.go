package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
)

const maxJSONBodyBytes = 1 << 20 // 1 MB

type normalizer interface {
	Normalize()
}

// decodeAndValidate parses JSON request body and runs struct validation.
func decodeAndValidate(w http.ResponseWriter, r *http.Request, v *validator.Validator, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		response.Error(w, http.StatusBadRequest, "Format request tidak valid")
		return false
	}

	// Ensure there is no unexpected trailing JSON payload.
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		response.Error(w, http.StatusBadRequest, "Format request tidak valid")
		return false
	}

	if n, ok := dst.(normalizer); ok {
		n.Normalize()
	}

	if fieldErrors := v.Struct(dst); fieldErrors != nil {
		response.ValidationError(w, "Validasi input gagal", fieldErrors)
		return false
	}

	return true
}

func handleServiceError(w http.ResponseWriter, err error) {
	var appErr *apperror.AppError
	if errors.As(err, &appErr) && len(appErr.FieldErrors) > 0 {
		response.ValidationError(w, appErr.Message, appErr.FieldErrors)
		return
	}

	status, message := apperror.HTTPStatusAndMessage(err)
	if status >= http.StatusInternalServerError {
		log.Printf("ERROR internal service failure: %v", err)
	}
	response.Error(w, status, message)
}

func parsePathUint64(r *http.Request, param string) (uint64, error) {
	raw := strings.TrimSpace(chi.URLParam(r, param))
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, apperror.BadRequest("Parameter ID tidak valid")
	}
	return id, nil
}

func parsePaginationParams(r *http.Request) (int, int, error) {
	page := 1
	limit := 10

	if rawPage := strings.TrimSpace(r.URL.Query().Get("page")); rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			return 0, 0, apperror.BadRequest("Parameter page harus berupa bilangan bulat minimal 1")
		}
		page = parsed
	}

	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 50 {
			return 0, 0, apperror.BadRequest("Parameter limit harus antara 1 sampai 50")
		}
		limit = parsed
	}

	return page, limit, nil
}
