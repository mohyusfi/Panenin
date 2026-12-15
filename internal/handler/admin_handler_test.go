package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

type stubAdminService struct {
	listProductsFn        func(ctx context.Context, filter model.AdminProductFilter) (*model.ProductListResult, error)
	updateProductStatusFn func(ctx context.Context, productID uint64, req model.AdminUpdateProductStatusRequest) (*model.Product, error)
	listUsersFn           func(ctx context.Context, filter model.AdminUserFilter) (*model.UserListResult, error)
	listOrdersFn          func(ctx context.Context, filter model.OrderFilter) (*model.OrderListResult, error)
}

func (s *stubAdminService) ListProducts(ctx context.Context, filter model.AdminProductFilter) (*model.ProductListResult, error) {
	if s.listProductsFn != nil {
		return s.listProductsFn(ctx, filter)
	}
	return &model.ProductListResult{
		Items: []model.Product{{ID: 101, SellerID: 12, Name: "Beras Pandan", Status: model.ProductStatusSuspended}},
		Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
	}, nil
}

func (s *stubAdminService) UpdateProductStatus(ctx context.Context, productID uint64, req model.AdminUpdateProductStatusRequest) (*model.Product, error) {
	if s.updateProductStatusFn != nil {
		return s.updateProductStatusFn(ctx, productID, req)
	}
	return &model.Product{ID: productID, SellerID: 12, Name: "Beras Pandan", Status: model.ProductStatus(req.Status)}, nil
}

func (s *stubAdminService) ListUsers(ctx context.Context, filter model.AdminUserFilter) (*model.UserListResult, error) {
	if s.listUsersFn != nil {
		return s.listUsersFn(ctx, filter)
	}
	return &model.UserListResult{
		Items: []model.User{{
			ID:           1,
			Name:         "Admin Panenin",
			Email:        "admin@panenin.id",
			PasswordHash: "$2a$10$must-never-leak",
			Phone:        "081200000000",
			Address:      "Kantor Pusat",
			Role:         model.RoleAdmin,
		}},
		Meta: response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
	}, nil
}

func (s *stubAdminService) ListOrders(ctx context.Context, filter model.OrderFilter) (*model.OrderListResult, error) {
	if s.listOrdersFn != nil {
		return s.listOrdersFn(ctx, filter)
	}
	return &model.OrderListResult{
		Items: []model.Order{{ID: 501, OrderCode: "PN-20261215-ABCDEF", BuyerID: 25, SellerID: 12, Status: model.OrderStatusPending, Items: []model.OrderItem{}}},
		Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
	}, nil
}

func setupAdminRouter(t *testing.T, adminSvc *stubAdminService) (http.Handler, *jwt.Manager) {
	t.Helper()
	jwtMgr := jwt.NewManager("super-secret-jwt-key-for-testing-1234", "panenin-test", 15*time.Minute, 24*time.Hour)
	val := validator.New()
	r := router.New(router.Dependencies{
		JWTManager:    jwtMgr,
		HealthHandler: handler.NewHealthHandler(func(context.Context) error { return nil }),
		AuthHandler:   handler.NewAuthHandler(&stubAuthService{}, val),
		AdminHandler:  handler.NewAdminHandler(adminSvc, val),
	})
	return r, jwtMgr
}

func TestAdminHandler_RBAC(t *testing.T) {
	r, jwtMgr := setupAdminRouter(t, &stubAdminService{})

	buyerToken, _ := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
	sellerToken, _ := jwtMgr.GenerateAccessToken(12, model.RoleSeller)
	adminToken, _ := jwtMgr.GenerateAccessToken(1, model.RoleAdmin)

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/admin/products", ""},
		{http.MethodPatch, "/api/v1/admin/products/101/status", `{"status":"suspended"}`},
		{http.MethodGet, "/api/v1/admin/users", ""},
		{http.MethodGet, "/api/v1/admin/orders", ""},
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: expected 401, got %d", ep.method, ep.path, rec.Code)
		}

		for _, tok := range []string{buyerToken, sellerToken} {
			req = httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
			req.Header.Set("Authorization", "Bearer "+tok)
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s non-admin role: expected 403, got %d", ep.method, ep.path, rec.Code)
			}
		}

		req = httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s admin role: expected 200, got %d (%s)", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}
}

