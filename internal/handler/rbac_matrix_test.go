package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/storage"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/router"
)

func TestFullRouter_RBACMatrix(t *testing.T) {
	jwtMgr := jwt.NewManager("super-secret-jwt-key-for-testing-1234", "panenin-test", 15*time.Minute, 24*time.Hour)
	val := validator.New()
	localStorage, err := storage.NewLocalStorage(t.TempDir(), 2<<20)
	if err != nil {
		t.Fatalf("NewLocalStorage: %v", err)
	}

	r := router.New(router.Dependencies{
		JWTManager:      jwtMgr,
		HealthHandler:   handler.NewHealthHandler(func(context.Context) error { return nil }),
		AuthHandler: handler.NewAuthHandler(&stubAuthService{}, val),
		ProductHandler: handler.NewProductHandler(&stubProductService{
			getPublicFn: func(_ context.Context, id uint64) (*model.Product, error) {
				return &model.Product{ID: id, Name: "Tomat", Status: model.ProductStatusActive}, nil
			},
		}, val, 2<<20),
		MediaHandler:    handler.NewMediaHandler(localStorage),
		CartHandler:     handler.NewCartHandler(&stubCartService{}, val),
		CheckoutHandler: handler.NewCheckoutHandler(&stubCheckoutService{}, val),
		OrderHandler:    handler.NewOrderHandler(&stubOrderService{}),
		AdminHandler:    handler.NewAdminHandler(&stubAdminService{}, val),
	})

	buyerToken, _ := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
	sellerToken, _ := jwtMgr.GenerateAccessToken(12, model.RoleSeller)
	adminToken, _ := jwtMgr.GenerateAccessToken(1, model.RoleAdmin)

	type matrixCase struct {
		method       string
		path         string
		body         string
		expectPublic int // 0 means allowed (not 401/403)
		expectBuyer  int
		expectSeller int
		expectAdmin  int
	}

	cases := []matrixCase{
		// Public endpoints
		{http.MethodGet, "/health", "", http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK},
		{http.MethodGet, "/api/v1/products", "", http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK},
		{http.MethodGet, "/api/v1/products/1", "", http.StatusOK, http.StatusOK, http.StatusOK, http.StatusOK},

		// Auth logout (any authenticated user)
		{http.MethodPost, "/api/v1/auth/logout", `{"refresh_token":"tok"}`, http.StatusUnauthorized, http.StatusOK, http.StatusOK, http.StatusOK},

		// Seller product management (admin must NOT edit/delete products)
		{http.MethodGet, "/api/v1/seller/products", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodPost, "/api/v1/products", `{"name":"Tomat","description":"Segar","category":"sayur","price":10000,"stock":5,"unit":"kg","location":"Bandung"}`, http.StatusUnauthorized, http.StatusForbidden, http.StatusCreated, http.StatusForbidden},
		{http.MethodPut, "/api/v1/products/1", `{"name":"Tomat","description":"Segar","category":"sayur","price":10000,"stock":5,"unit":"kg","location":"Bandung"}`, http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodDelete, "/api/v1/products/1", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/products/1/status", `{"status":"inactive"}`, http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},

		// Buyer cart & checkout (admin & seller must NOT transact)
		{http.MethodGet, "/api/v1/cart", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodPost, "/api/v1/cart/items", `{"product_id":1,"quantity":2}`, http.StatusUnauthorized, http.StatusCreated, http.StatusForbidden, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/cart/items/1", `{"quantity":3}`, http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodDelete, "/api/v1/cart/items/1", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodPost, "/api/v1/checkout", `{"shipping_address":"Jl. Dago No. 88, Bandung"}`, http.StatusUnauthorized, http.StatusCreated, http.StatusForbidden, http.StatusForbidden},

		// Buyer orders
		{http.MethodGet, "/api/v1/orders", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodGet, "/api/v1/orders/1", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/orders/1/cancel", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/orders/1/complete", "", http.StatusUnauthorized, http.StatusOK, http.StatusForbidden, http.StatusForbidden},

		// Seller orders
		{http.MethodGet, "/api/v1/seller/orders", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodGet, "/api/v1/seller/orders/1", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/seller/orders/1/confirm", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},
		{http.MethodPatch, "/api/v1/seller/orders/1/reject", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusOK, http.StatusForbidden},

		// Admin read & moderation
		{http.MethodGet, "/api/v1/admin/products", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusForbidden, http.StatusOK},
		{http.MethodPatch, "/api/v1/admin/products/1/status", `{"status":"suspended"}`, http.StatusUnauthorized, http.StatusForbidden, http.StatusForbidden, http.StatusOK},
		{http.MethodGet, "/api/v1/admin/users", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusForbidden, http.StatusOK},
		{http.MethodGet, "/api/v1/admin/orders", "", http.StatusUnauthorized, http.StatusForbidden, http.StatusForbidden, http.StatusOK},
	}

	callers := []struct {
		name  string
		token string
		want  func(matrixCase) int
	}{
		{"public", "", func(c matrixCase) int { return c.expectPublic }},
		{"buyer", buyerToken, func(c matrixCase) int { return c.expectBuyer }},
		{"seller", sellerToken, func(c matrixCase) int { return c.expectSeller }},
		{"admin", adminToken, func(c matrixCase) int { return c.expectAdmin }},
	}

	for _, tc := range cases {
		for _, caller := range callers {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if caller.token != "" {
				req.Header.Set("Authorization", "Bearer "+caller.token)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			want := caller.want(tc)
			if rec.Code != want {
				t.Fatalf("[%s] %s %s: expected %d, got %d (body=%s)", caller.name, tc.method, tc.path, want, rec.Code, rec.Body.String())
			}
		}
	}
}
