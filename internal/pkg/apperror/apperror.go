package apperror

import (
	"errors"
	"net/http"
)

// AppError represents a domain/application error mapped to an HTTP status code.
type AppError struct {
	Status      int
	Message     string
	FieldErrors map[string]string
	Err         error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func BadRequest(message string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Message: message}
}

func Unauthorized(message string) *AppError {
	return &AppError{Status: http.StatusUnauthorized, Message: message}
}

func Forbidden(message string) *AppError {
	return &AppError{Status: http.StatusForbidden, Message: message}
}

func NotFound(message string) *AppError {
	return &AppError{Status: http.StatusNotFound, Message: message}
}

func Conflict(message string) *AppError {
	return &AppError{Status: http.StatusConflict, Message: message}
}

func Unprocessable(message string, fieldErrors map[string]string) *AppError {
	return &AppError{
		Status:      http.StatusUnprocessableEntity,
		Message:     message,
		FieldErrors: fieldErrors,
	}
}

func Internal(message string, err error) *AppError {
	return &AppError{Status: http.StatusInternalServerError, Message: message, Err: err}
}

// HTTPStatusAndMessage extracts the HTTP status and client-safe message from an error.
func HTTPStatusAndMessage(err error) (int, string) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Status, appErr.Message
	}
	return http.StatusInternalServerError, "Terjadi kesalahan internal pada server"
}
