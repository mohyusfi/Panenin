package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

// Recoverer catches panics in HTTP handlers and responds with a standard JSON 500 envelope.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				log.Printf("PANIC %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				response.Error(w, http.StatusInternalServerError, "Terjadi kesalahan internal pada server")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
