package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

type Dependencies struct {
	JWTManager      *jwt.Manager
	HealthHandler   *handler.HealthHandler
	AuthHandler     *handler.AuthHandler
	ProductHandler  *handler.ProductHandler
	MediaHandler    *handler.MediaHandler
	CartHandler     *handler.CartHandler
	CheckoutHandler *handler.CheckoutHandler
	OrderHandler    *handler.OrderHandler
	AdminHandler    *handler.AdminHandler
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

	if deps.MediaHandler != nil {
		r.Get("/uploads/{filename}", deps.MediaHandler.ServeUpload)
	}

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

		if deps.ProductHandler != nil {
			v1.Route("/products", func(products chi.Router) {
				products.Get("/", deps.ProductHandler.ListPublic)
				products.Get("/{id}", deps.ProductHandler.GetPublicByID)

				products.Group(func(seller chi.Router) {
					seller.Use(middleware.Authenticate(deps.JWTManager))
					seller.Use(middleware.RequireRoles(model.RoleSeller))

					seller.Post("/", deps.ProductHandler.Create)
					seller.Put("/{id}", deps.ProductHandler.Update)
					seller.Delete("/{id}", deps.ProductHandler.Delete)
					seller.Patch("/{id}/status", deps.ProductHandler.UpdateStatus)
					seller.Post("/{id}/image", deps.ProductHandler.UploadImage)
				})
			})
		}

		if deps.ProductHandler != nil || deps.OrderHandler != nil {
			v1.Route("/seller", func(seller chi.Router) {
				seller.Use(middleware.Authenticate(deps.JWTManager))
				seller.Use(middleware.RequireRoles(model.RoleSeller))

				if deps.ProductHandler != nil {
					seller.Get("/products", deps.ProductHandler.ListSeller)
				}
				if deps.OrderHandler != nil {
					seller.Route("/orders", func(orders chi.Router) {
						orders.Get("/", deps.OrderHandler.ListSeller)
						orders.Get("/{id}", deps.OrderHandler.GetSellerByID)
						orders.Patch("/{id}/confirm", deps.OrderHandler.ConfirmSellerOrder)
						orders.Patch("/{id}/reject", deps.OrderHandler.RejectSellerOrder)
					})
				}
			})
		}

		if deps.CartHandler != nil {
			v1.Route("/cart", func(cart chi.Router) {
				cart.Use(middleware.Authenticate(deps.JWTManager))
				cart.Use(middleware.RequireRoles(model.RoleBuyer))

				cart.Get("/", deps.CartHandler.GetCart)
				cart.Post("/items", deps.CartHandler.AddItem)
				cart.Patch("/items/{id}", deps.CartHandler.UpdateItem)
				cart.Delete("/items/{id}", deps.CartHandler.DeleteItem)
			})
		}

		if deps.CheckoutHandler != nil {
			v1.Group(func(buyer chi.Router) {
				buyer.Use(middleware.Authenticate(deps.JWTManager))
				buyer.Use(middleware.RequireRoles(model.RoleBuyer))

				buyer.Post("/checkout", deps.CheckoutHandler.Checkout)
			})
		}

		if deps.OrderHandler != nil {
			v1.Route("/orders", func(orders chi.Router) {
				orders.Use(middleware.Authenticate(deps.JWTManager))
				orders.Use(middleware.RequireRoles(model.RoleBuyer))

				orders.Get("/", deps.OrderHandler.ListBuyer)
				orders.Get("/{id}", deps.OrderHandler.GetBuyerByID)
				orders.Patch("/{id}/cancel", deps.OrderHandler.CancelBuyerOrder)
				orders.Patch("/{id}/complete", deps.OrderHandler.CompleteBuyerOrder)
			})
		}

		if deps.AdminHandler != nil {
			v1.Route("/admin", func(admin chi.Router) {
				admin.Use(middleware.Authenticate(deps.JWTManager))
				admin.Use(middleware.RequireRoles(model.RoleAdmin))

				admin.Get("/products", deps.AdminHandler.ListProducts)
				admin.Patch("/products/{id}/status", deps.AdminHandler.UpdateProductStatus)
				admin.Get("/users", deps.AdminHandler.ListUsers)
				admin.Get("/orders", deps.AdminHandler.ListOrders)
			})
		}
	})

	return r
}
