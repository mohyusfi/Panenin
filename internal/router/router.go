package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

type Dependencies struct {
	JWTManager    *jwt.Manager
	HealthHandler *handler.HealthHandler
	AuthHandler   *handler.AuthHandler
}

// New builds the Chi router with global middleware, JSON error handlers, and API routes.
func New(deps Dependencies) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(middleware.Recoverer)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusNotFound, "Endpoint tidak ditemukan")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusMethodNotAllowed, "Metode HTTP tidak diizinkan")
	})

	r.Get("/health", deps.HealthHandler.Check)

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Route("/auth", func(auth chi.Router) {
			auth.Post("/register", deps.AuthHandler.Register)
			auth.Post("/login", deps.AuthHandler.Login)
			auth.Post("/refresh", deps.AuthHandler.Refresh)

			auth.Group(func(protected chi.Router) {
				protected.Use(middleware.Authenticate(deps.JWTManager))
				protected.Post("/logout", deps.AuthHandler.Logout)
			})
		})
	})

	return r
}
