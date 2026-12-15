package service

import (
	"context"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
	"gorm.io/gorm"
)

type fakeCheckoutStore struct {
	cartItems         map[uint64]model.CartItem
	products          map[uint64]model.Product
	orders            []model.Order
	nextOrderID       uint64
	lockedProductOrder []uint64
	collideOnce       bool
}

func newFakeCheckoutStore() *fakeCheckoutStore {
	return &fakeCheckoutStore{
		cartItems:   make(map[uint64]model.CartItem),
		products:    make(map[uint64]model.Product),
		orders:      make([]model.Order, 0),
		nextOrderID: 1,
	}
}

func (s *fakeCheckoutStore) RunInTx(ctx context.Context, fn func(tx repository.CheckoutTx) error) error {
	// Snapshot state to simulate ACID transaction rollback on error.
	cartSnap := make(map[uint64]model.CartItem, len(s.cartItems))
	for k, v := range s.cartItems {
		cartSnap[k] = v
	}
	prodSnap := make(map[uint64]model.Product, len(s.products))
	for k, v := range s.products {
		prodSnap[k] = v
	}
	ordersSnap := slices.Clone(s.orders)
	nextIDSnap := s.nextOrderID

	tx := &fakeCheckoutTx{store: s}
	if err := fn(tx); err != nil {
		s.cartItems = cartSnap
		s.products = prodSnap
		s.orders = ordersSnap
		s.nextOrderID = nextIDSnap
		return err
	}
	return nil
}

type fakeCheckoutTx struct {
	store *fakeCheckoutStore
}

