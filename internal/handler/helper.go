package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
)

const maxJSONBodyBytes = 1 << 20 // 1 MB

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

	if fieldErrors := v.Struct(dst); fieldErrors != nil {
		response.ValidationError(w, "Validasi input gagal", fieldErrors)
		return false
	}

	return true
}

func handleServiceError(w http.ResponseWriter, err error) {
	status, message := apperror.HTTPStatusAndMessage(err)
	if status >= http.StatusInternalServerError {
		log.Printf("ERROR internal service failure: %v", err)
	}
	response.Error(w, status, message)
}
