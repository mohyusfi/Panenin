package response

import (
	"encoding/json"
	"net/http"
)

// PaginationMeta matches the PaginationMeta schema in docs/openapi.yaml.
type PaginationMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

type successEnvelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    any             `json:"data,omitempty"`
	Meta    *PaginationMeta `json:"meta,omitempty"`
}

type errorEnvelope struct {
	Success bool              `json:"success"`
	Message string            `json:"message"`
	Errors  map[string]string `json:"errors,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// Success sends a standard JSON envelope with data.
func Success(w http.ResponseWriter, status int, message string, data any) {
	writeJSON(w, status, successEnvelope{
		Success: true,
		Message: message,
		Data:    data,
	})
}

// SuccessWithMeta sends a standard JSON envelope with paginated data and meta.
func SuccessWithMeta(w http.ResponseWriter, status int, message string, data any, meta PaginationMeta) {
	writeJSON(w, status, successEnvelope{
		Success: true,
		Message: message,
		Data:    data,
		Meta:    &meta,
	})
}

// Message sends a standard JSON envelope without a data payload.
func Message(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, successEnvelope{
		Success: true,
		Message: message,
	})
}

// Error sends a standard JSON error envelope without field errors.
func Error(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorEnvelope{
		Success: false,
		Message: message,
	})
}

// ValidationError sends a 422 Unprocessable Entity response with field-level errors.
func ValidationError(w http.ResponseWriter, message string, fieldErrors map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, errorEnvelope{
		Success: false,
		Message: message,
		Errors:  fieldErrors,
	})
}