func (t *fakeCheckoutTx) LockCartItems(_ context.Context, buyerID uint64, itemIDs []uint64) ([]model.CartItem, error) {
	filterSet := make(map[uint64]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		filterSet[id] = struct{}{}
	}

	out := make([]model.CartItem, 0)
	for _, ci := range t.store.cartItems {
		if ci.BuyerID != buyerID {
			continue
		}
		if len(filterSet) > 0 {
			if _, ok := filterSet[ci.ID]; !ok {
				continue
			}
		}
		out = append(out, ci)
	}
	slices.SortFunc(out, func(a, b model.CartItem) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out, nil
}

func (t *fakeCheckoutTx) LockProductsByIDs(_ context.Context, productIDs []uint64) ([]model.Product, error) {
	t.store.lockedProductOrder = slices.Clone(productIDs)
	out := make([]model.Product, 0, len(productIDs))
	for _, id := range productIDs {
		if p, ok := t.store.products[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (t *fakeCheckoutTx) DeductProductStock(_ context.Context, productID uint64, quantity int) error {
	p, ok := t.store.products[productID]
	if !ok || p.Stock < quantity {
		return apperror.Conflict("Stok produk tidak mencukupi")
	}
	p.Stock -= quantity
	t.store.products[productID] = p
	return nil
}

func (t *fakeCheckoutTx) CreateOrder(_ context.Context, order *model.Order) error {
	if t.store.collideOnce {
		t.store.collideOnce = false
		return repository.ErrOrderCodeCollision
	}
	order.ID = t.store.nextOrderID
	t.store.nextOrderID++
	for i := range order.Items {
		order.Items[i].ID = uint64(i + 1)
		order.Items[i].OrderID = order.ID
	}
	t.store.orders = append(t.store.orders, *order)
	return nil
}

func (t *fakeCheckoutTx) DeleteCartItems(_ context.Context, buyerID uint64, itemIDs []uint64) error {
	for _, id := range itemIDs {
		if ci, ok := t.store.cartItems[id]; ok && ci.BuyerID == buyerID {
			delete(t.store.cartItems, id)
		}
	}
	return nil
}

func TestCheckoutService_AutoSplitDeterministicLockAndSnapshots(t *testing.T) {
	store := newFakeCheckoutStore()
	store.collideOnce = true

	store.products[30] = model.Product{ID: 30, SellerID: 200, Name: "Cabai Merah", Unit: model.UnitKg, Price: 40000, Stock: 10, Status: model.ProductStatusActive}
	store.products[10] = model.Product{ID: 10, SellerID: 100, Name: "Beras Pandan", Unit: model.UnitKg, Price: 16000, Stock: 20, Status: model.ProductStatusActive}
	store.products[20] = model.Product{ID: 20, SellerID: 200, Name: "Tomat Segar", Unit: model.UnitKg, Price: 12000, Stock: 15, Status: model.ProductStatusActive}

	store.cartItems[1] = model.CartItem{ID: 1, BuyerID: 5, ProductID: 30, Quantity: 2}
	store.cartItems[2] = model.CartItem{ID: 2, BuyerID: 5, ProductID: 10, Quantity: 5}
	store.cartItems[3] = model.CartItem{ID: 3, BuyerID: 5, ProductID: 20, Quantity: 3}

	svc := NewCheckoutService(store).(*checkoutService)
	svc.nowFn = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) }

	notes := "Kemas rapi"
	orders, err := svc.Checkout(context.Background(), 5, model.CheckoutRequest{
		ShippingAddress: "Jl. Dago No. 88, Bandung",
		Notes:           &notes,
	})
	if err != nil {
		t.Fatalf("unexpected checkout error: %v", err)
	}

	// Verify deterministic ascending product lock order [10, 20, 30].
	if !reflect.DeepEqual(store.lockedProductOrder, []uint64{10, 20, 30}) {
		t.Fatalf("expected ascending lock order [10 20 30], got %v", store.lockedProductOrder)
	}

	// Verify auto-split into 2 orders (seller 100 and seller 200).
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
	codePattern := regexp.MustCompile(`^PN-20261215-[0-9A-F]{6}$`)
	for _, ord := range orders {
		if !codePattern.MatchString(ord.OrderCode) {
			t.Fatalf("unexpected order code format: %s", ord.OrderCode)
		}
		if ord.Status != model.OrderStatusPending {
			t.Fatalf("expected pending status, got %s", ord.Status)
		}
	}

	if orders[0].SellerID != 100 || orders[0].TotalPrice != 80000 || len(orders[0].Items) != 1 {
		t.Fatalf("unexpected order[0]: %+v", orders[0])
	}
	if orders[1].SellerID != 200 || orders[1].TotalPrice != 116000 || len(orders[1].Items) != 2 {
		t.Fatalf("unexpected order[1]: %+v", orders[1])
	}

	// Verify stock deducted and cart cleared.
	if store.products[10].Stock != 15 || store.products[20].Stock != 12 || store.products[30].Stock != 8 {
		t.Fatalf("unexpected remaining stocks: %+v", store.products)
	}
	if len(store.cartItems) != 0 {
		t.Fatalf("expected cart to be emptied, got %d items", len(store.cartItems))
	}
}

func TestCheckoutService_PartialCheckout(t *testing.T) {
	store := newFakeCheckoutStore()
	store.products[1] = model.Product{ID: 1, SellerID: 10, Name: "Beras", Unit: model.UnitKg, Price: 15000, Stock: 10, Status: model.ProductStatusActive}
	store.products[2] = model.Product{ID: 2, SellerID: 10, Name: "Jagung", Unit: model.UnitKg, Price: 10000, Stock: 10, Status: model.ProductStatusActive}

	store.cartItems[11] = model.CartItem{ID: 11, BuyerID: 5, ProductID: 1, Quantity: 2}
	store.cartItems[12] = model.CartItem{ID: 12, BuyerID: 5, ProductID: 2, Quantity: 4}

	svc := NewCheckoutService(store)
	orders, err := svc.Checkout(context.Background(), 5, model.CheckoutRequest{
		ShippingAddress: "Jl. Merdeka No. 1",
		CartItemIDs:     []uint64{11, 11},
	})
	if err != nil {
		t.Fatalf("unexpected partial checkout error: %v", err)
	}
	if len(orders) != 1 || orders[0].TotalPrice != 30000 {
		t.Fatalf("unexpected partial order: %+v", orders)
	}
	if store.products[1].Stock != 8 || store.products[2].Stock != 10 {
		t.Fatalf("unexpected stock after partial checkout")
	}
	if _, stillInCart := store.cartItems[12]; !stillInCart || len(store.cartItems) != 1 {
		t.Fatalf("expected cart item 12 to remain in cart, got %+v", store.cartItems)
	}
}

func TestCheckoutService_RollbackOnInvalidProductOrInsufficientStock(t *testing.T) {
	cases := []struct {
		name    string
		product model.Product
	}{
		{
			name:    "insufficient stock",
			product: model.Product{ID: 2, SellerID: 20, Name: "Cabai", Unit: model.UnitKg, Price: 30000, Stock: 1, Status: model.ProductStatusActive},
		},
		{
			name:    "suspended product",
			product: model.Product{ID: 2, SellerID: 20, Name: "Cabai", Unit: model.UnitKg, Price: 30000, Stock: 10, Status: model.ProductStatusSuspended},
		},
		{
			name:    "soft-deleted product",
			product: model.Product{ID: 2, SellerID: 20, Name: "Cabai", Unit: model.UnitKg, Price: 30000, Stock: 10, Status: model.ProductStatusActive, DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeCheckoutStore()
			store.products[1] = model.Product{ID: 1, SellerID: 10, Name: "Beras", Unit: model.UnitKg, Price: 15000, Stock: 10, Status: model.ProductStatusActive}
			store.products[2] = tc.product
			store.cartItems[1] = model.CartItem{ID: 1, BuyerID: 5, ProductID: 1, Quantity: 2}
			store.cartItems[2] = model.CartItem{ID: 2, BuyerID: 5, ProductID: 2, Quantity: 3}

			svc := NewCheckoutService(store)
			_, err := svc.Checkout(context.Background(), 5, model.CheckoutRequest{
				ShippingAddress: "Jl. Asia Afrika No. 10",
			})
			if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusConflict {
				t.Fatalf("expected 409 Conflict, got %d (%v)", status, err)
			}

			// Verify full rollback: product 1 stock untouched, no orders created, cart intact.
			if store.products[1].Stock != 10 {
				t.Fatalf("expected product 1 stock rolled back to 10, got %d", store.products[1].Stock)
			}
			if len(store.orders) != 0 {
				t.Fatalf("expected 0 orders on rollback, got %d", len(store.orders))
			}
			if len(store.cartItems) != 2 {
				t.Fatalf("expected cart items intact on rollback, got %d", len(store.cartItems))
			}
		})
	}
}

func TestCheckoutService_EmptyOrMissingCartItems(t *testing.T) {
	store := newFakeCheckoutStore()
	svc := NewCheckoutService(store)

	_, err := svc.Checkout(context.Background(), 5, model.CheckoutRequest{
		ShippingAddress: "Jl. Sudirman No. 1",
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for empty cart, got %d", status)
	}

	store.cartItems[1] = model.CartItem{ID: 1, BuyerID: 5, ProductID: 10, Quantity: 1}
	_, err = svc.Checkout(context.Background(), 5, model.CheckoutRequest{
		ShippingAddress: "Jl. Sudirman No. 1",
		CartItemIDs:     []uint64{1, 999},
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for missing cart_item_ids, got %d", status)
	}
}
