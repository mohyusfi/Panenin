package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/router"
)

type stubCartService struct {
	getCartFn    func(ctx context.Context, buyerID uint64) (*model.CartResponse, error)
	addItemFn    func(ctx context.Context, buyerID uint64, req model.AddCartItemRequest) (*model.CartItemResponse, error)
	updateItemFn func(ctx context.Context, buyerID, itemID uint64, req model.UpdateCartItemRequest) (*model.CartItemResponse, error)
	deleteItemFn func(ctx context.Context, buyerID, itemID uint64) error
}

func (s *stubCartService) GetCart(ctx context.Context, buyerID uint64) (*model.CartResponse, error) {
	if s.getCartFn != nil {
		return s.getCartFn(ctx, buyerID)
	}
	return &model.CartResponse{Groups: []model.CartSellerGroup{}, TotalItems: 0, TotalPrice: 0}, nil
}

func (s *stubCartService) AddItem(ctx context.Context, buyerID uint64, req model.AddCartItemRequest) (*model.CartItemResponse, error) {
	if s.addItemFn != nil {
		return s.addItemFn(ctx, buyerID, req)
	}
	return &model.CartItemResponse{ID: 15, BuyerID: buyerID, ProductID: req.ProductID, Quantity: req.Quantity, Subtotal: 50000}, nil
}

func (s *stubCartService) UpdateItem(ctx context.Context, buyerID, itemID uint64, req model.UpdateCartItemRequest) (*model.CartItemResponse, error) {
	if s.updateItemFn != nil {
		return s.updateItemFn(ctx, buyerID, itemID, req)
	}
	return &model.CartItemResponse{ID: itemID, BuyerID: buyerID, Quantity: req.Quantity, Subtotal: 30000}, nil
}

func (s *stubCartService) DeleteItem(ctx context.Context, buyerID, itemID uint64) error {
	if s.deleteItemFn != nil {
		return s.deleteItemFn(ctx, buyerID, itemID)
	}
	return nil
}

type stubCheckoutService struct {
	checkoutFn func(ctx context.Context, buyerID uint64, req model.CheckoutRequest) ([]model.Order, error)
}

func (s *stubCheckoutService) Checkout(ctx context.Context, buyerID uint64, req model.CheckoutRequest) ([]model.Order, error) {
	if s.checkoutFn != nil {
		return s.checkoutFn(ctx, buyerID, req)
	}
	return []model.Order{{
		ID:        501,
		OrderCode: "PN-20261215-ABCDEF",
		BuyerID:   buyerID,
		SellerID:  12,
		Status:    model.OrderStatusPending,
		Items:     []model.OrderItem{},
	}}, nil
}

func setupCartCheckoutRouter(t *testing.T, cartSvc *stubCartService, checkoutSvc *stubCheckoutService) (http.Handler, *jwt.Manager) {
	t.Helper()
	jwtMgr := jwt.NewManager("super-secret-jwt-key-for-testing-1234", "panenin-test", 15*time.Minute, 24*time.Hour)
	val := validator.New()
	r := router.New(router.Dependencies{
		JWTManager:      jwtMgr,
		HealthHandler:   handler.NewHealthHandler(func(context.Context) error { return nil }),
		AuthHandler:     handler.NewAuthHandler(&stubAuthService{}, val),
		CartHandler:     handler.NewCartHandler(cartSvc, val),
		CheckoutHandler: handler.NewCheckoutHandler(checkoutSvc, val),
	})
	return r, jwtMgr
}

func TestCartAndCheckoutHandler_RBAC(t *testing.T) {
	r, jwtMgr := setupCartCheckoutRouter(t, &stubCartService{}, &stubCheckoutService{})

	sellerToken, err := jwtMgr.GenerateAccessToken(2, model.RoleSeller)
	if err != nil {
		t.Fatalf("GenerateAccessToken seller: %v", err)
	}
	adminToken, err := jwtMgr.GenerateAccessToken(3, model.RoleAdmin)
	if err != nil {
		t.Fatalf("GenerateAccessToken admin: %v", err)
	}

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/cart", ""},
		{http.MethodPost, "/api/v1/cart/items", `{"product_id":1,"quantity":1}`},
		{http.MethodPatch, "/api/v1/cart/items/1", `{"quantity":2}`},
		{http.MethodDelete, "/api/v1/cart/items/1", ""},
		{http.MethodPost, "/api/v1/checkout", `{"shipping_address":"Jl. Dago No. 88"}`},
	}

	for _, ep := range endpoints {
		// Unauthenticated -> 401
		req := httptest.NewRequest(ep.method, ep.path, bytes.NewBufferString(ep.body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: expected 401, got %d", ep.method, ep.path, rec.Code)
		}

		// Seller & Admin -> 403
		for _, tok := range []string{sellerToken, adminToken} {
			req = httptest.NewRequest(ep.method, ep.path, bytes.NewBufferString(ep.body))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s non-buyer role: expected 403, got %d", ep.method, ep.path, rec.Code)
			}
		}
	}
}

func TestCartAndCheckoutHandler_SuccessAndValidation(t *testing.T) {
	r, jwtMgr := setupCartCheckoutRouter(t, &stubCartService{}, &stubCheckoutService{})
	buyerToken, err := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
	if err != nil {
		t.Fatalf("GenerateAccessToken buyer: %v", err)
	}

	// GET /api/v1/cart -> 200
	req := httptest.NewRequest(http.MethodGet, "/api/v1/cart", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /cart expected 200, got %d", rec.Code)
	}

	// POST /api/v1/cart/items validation error -> 422
	req = httptest.NewRequest(http.MethodPost, "/api/v1/cart/items", bytes.NewBufferString(`{"product_id":1,"quantity":0}`))
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST /cart/items invalid qty expected 422, got %d", rec.Code)
	}

	// POST /api/v1/cart/items success -> 201
	req = httptest.NewRequest(http.MethodPost, "/api/v1/cart/items", bytes.NewBufferString(`{"product_id":101,"quantity":2}`))
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /cart/items expected 201, got %d", rec.Code)
	}

	// PATCH /api/v1/cart/items/15 -> 200
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/cart/items/15", bytes.NewBufferString(`{"quantity":3}`))
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /cart/items/15 expected 200, got %d", rec.Code)
	}

	// DELETE /api/v1/cart/items/15 -> 200
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/cart/items/15", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /cart/items/15 expected 200, got %d", rec.Code)
	}

	// POST /api/v1/checkout validation error -> 422
	req = httptest.NewRequest(http.MethodPost, "/api/v1/checkout", bytes.NewBufferString(`{"shipping_address":"abc"}`))
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST /checkout short address expected 422, got %d", rec.Code)
	}

	// POST /api/v1/checkout success -> 201 with data array
	req = httptest.NewRequest(http.MethodPost, "/api/v1/checkout", bytes.NewBufferString(`{"shipping_address":"Jl. Dago Atas No. 88, Bandung"}`))
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /checkout expected 201, got %d", rec.Code)
	}

	var payload struct {
		Success bool          `json:"success"`
		Data    []model.Order `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode checkout response: %v", err)
	}
	if !payload.Success || len(payload.Data) != 1 || payload.Data[0].OrderCode != "PN-20261215-ABCDEF" {
		t.Fatalf("unexpected checkout payload: %+v", payload)
	}
}
