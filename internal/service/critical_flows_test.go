package service

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

// concurrentCheckoutStore wraps fakeCheckoutStore with a mutex to simulate
// row-level transactional serialization (SELECT ... FOR UPDATE) under race testing.
type concurrentCheckoutStore struct {
	mu    sync.Mutex
	inner *fakeCheckoutStore
}

func newConcurrentCheckoutStore() *concurrentCheckoutStore {
	return &concurrentCheckoutStore{inner: newFakeCheckoutStore()}
}

func (s *concurrentCheckoutStore) RunInTx(ctx context.Context, fn func(tx repository.CheckoutTx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inner.RunInTx(ctx, fn)
}

func TestCheckoutService_ConcurrentAntiOverselling(t *testing.T) {
	store := newConcurrentCheckoutStore()
	// Stock is 5; 10 buyers concurrently attempt to buy 2 units each.
	// Exactly 2 buyers must succeed (deducting 4 units, leaving 1), and 8 must receive 409 Conflict.
	store.inner.products[100] = model.Product{
		ID:       100,
		SellerID: 10,
		Name:     "Beras Organik Cianjur",
		Unit:     model.UnitKg,
		Price:    18000,
		Stock:    5,
		Status:   model.ProductStatusActive,
	}

	const numBuyers = 10
	for i := 1; i <= numBuyers; i++ {
		buyerID := uint64(i)
		store.inner.cartItems[buyerID] = model.CartItem{
			ID:        buyerID,
			BuyerID:   buyerID,
			ProductID: 100,
			Quantity:  2,
		}
	}

	svc := NewCheckoutService(store)

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
		conflicts int
		otherErrs []error
	)

	start := make(chan struct{})
	for i := 1; i <= numBuyers; i++ {
		wg.Add(1)
		buyerID := uint64(i)
		go func() {
			defer wg.Done()
			<-start
			orders, err := svc.Checkout(context.Background(), buyerID, model.CheckoutRequest{
				ShippingAddress: "Jl. Panen Raya No. 1, Bandung",
			})
			mu.Lock()
			defer mu.Unlock()
			if err == nil && len(orders) == 1 {
				succeeded++
				return
			}
			if status, _ := apperror.HTTPStatusAndMessage(err); status == http.StatusConflict {
				conflicts++
				return
			}
			otherErrs = append(otherErrs, err)
		}()
	}

	close(start)
	wg.Wait()

	if len(otherErrs) > 0 {
		t.Fatalf("unexpected non-conflict errors: %v", otherErrs)
	}
	if succeeded != 2 {
		t.Fatalf("expected exactly 2 successful checkouts, got %d", succeeded)
	}
	if conflicts != numBuyers-2 {
		t.Fatalf("expected %d conflicts, got %d", numBuyers-2, conflicts)
	}
	if gotStock := store.inner.products[100].Stock; gotStock != 1 {
		t.Fatalf("expected remaining stock 1 (zero overselling), got %d", gotStock)
	}
	if len(store.inner.orders) != 2 {
		t.Fatalf("expected 2 persisted orders, got %d", len(store.inner.orders))
	}
	if len(store.inner.cartItems) != numBuyers-2 {
		t.Fatalf("expected failed buyers' carts preserved (%d items), got %d", numBuyers-2, len(store.inner.cartItems))
	}
}

func TestCheckoutService_ConcurrentMultiProductLockOrder(t *testing.T) {
	store := newConcurrentCheckoutStore()
	store.inner.products[10] = model.Product{ID: 10, SellerID: 1, Name: "Tomat", Unit: model.UnitKg, Price: 10000, Stock: 20, Status: model.ProductStatusActive}
	store.inner.products[20] = model.Product{ID: 20, SellerID: 2, Name: "Cabai", Unit: model.UnitKg, Price: 30000, Stock: 20, Status: model.ProductStatusActive}

	// Buyer 1 has [20, 10] in cart; Buyer 2 has [10, 20]. Both must lock [10, 20] ascending.
	store.inner.cartItems[1] = model.CartItem{ID: 1, BuyerID: 1, ProductID: 20, Quantity: 3}
	store.inner.cartItems[2] = model.CartItem{ID: 2, BuyerID: 1, ProductID: 10, Quantity: 4}
	store.inner.cartItems[3] = model.CartItem{ID: 3, BuyerID: 2, ProductID: 10, Quantity: 5}
	store.inner.cartItems[4] = model.CartItem{ID: 4, BuyerID: 2, ProductID: 20, Quantity: 2}

	svc := NewCheckoutService(store)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, buyerID := range []uint64{1, 2} {
		wg.Add(1)
		go func(id uint64) {
			defer wg.Done()
			_, err := svc.Checkout(context.Background(), id, model.CheckoutRequest{
				ShippingAddress: "Jl. Sawah Indah No. 5, Garut",
			})
			errs <- err
		}(buyerID)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("unexpected concurrent checkout error: %v", err)
		}
	}

	if !slices.Equal(store.inner.lockedProductOrder, []uint64{10, 20}) {
		t.Fatalf("expected ascending lock order [10 20], got %v", store.inner.lockedProductOrder)
	}
	if store.inner.products[10].Stock != 11 || store.inner.products[20].Stock != 15 {
		t.Fatalf("unexpected final stocks: p10=%d p20=%d", store.inner.products[10].Stock, store.inner.products[20].Stock)
	}
	if len(store.inner.orders) != 4 {
		t.Fatalf("expected 4 auto-split orders (2 buyers x 2 sellers), got %d", len(store.inner.orders))
	}
}