func TestAdminHandler_SuccessValidationAndErrors(t *testing.T) {
	var capturedProductFilter model.AdminProductFilter
	var capturedUserFilter model.AdminUserFilter
	var capturedOrderFilter model.OrderFilter

	adminSvc := &stubAdminService{
		listProductsFn: func(_ context.Context, filter model.AdminProductFilter) (*model.ProductListResult, error) {
			capturedProductFilter = filter
			return &model.ProductListResult{
				Items: []model.Product{{ID: 101, SellerID: filter.SellerID, Status: filter.Status}},
				Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
			}, nil
		},
		updateProductStatusFn: func(_ context.Context, productID uint64, req model.AdminUpdateProductStatusRequest) (*model.Product, error) {
			if productID == 404 {
				return nil, apperror.NotFound("Produk tidak ditemukan")
			}
			return &model.Product{ID: productID, Status: model.ProductStatus(req.Status)}, nil
		},
		listUsersFn: func(_ context.Context, filter model.AdminUserFilter) (*model.UserListResult, error) {
			capturedUserFilter = filter
			return &model.UserListResult{
				Items: []model.User{{ID: 12, Name: "Budi", Email: "budi@petani.id", PasswordHash: "SUPER_SECRET_HASH", Role: model.RoleSeller}},
				Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
			}, nil
		},
		listOrdersFn: func(_ context.Context, filter model.OrderFilter) (*model.OrderListResult, error) {
			capturedOrderFilter = filter
			return &model.OrderListResult{
				Items: []model.Order{{ID: 501, Status: filter.Status, Items: []model.OrderItem{}}},
				Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
			}, nil
		},
	}

	r, jwtMgr := setupAdminRouter(t, adminSvc)
	adminToken, _ := jwtMgr.GenerateAccessToken(1, model.RoleAdmin)

	// GET /api/v1/admin/products with full filters -> 200
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/products?status=suspended&category=beras&seller_id=12&search=pandan&page=2&limit=15", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/products expected 200, got %d", rec.Code)
	}
	if capturedProductFilter.Status != model.ProductStatusSuspended ||
		capturedProductFilter.Category != model.CategoryBeras ||
		capturedProductFilter.SellerID != 12 ||
		capturedProductFilter.Search != "pandan" ||
		capturedProductFilter.Page != 2 ||
		capturedProductFilter.Limit != 15 {
		t.Fatalf("unexpected product filter: %+v", capturedProductFilter)
	}

	// Invalid product query params -> 400
	invalidProductQueries := []string{
		"/api/v1/admin/products?status=bogus",
		"/api/v1/admin/products?category=elektronik",
		"/api/v1/admin/products?seller_id=0",
		"/api/v1/admin/products?seller_id=abc",
		"/api/v1/admin/products?limit=99",
	}
	for _, path := range invalidProductQueries {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s expected 400, got %d", path, rec.Code)
		}
	}

	// PATCH /api/v1/admin/products/{id}/status valid -> 200
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/101/status", bytes.NewBufferString(`{"status":"suspended"}`))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /admin/products/101/status expected 200, got %d", rec.Code)
	}
	var prodResp struct {
		Success bool          `json:"success"`
		Data    model.Product `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &prodResp); err != nil {
		t.Fatalf("decode product status response: %v", err)
	}
	if !prodResp.Success || prodResp.Data.Status != model.ProductStatusSuspended {
		t.Fatalf("unexpected product status response: %+v", prodResp)
	}

	// PATCH invalid status enum (inactive is seller-only) -> 422
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/101/status", bytes.NewBufferString(`{"status":"inactive"}`))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH invalid status expected 422, got %d", rec.Code)
	}

	// PATCH not found -> 404
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/404/status", bytes.NewBufferString(`{"status":"active"}`))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("PATCH not found expected 404, got %d", rec.Code)
	}

	// GET /api/v1/admin/users -> 200 & password_hash must never be serialized
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?role=seller&page=1&limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/users expected 200, got %d", rec.Code)
	}
	if capturedUserFilter.Role != model.RoleSeller || capturedUserFilter.Limit != 20 {
		t.Fatalf("unexpected user filter: %+v", capturedUserFilter)
	}
	bodyStr := rec.Body.String()
	if strings.Contains(bodyStr, "password_hash") || strings.Contains(bodyStr, "SUPER_SECRET_HASH") {
		t.Fatalf("password_hash leaked in /admin/users response: %s", bodyStr)
	}

	// GET /api/v1/admin/users invalid role -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users?role=superadmin", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /admin/users invalid role expected 400, got %d", rec.Code)
	}

	// GET /api/v1/admin/orders -> 200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?status=confirmed&page=1&limit=5", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/orders expected 200, got %d", rec.Code)
	}
	if capturedOrderFilter.Status != model.OrderStatusConfirmed || capturedOrderFilter.Limit != 5 {
		t.Fatalf("unexpected order filter: %+v", capturedOrderFilter)
	}

	// GET /api/v1/admin/orders invalid status -> 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?status=shipped", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /admin/orders invalid status expected 400, got %d", rec.Code)
	}
}
