package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
)

type fakeCartRepo struct {
	items    map[uint64]*model.CartItem
	products map[uint64]*model.Product
	sellers  map[uint64]*model.User
	nextID   uint64
}

func newFakeCartRepo() *fakeCartRepo {
	return &fakeCartRepo{
		items:    make(map[uint64]*model.CartItem),
		products: make(map[uint64]*model.Product),
		sellers:  make(map[uint64]*model.User),
		nextID:   1,
	}
}

func (r *fakeCartRepo) ListByBuyer(_ context.Context, buyerID uint64) ([]model.CartItem, error) {
	out := make([]model.CartItem, 0)
	for _, item := range r.items {
		if item.BuyerID != buyerID {
			continue
		}
		cp := *item
		if p, ok := r.products[item.ProductID]; ok {
			pCopy := *p
			if seller, ok := r.sellers[p.SellerID]; ok {
				sCopy := *seller
				pCopy.Seller = &sCopy
			}
			cp.Product = pCopy
		}
		out = append(out, cp)
	}
	return out, nil
}

func (r *fakeCartRepo) FindByID(_ context.Context, id uint64) (*model.CartItem, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, nil
	}
	cp := *item
	if p, ok := r.products[item.ProductID]; ok {
		cp.Product = *p
	}
	return &cp, nil
}

func (r *fakeCartRepo) AddOrIncrement(_ context.Context, buyerID, productID uint64, quantity int) (*model.CartItem, error) {
	p, ok := r.products[productID]
	if !ok {
		return nil, apperror.NotFound("Produk tidak ditemukan")
	}
	if p.DeletedAt.Valid || p.Status != model.ProductStatusActive {
		return nil, apperror.Conflict("Produk tidak tersedia untuk ditambahkan ke keranjang")
	}

	for _, item := range r.items {
		if item.BuyerID == buyerID && item.ProductID == productID {
			newQty := item.Quantity + quantity
			if p.Stock < newQty {
				return nil, apperror.Conflict("Stok produk tidak mencukupi")
			}
			item.Quantity = newQty
			cp := *item
			cp.Product = *p
			return &cp, nil
		}
	}

	if p.Stock < quantity {
		return nil, apperror.Conflict("Stok produk tidak mencukupi")
	}

	item := &model.CartItem{
		ID:        r.nextID,
		BuyerID:   buyerID,
		ProductID: productID,
		Quantity:  quantity,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	r.nextID++
	r.items[item.ID] = item

	cp := *item
	cp.Product = *p
	return &cp, nil
}

func (r *fakeCartRepo) UpdateQuantity(_ context.Context, id uint64, quantity int) error {
	item, ok := r.items[id]
	if !ok {
		return apperror.NotFound("Item keranjang tidak ditemukan")
	}
	item.Quantity = quantity
	return nil
}

func (r *fakeCartRepo) Delete(_ context.Context, id uint64) error {
	if _, ok := r.items[id]; !ok {
		return apperror.NotFound("Item keranjang tidak ditemukan")
	}
	delete(r.items, id)
	return nil
}

func TestCartService_GetCartGroupingAndEmpty(t *testing.T) {
	ctx := context.Background()
	repo := newFakeCartRepo()
	svc := NewCartService(repo)

	// Empty cart should return empty non-nil groups slice.
	emptyCart, err := svc.GetCart(ctx, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if emptyCart.Groups == nil || len(emptyCart.Groups) != 0 || emptyCart.TotalItems != 0 || emptyCart.TotalPrice != 0 {
		t.Fatalf("unexpected empty cart: %+v", emptyCart)
	}

	repo.sellers[20] = &model.User{ID: 20, Name: "Petani A"}
	repo.sellers[15] = &model.User{ID: 15, Name: "Petani B"}
	repo.products[1] = &model.Product{ID: 1, SellerID: 20, Name: "Beras", Price: 15000, Stock: 10, Status: model.ProductStatusActive}
	repo.products[2] = &model.Product{ID: 2, SellerID: 15, Name: "Cabai", Price: 30000, Stock: 5, Status: model.ProductStatusActive}
	repo.products[3] = &model.Product{ID: 3, SellerID: 20, Name: "Jagung", Price: 10000, Stock: 8, Status: model.ProductStatusActive}

	_, _ = svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 1, Quantity: 2})
	_, _ = svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 2, Quantity: 1})
	_, _ = svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 3, Quantity: 3})

	cart, err := svc.GetCart(ctx, 10)
	if err != nil {
		t.Fatalf("GetCart failed: %v", err)
	}
	if cart.TotalItems != 3 || cart.TotalPrice != 90000 {
		t.Fatalf("unexpected cart totals: %+v", cart)
	}
	if len(cart.Groups) != 2 {
		t.Fatalf("expected 2 seller groups, got %d", len(cart.Groups))
	}
	if cart.Groups[0].SellerID != 15 || cart.Groups[0].SellerName != "Petani B" || cart.Groups[0].Subtotal != 30000 {
		t.Fatalf("unexpected first seller group: %+v", cart.Groups[0])
	}
	if cart.Groups[1].SellerID != 20 || cart.Groups[1].SellerName != "Petani A" || cart.Groups[1].Subtotal != 60000 {
		t.Fatalf("unexpected second seller group: %+v", cart.Groups[1])
	}
}

