package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
)

type fakeAdminUserRepo struct {
	users []model.User
}

func (r *fakeAdminUserRepo) Create(_ context.Context, _ *model.User) error { return nil }
func (r *fakeAdminUserRepo) FindByEmail(_ context.Context, _ string) (*model.User, error) {
	return nil, nil
}
func (r *fakeAdminUserRepo) FindByID(_ context.Context, _ uint64) (*model.User, error) {
	return nil, nil
}

func (r *fakeAdminUserRepo) List(_ context.Context, filter model.AdminUserFilter) ([]model.User, int64, error) {
	out := make([]model.User, 0, len(r.users))
	for _, u := range r.users {
		if filter.Role != "" && u.Role != filter.Role {
			continue
		}
		out = append(out, u)
	}
	return out, int64(len(out)), nil
}

func TestAdminService_ListProductsAndModeration(t *testing.T) {
	prodRepo := newFakeProductRepo()
	prodRepo.products[1] = &model.Product{
		ID:       1,
		SellerID: 10,
		Name:     "Beras Pandan",
		Category: model.CategoryBeras,
		Price:    16500,
		Stock:    50,
		Unit:     model.UnitKg,
		Status:   model.ProductStatusActive,
	}
	prodRepo.products[2] = &model.Product{
		ID:       2,
		SellerID: 11,
		Name:     "Cabai Merah",
		Category: model.CategorySayur,
		Price:    40000,
		Stock:    20,
		Unit:     model.UnitKg,
		Status:   model.ProductStatusInactive,
	}
	prodRepo.products[3] = &model.Product{
		ID:       3,
		SellerID: 10,
		Name:     "Jahe Merah",
		Category: model.CategoryRempah,
		Price:    30000,
		Stock:    15,
		Unit:     model.UnitKg,
		Status:   model.ProductStatusSuspended,
	}

	adminSvc := NewAdminService(prodRepo, &fakeAdminUserRepo{}, newFakeOrderRepo())
	prodSvc := NewProductService(prodRepo, &fakeImageStorage{})

	// Admin can read all statuses (active, inactive, suspended).
	allRes, err := adminSvc.ListProducts(context.Background(), model.AdminProductFilter{Page: 0, Limit: 100})
	if err != nil {
		t.Fatalf("ListProducts all: %v", err)
	}
	if len(allRes.Items) != 3 || allRes.Meta.TotalItems != 3 || allRes.Meta.Page != 1 || allRes.Meta.Limit != 50 {
		t.Fatalf("unexpected all products result: %+v", allRes)
	}

	// Admin filter by seller_id & status.
	filtered, err := adminSvc.ListProducts(context.Background(), model.AdminProductFilter{
		SellerID: 10,
		Status:   model.ProductStatusSuspended,
		Search:   "  jahe ",
	})
	if err != nil {
		t.Fatalf("ListProducts filtered: %v", err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].ID != 3 {
		t.Fatalf("unexpected filtered products: %+v", filtered.Items)
	}

	// Admin suspends product 1 -> seller cannot change it (403 Forbidden).
	suspended, err := adminSvc.UpdateProductStatus(context.Background(), 1, model.AdminUpdateProductStatusRequest{
		Status: string(model.ProductStatusSuspended),
	})
	if err != nil {
		t.Fatalf("UpdateProductStatus suspend: %v", err)
	}
	if suspended.Status != model.ProductStatusSuspended {
		t.Fatalf("expected suspended status, got %s", suspended.Status)
	}

	_, err = prodSvc.UpdateStatus(context.Background(), 10, 1, model.SellerUpdateProductStatusRequest{
		Status: string(model.ProductStatusActive),
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusForbidden {
		t.Fatalf("expected seller unlock to fail with 403, got %d (%v)", status, err)
	}

	// Admin reactivates product 1 -> seller can now toggle to inactive.
	reactivated, err := adminSvc.UpdateProductStatus(context.Background(), 1, model.AdminUpdateProductStatusRequest{
		Status: string(model.ProductStatusActive),
	})
	if err != nil {
		t.Fatalf("UpdateProductStatus activate: %v", err)
	}
	if reactivated.Status != model.ProductStatusActive {
		t.Fatalf("expected active status, got %s", reactivated.Status)
	}

	toggled, err := prodSvc.UpdateStatus(context.Background(), 10, 1, model.SellerUpdateProductStatusRequest{
		Status: string(model.ProductStatusInactive),
	})
	if err != nil || toggled.Status != model.ProductStatusInactive {
		t.Fatalf("expected seller toggle to inactive after reactivation, got %+v, err=%v", toggled, err)
	}

	// Missing product -> 404.
	_, err = adminSvc.UpdateProductStatus(context.Background(), 999, model.AdminUpdateProductStatusRequest{
		Status: string(model.ProductStatusSuspended),
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusNotFound {
		t.Fatalf("expected 404 for missing product, got %d", status)
	}

	// Invalid status target (inactive) -> 422.
	_, err = adminSvc.UpdateProductStatus(context.Background(), 1, model.AdminUpdateProductStatusRequest{
		Status: string(model.ProductStatusInactive),
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for inactive status via admin, got %d", status)
	}
}

func TestAdminService_ListUsersAndOrders(t *testing.T) {
	userRepo := &fakeAdminUserRepo{
		users: []model.User{
			{ID: 1, Name: "Admin", Email: "admin@panenin.id", Role: model.RoleAdmin, PasswordHash: "secret-hash"},
			{ID: 2, Name: "Petani Budi", Email: "budi@petani.id", Role: model.RoleSeller, PasswordHash: "secret-hash"},
			{ID: 3, Name: "Pembeli Siti", Email: "siti@buyer.id", Role: model.RoleBuyer, PasswordHash: "secret-hash"},
		},
	}

	orderRepo := newFakeOrderRepo()
	orderRepo.orders[101] = model.Order{
		ID:       101,
		BuyerID:  3,
		SellerID: 2,
		Status:   model.OrderStatusPending,
		Items:    []model.OrderItem{},
	}
	orderRepo.orders[102] = model.Order{
		ID:       102,
		BuyerID:  4,
		SellerID: 5,
		Status:   model.OrderStatusCompleted,
		Items:    []model.OrderItem{},
	}

	adminSvc := NewAdminService(newFakeProductRepo(), userRepo, orderRepo)

	allUsers, err := adminSvc.ListUsers(context.Background(), model.AdminUserFilter{})
	if err != nil {
		t.Fatalf("ListUsers all: %v", err)
	}
	if len(allUsers.Items) != 3 || allUsers.Meta.TotalItems != 3 {
		t.Fatalf("expected 3 users, got %+v", allUsers)
	}

	sellers, err := adminSvc.ListUsers(context.Background(), model.AdminUserFilter{Role: model.RoleSeller})
	if err != nil {
		t.Fatalf("ListUsers seller: %v", err)
	}
	if len(sellers.Items) != 1 || sellers.Items[0].Role != model.RoleSeller {
		t.Fatalf("expected 1 seller, got %+v", sellers.Items)
	}

	// Admin ListOrders must ignore any BuyerID/SellerID and list across the whole platform.
	allOrders, err := adminSvc.ListOrders(context.Background(), model.OrderFilter{
		BuyerID:  999,
		SellerID: 888,
	})
	if err != nil {
		t.Fatalf("ListOrders all: %v", err)
	}
	if len(allOrders.Items) != 2 || allOrders.Meta.TotalItems != 2 {
		t.Fatalf("expected 2 orders across all buyers/sellers, got %+v", allOrders)
	}

	completedOrders, err := adminSvc.ListOrders(context.Background(), model.OrderFilter{
		Status: model.OrderStatusCompleted,
	})
	if err != nil {
		t.Fatalf("ListOrders completed: %v", err)
	}
	if len(completedOrders.Items) != 1 || completedOrders.Items[0].ID != 102 {
		t.Fatalf("expected 1 completed order, got %+v", completedOrders.Items)
	}
}
