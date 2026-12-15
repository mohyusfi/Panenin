package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/router"
)

type stubOrderService struct {
	listBuyerFn  func(ctx context.Context, buyerID uint64, filter model.OrderFilter) (*model.OrderListResult, error)
	getBuyerFn   func(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)
	cancelFn     func(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)
	completeFn   func(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)
	listSellerFn func(ctx context.Context, sellerID uint64, filter model.OrderFilter) (*model.OrderListResult, error)
	getSellerFn  func(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
	confirmFn    func(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
	rejectFn     func(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
}

func (s *stubOrderService) ListBuyerOrders(ctx context.Context, buyerID uint64, filter model.OrderFilter) (*model.OrderListResult, error) {
	if s.listBuyerFn != nil {
		return s.listBuyerFn(ctx, buyerID, filter)
	}
	return &model.OrderListResult{
		Items: []model.Order{{ID: 501, OrderCode: "PN-20261215-ABCDEF", BuyerID: buyerID, SellerID: 12, Status: model.OrderStatusPending, Items: []model.OrderItem{}}},
		Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
	}, nil
}

func (s *stubOrderService) GetBuyerOrderByID(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	if s.getBuyerFn != nil {
		return s.getBuyerFn(ctx, buyerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: buyerID, SellerID: 12, Status: model.OrderStatusPending, Items: []model.OrderItem{}}, nil
}

func (s *stubOrderService) CancelBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	if s.cancelFn != nil {
		return s.cancelFn(ctx, buyerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: buyerID, SellerID: 12, Status: model.OrderStatusCancelled, Items: []model.OrderItem{}}, nil
}

func (s *stubOrderService) CompleteBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	if s.completeFn != nil {
		return s.completeFn(ctx, buyerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: buyerID, SellerID: 12, Status: model.OrderStatusCompleted, Items: []model.OrderItem{}}, nil
}

func (s *stubOrderService) ListSellerOrders(ctx context.Context, sellerID uint64, filter model.OrderFilter) (*model.OrderListResult, error) {
	if s.listSellerFn != nil {
		return s.listSellerFn(ctx, sellerID, filter)
	}
	return &model.OrderListResult{
		Items: []model.Order{{ID: 501, OrderCode: "PN-20261215-ABCDEF", BuyerID: 25, SellerID: sellerID, Status: model.OrderStatusPending, Items: []model.OrderItem{}}},
		Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
	}, nil
}

func (s *stubOrderService) GetSellerOrderByID(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	if s.getSellerFn != nil {
		return s.getSellerFn(ctx, sellerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: 25, SellerID: sellerID, Status: model.OrderStatusPending, Items: []model.OrderItem{}}, nil
}

func (s *stubOrderService) ConfirmSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	if s.confirmFn != nil {
		return s.confirmFn(ctx, sellerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: 25, SellerID: sellerID, Status: model.OrderStatusConfirmed, Items: []model.OrderItem{}}, nil
}

func (s *stubOrderService) RejectSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	if s.rejectFn != nil {
		return s.rejectFn(ctx, sellerID, orderID)
	}
	return &model.Order{ID: orderID, BuyerID: 25, SellerID: sellerID, Status: model.OrderStatusRejected, Items: []model.OrderItem{}}, nil
}

func setupOrderRouter(t *testing.T, orderSvc *stubOrderService) (http.Handler, *jwt.Manager) {
	t.Helper()
	jwtMgr := jwt.NewManager("super-secret-jwt-key-for-testing-1234", "panenin-test", 15*time.Minute, 24*time.Hour)
	val := validator.New()
	r := router.New(router.Dependencies{
		JWTManager:    jwtMgr,
		HealthHandler: handler.NewHealthHandler(func(context.Context) error { return nil }),
		AuthHandler:   handler.NewAuthHandler(&stubAuthService{}, val),
		OrderHandler:  handler.NewOrderHandler(orderSvc),
	})
	return r, jwtMgr
}

func TestOrderHandler_RBAC(t *testing.T) {
	r, jwtMgr := setupOrderRouter(t, &stubOrderService{})

	buyerToken, err := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
	if err != nil {
		t.Fatalf("GenerateAccessToken buyer: %v", err)
	}
	sellerToken, err := jwtMgr.GenerateAccessToken(12, model.RoleSeller)
	if err != nil {
		t.Fatalf("GenerateAccessToken seller: %v", err)
	}
	adminToken, err := jwtMgr.GenerateAccessToken(1, model.RoleAdmin)
	if err != nil {
		t.Fatalf("GenerateAccessToken admin: %v", err)
	}

	buyerEndpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders/501"},
		{http.MethodPatch, "/api/v1/orders/501/cancel"},
		{http.MethodPatch, "/api/v1/orders/501/complete"},
	}

	for _, ep := range buyerEndpoints {
		req := httptest.NewRequest(ep.method, ep.path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: expected 401, got %d", ep.method, ep.path, rec.Code)
		}

		for _, tok := range []string{sellerToken, adminToken} {
			req = httptest.NewRequest(ep.method, ep.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s non-buyer role: expected 403, got %d", ep.method, ep.path, rec.Code)
			}
		}
	}

	sellerEndpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/seller/orders"},
		{http.MethodGet, "/api/v1/seller/orders/501"},
		{http.MethodPatch, "/api/v1/seller/orders/501/confirm"},
		{http.MethodPatch, "/api/v1/seller/orders/501/reject"},
	}

	for _, ep := range sellerEndpoints {
		req := httptest.NewRequest(ep.method, ep.path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: expected 401, got %d", ep.method, ep.path, rec.Code)
		}

		for _, tok := range []string{buyerToken, adminToken} {
			req = httptest.NewRequest(ep.method, ep.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s non-seller role: expected 403, got %d", ep.method, ep.path, rec.Code)
			}
		}
	}
}

func TestOrderHandler_SuccessValidationAndErrors(t *testing.T) {
	var capturedFilter model.OrderFilter
	orderSvc := &stubOrderService{
		listBuyerFn: func(_ context.Context, buyerID uint64, filter model.OrderFilter) (*model.OrderListResult, error) {
			capturedFilter = filter
			return &model.OrderListResult{
				Items: []model.Order{{ID: 501, BuyerID: buyerID, SellerID: 12, Status: filter.Status, Items: []model.OrderItem{}}},
				Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
			}, nil
		},
		completeFn: func(_ context.Context, _, _ uint64) (*model.Order, error) {
			return nil, apperror.Conflict("Pesanan hanya dapat diselesaikan saat berstatus confirmed")
		},
	}

	r, jwtMgr := setupOrderRouter(t, orderSvc)
	buyerToken, _ := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
	sellerToken, _ := jwtMgr.GenerateAccessToken(12, model.RoleSeller)

	// GET /api/v1/orders with valid status & pagination -> 200
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders?status=pending&page=2&limit=5", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /orders expected 200, got %d", rec.Code)
	}
	if capturedFilter.Status != model.OrderStatusPending || capturedFilter.Page != 2 || capturedFilter.Limit != 5 {
		t.Fatalf("unexpected parsed filter: %+v", capturedFilter)
	}

	// Invalid status query -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/orders?status=unknown", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /orders invalid status expected 400, got %d", rec.Code)
	}

	// Invalid path id -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/orders/abc", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /orders/abc expected 400, got %d", rec.Code)
	}

	// GET /api/v1/orders/501 -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/orders/501", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /orders/501 expected 200, got %d", rec.Code)
	}

	// PATCH /api/v1/orders/501/cancel -> 200 with cancelled status
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/orders/501/cancel", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /orders/501/cancel expected 200, got %d", rec.Code)
	}
	var orderResp struct {
		Success bool        `json:"success"`
		Data    model.Order `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &orderResp); err != nil {
		t.Fatalf("decode cancel response: %v", err)
	}
	if !orderResp.Success || orderResp.Data.Status != model.OrderStatusCancelled {
		t.Fatalf("unexpected cancel response: %+v", orderResp)
	}

	// PATCH /api/v1/orders/501/complete conflict -> 409
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/orders/501/complete", nil)
	req.Header.Set("Authorization", "Bearer "+buyerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("PATCH /orders/501/complete conflict expected 409, got %d", rec.Code)
	}

	// Seller endpoints -> 200
	sellerCalls := []struct {
		method     string
		path       string
		wantStatus model.OrderStatus
	}{
		{http.MethodGet, "/api/v1/seller/orders?status=pending", ""},
		{http.MethodGet, "/api/v1/seller/orders/501", model.OrderStatusPending},
		{http.MethodPatch, "/api/v1/seller/orders/501/confirm", model.OrderStatusConfirmed},
		{http.MethodPatch, "/api/v1/seller/orders/501/reject", model.OrderStatusRejected},
	}

	for _, sc := range sellerCalls {
		req = httptest.NewRequest(sc.method, sc.path, nil)
		req.Header.Set("Authorization", "Bearer "+sellerToken)
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s expected 200, got %d", sc.method, sc.path, rec.Code)
		}
		if sc.wantStatus != "" {
			var resp struct {
				Success bool        `json:"success"`
				Data    model.Order `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode %s response: %v", sc.path, err)
			}
			if !resp.Success || resp.Data.Status != sc.wantStatus {
				t.Fatalf("%s expected status %s, got %+v", sc.path, sc.wantStatus, resp)
			}
		}
	}
}