func TestCartService_AddUpdateDeleteValidation(t *testing.T) {
	ctx := context.Background()
	repo := newFakeCartRepo()
	svc := NewCartService(repo)

	repo.products[1] = &model.Product{ID: 1, SellerID: 5, Name: "Tomat", Price: 12000, Stock: 5, Status: model.ProductStatusActive}
	repo.products[2] = &model.Product{ID: 2, SellerID: 5, Name: "Terong", Price: 8000, Stock: 5, Status: model.ProductStatusInactive}
	repo.products[3] = &model.Product{
		ID: 3, SellerID: 5, Name: "Deleted", Price: 8000, Stock: 5, Status: model.ProductStatusActive,
		DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true},
	}

	// Reject inactive and deleted products.
	for _, pid := range []uint64{2, 3} {
		_, err := svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: pid, Quantity: 1})
		if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusConflict {
			t.Fatalf("expected 409 for product %d, got %d (%v)", pid, status, err)
		}
	}

	// Add 3 then increment by 2 -> total 5 (valid).
	item, err := svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 1, Quantity: 3})
	if err != nil || item.Subtotal != 36000 {
		t.Fatalf("unexpected add result: %+v, err=%v", item, err)
	}
	item, err = svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 1, Quantity: 2})
	if err != nil || item.Quantity != 5 || item.Subtotal != 60000 {
		t.Fatalf("unexpected increment result: %+v, err=%v", item, err)
	}

	// Exceeding stock on increment -> 409.
	_, err = svc.AddItem(ctx, 10, model.AddCartItemRequest{ProductID: 1, Quantity: 1})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusConflict {
		t.Fatalf("expected 409 when exceeding stock, got %d", status)
	}

	// Update by another buyer -> 403.
	_, err = svc.UpdateItem(ctx, 99, item.ID, model.UpdateCartItemRequest{Quantity: 2})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner update, got %d", status)
	}

	// Update exceeding stock -> 409.
	_, err = svc.UpdateItem(ctx, 10, item.ID, model.UpdateCartItemRequest{Quantity: 6})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusConflict {
		t.Fatalf("expected 409 for update exceeding stock, got %d", status)
	}

	// Update valid -> 200.
	updated, err := svc.UpdateItem(ctx, 10, item.ID, model.UpdateCartItemRequest{Quantity: 2})
	if err != nil || updated.Quantity != 2 || updated.Subtotal != 24000 {
		t.Fatalf("unexpected update result: %+v, err=%v", updated, err)
	}

	// Delete by non-owner -> 403.
	err = svc.DeleteItem(ctx, 99, item.ID)
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner delete, got %d", status)
	}

	// Delete by owner -> ok, then 404.
	if err := svc.DeleteItem(ctx, 10, item.ID); err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}
	err = svc.DeleteItem(ctx, 10, item.ID)
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", status)
	}
}
