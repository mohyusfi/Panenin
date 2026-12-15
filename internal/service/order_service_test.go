package service

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

type fakeOrderRepo struct {
	orders             map[uint64]model.Order
	productStocks      map[uint64]int
	lockedProductOrder []uint64
	failStatusUpdate   bool
}

func newFakeOrderRepo() *fakeOrderRepo {
	return &fakeOrderRepo{
		orders:        make(map[uint64]model.Order),
		productStocks: make(map[uint64]int),
	}
}

func cloneOrder(o model.Order) model.Order {
	o.Items = slices.Clone(o.Items)
	return o
}

func (r *fakeOrderRepo) List(_ context.Context, filter model.OrderFilter) ([]model.Order, int64, error) {
	matched := make([]model.Order, 0)
	for _, o := range r.orders {
		if filter.BuyerID > 0 && o.BuyerID != filter.BuyerID {
			continue
		}
		if filter.SellerID > 0 && o.SellerID != filter.SellerID {
			continue
		}
		if filter.Status != "" && o.Status != filter.Status {
			continue
		}
		matched = append(matched, cloneOrder(o))
	}
	slices.SortFunc(matched, func(a, b model.Order) int {
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})

	total := int64(len(matched))
	offset := (filter.Page - 1) * filter.Limit
	if offset >= len(matched) {
		return []model.Order{}, total, nil
	}
	end := offset + filter.Limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end], total, nil
}

func (r *fakeOrderRepo) FindByID(_ context.Context, orderID uint64) (*model.Order, error) {
	o, ok := r.orders[orderID]
	if !ok {
		return nil, nil
	}
	cp := cloneOrder(o)
	return &cp, nil
}

func (r *fakeOrderRepo) RunInTx(_ context.Context, fn func(tx repository.OrderTx) error) error {
	ordersSnap := make(map[uint64]model.Order, len(r.orders))
	for k, v := range r.orders {
		ordersSnap[k] = cloneOrder(v)
	}
	stocksSnap := make(map[uint64]int, len(r.productStocks))
	for k, v := range r.productStocks {
		stocksSnap[k] = v
	}

	if err := fn(&fakeOrderTx{repo: r}); err != nil {
		r.orders = ordersSnap
		r.productStocks = stocksSnap
		return err
	}
	return nil
}

type fakeOrderTx struct {
	repo *fakeOrderRepo
}

func (t *fakeOrderTx) LockOrderByID(ctx context.Context, orderID uint64) (*model.Order, error) {
	return t.repo.FindByID(ctx, orderID)
}

func (t *fakeOrderTx) LockProductsByIDs(_ context.Context, productIDs []uint64) error {
	t.repo.lockedProductOrder = slices.Clone(productIDs)
	return nil
}

func (t *fakeOrderTx) RestoreProductStock(_ context.Context, productID uint64, quantity int) error {
	if _, ok := t.repo.productStocks[productID]; !ok {
		return apperror.NotFound("Produk pada pesanan tidak ditemukan")
	}
	t.repo.productStocks[productID] += quantity
	return nil
}

func (t *fakeOrderTx) UpdateOrderStatus(_ context.Context, orderID uint64, fromStatus, toStatus model.OrderStatus) error {
	if t.repo.failStatusUpdate {
		return apperror.Conflict("Status pesanan telah berubah dan tidak dapat diproses")
	}
	o, ok := t.repo.orders[orderID]
	if !ok || o.Status != fromStatus {
		return apperror.Conflict("Status pesanan telah berubah dan tidak dapat diproses")
	}
	o.Status = toStatus
	t.repo.orders[orderID] = o
	return nil
}

func TestOrderService_ListAndGetOwnership(t *testing.T) {
	repo := newFakeOrderRepo()
	repo.orders[1] = model.Order{ID: 1, OrderCode: "PN-20261215-000001", BuyerID: 10, SellerID: 20, Status: model.OrderStatusPending}
	repo.orders[2] = model.Order{ID: 2, OrderCode: "PN-20261215-000002", BuyerID: 10, SellerID: 21, Status: model.OrderStatusConfirmed}
	repo.orders[3] = model.Order{ID: 3, OrderCode: "PN-20261215-000003", BuyerID: 11, SellerID: 20, Status: model.OrderStatusPending}

	svc := NewOrderService(repo)

	buyerRes, err := svc.ListBuyerOrders(context.Background(), 10, model.OrderFilter{
		SellerID: 999, // must be ignored for buyer list
		Status:   model.OrderStatusConfirmed,
		Page:     1,
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("ListBuyerOrders error: %v", err)
	}
	if len(buyerRes.Items) != 1 || buyerRes.Items[0].ID != 2 || buyerRes.Meta.TotalItems != 1 || buyerRes.Meta.TotalPages != 1 {
		t.Fatalf("unexpected buyer list result: %+v", buyerRes)
	}

	sellerRes, err := svc.ListSellerOrders(context.Background(), 20, model.OrderFilter{
		BuyerID: 999, // must be ignored for seller list
		Page:    1,
		Limit:   1,
	})
	if err != nil {
		t.Fatalf("ListSellerOrders error: %v", err)
	}
	if len(sellerRes.Items) != 1 || sellerRes.Meta.TotalItems != 2 || sellerRes.Meta.TotalPages != 2 {
		t.Fatalf("unexpected seller list result: %+v", sellerRes)
	}

	if _, err := svc.GetBuyerOrderByID(context.Background(), 10, 3); func() bool {
		st, _ := apperror.HTTPStatusAndMessage(err)
		return st != http.StatusForbidden
	}() {
		t.Fatalf("expected 403 for other buyer's order, got %v", err)
	}

	if _, err := svc.GetSellerOrderByID(context.Background(), 20, 2); func() bool {
		st, _ := apperror.HTTPStatusAndMessage(err)
		return st != http.StatusForbidden
	}() {
		t.Fatalf("expected 403 for other seller's order, got %v", err)
	}

	if _, err := svc.GetBuyerOrderByID(context.Background(), 10, 999); func() bool {
		st, _ := apperror.HTTPStatusAndMessage(err)
		return st != http.StatusNotFound
	}() {
		t.Fatalf("expected 404 for missing order, got %v", err)
	}
}

func TestOrderService_ConfirmAndCompleteFlow(t *testing.T) {
	repo := newFakeOrderRepo()
	repo.productStocks[101] = 8
	repo.orders[1] = model.Order{
		ID:       1,
		BuyerID:  10,
		SellerID: 20,
		Status:   model.OrderStatusPending,
		Items: []model.OrderItem{
			{ID: 1, OrderID: 1, ProductID: 101, Quantity: 2},
		},
	}

	svc := NewOrderService(repo)

	confirmed, err := svc.ConfirmSellerOrder(context.Background(), 20, 1)
	if err != nil {
		t.Fatalf("ConfirmSellerOrder error: %v", err)
	}
	if confirmed.Status != model.OrderStatusConfirmed {
		t.Fatalf("expected confirmed, got %s", confirmed.Status)
	}
	if repo.productStocks[101] != 8 {
		t.Fatalf("confirm should not modify stock, got %d", repo.productStocks[101])
	}

	completed, err := svc.CompleteBuyerOrder(context.Background(), 10, 1)
	if err != nil {
		t.Fatalf("CompleteBuyerOrder error: %v", err)
	}
	if completed.Status != model.OrderStatusCompleted {
		t.Fatalf("expected completed, got %s", completed.Status)
	}
	if repo.productStocks[101] != 8 {
		t.Fatalf("complete should not modify stock, got %d", repo.productStocks[101])
	}
}

func TestOrderService_CancelAndRejectRestoreStockInDeterministicOrder(t *testing.T) {
	cases := []struct {
		name       string
		action     func(svc OrderService) (*model.Order, error)
		wantStatus model.OrderStatus
	}{
		{
			name: "buyer cancel restores stock",
			action: func(svc OrderService) (*model.Order, error) {
				return svc.CancelBuyerOrder(context.Background(), 10, 1)
			},
			wantStatus: model.OrderStatusCancelled,
		},
		{
			name: "seller reject restores stock",
			action: func(svc OrderService) (*model.Order, error) {
				return svc.RejectSellerOrder(context.Background(), 20, 1)
			},
			wantStatus: model.OrderStatusRejected,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeOrderRepo()
			repo.productStocks[30] = 5
			repo.productStocks[10] = 10
			repo.productStocks[20] = 0
			repo.orders[1] = model.Order{
				ID:       1,
				BuyerID:  10,
				SellerID: 20,
				Status:   model.OrderStatusPending,
				Items: []model.OrderItem{
					{ID: 1, OrderID: 1, ProductID: 30, Quantity: 2},
					{ID: 2, OrderID: 1, ProductID: 10, Quantity: 4},
					{ID: 3, OrderID: 1, ProductID: 20, Quantity: 3},
				},
			}

			svc := NewOrderService(repo)
			ord, err := tc.action(svc)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ord.Status != tc.wantStatus {
				t.Fatalf("expected status %s, got %s", tc.wantStatus, ord.Status)
			}
			if !reflect.DeepEqual(repo.lockedProductOrder, []uint64{10, 20, 30}) {
				t.Fatalf("expected ascending product lock order [10 20 30], got %v", repo.lockedProductOrder)
			}
			if repo.productStocks[10] != 14 || repo.productStocks[20] != 3 || repo.productStocks[30] != 7 {
				t.Fatalf("unexpected restored stocks: %+v", repo.productStocks)
			}
		})
	}
}

func TestOrderService_InvalidStateTransitions(t *testing.T) {
	allStatuses := []model.OrderStatus{
		model.OrderStatusPending,
		model.OrderStatusConfirmed,
		model.OrderStatusRejected,
		model.OrderStatusCancelled,
		model.OrderStatusCompleted,
	}

	for _, st := range allStatuses {
		repo := newFakeOrderRepo()
		repo.productStocks[101] = 10
		repo.orders[1] = model.Order{
			ID:       1,
			BuyerID:  10,
			SellerID: 20,
			Status:   st,
			Items:    []model.OrderItem{{ID: 1, OrderID: 1, ProductID: 101, Quantity: 3}},
		}
		svc := NewOrderService(repo)

		if st != model.OrderStatusPending {
			if _, err := svc.CancelBuyerOrder(context.Background(), 10, 1); func() bool {
				code, _ := apperror.HTTPStatusAndMessage(err)
				return code != http.StatusConflict
			}() {
				t.Fatalf("cancel from %s: expected 409, got %v", st, err)
			}
			if _, err := svc.ConfirmSellerOrder(context.Background(), 20, 1); func() bool {
				code, _ := apperror.HTTPStatusAndMessage(err)
				return code != http.StatusConflict
			}() {
				t.Fatalf("confirm from %s: expected 409, got %v", st, err)
			}
			if _, err := svc.RejectSellerOrder(context.Background(), 20, 1); func() bool {
				code, _ := apperror.HTTPStatusAndMessage(err)
				return code != http.StatusConflict
			}() {
				t.Fatalf("reject from %s: expected 409, got %v", st, err)
			}
		}

		if st != model.OrderStatusConfirmed {
			if _, err := svc.CompleteBuyerOrder(context.Background(), 10, 1); func() bool {
				code, _ := apperror.HTTPStatusAndMessage(err)
				return code != http.StatusConflict
			}() {
				t.Fatalf("complete from %s: expected 409, got %v", st, err)
			}
		}

		if repo.productStocks[101] != 10 {
			t.Fatalf("invalid transition from %s mutated stock to %d", st, repo.productStocks[101])
		}
	}
}

func TestOrderService_TransitionOwnershipNotFoundAndRollback(t *testing.T) {
	repo := newFakeOrderRepo()
	repo.productStocks[101] = 10
	repo.orders[1] = model.Order{
		ID:       1,
		BuyerID:  10,
		SellerID: 20,
		Status:   model.OrderStatusPending,
		Items:    []model.OrderItem{{ID: 1, OrderID: 1, ProductID: 101, Quantity: 4}},
	}

	svc := NewOrderService(repo)

	// Wrong buyer / seller -> 403
	if _, err := svc.CancelBuyerOrder(context.Background(), 99, 1); func() bool {
		code, _ := apperror.HTTPStatusAndMessage(err)
		return code != http.StatusForbidden
	}() {
		t.Fatalf("expected 403 for wrong buyer cancel, got %v", err)
	}
	if _, err := svc.RejectSellerOrder(context.Background(), 99, 1); func() bool {
		code, _ := apperror.HTTPStatusAndMessage(err)
		return code != http.StatusForbidden
	}() {
		t.Fatalf("expected 403 for wrong seller reject, got %v", err)
	}

	// Missing order -> 404
	if _, err := svc.ConfirmSellerOrder(context.Background(), 20, 999); func() bool {
		code, _ := apperror.HTTPStatusAndMessage(err)
		return code != http.StatusNotFound
	}() {
		t.Fatalf("expected 404 for missing order confirm, got %v", err)
	}

	// Transaction rollback when status update fails after stock restore
	repo.failStatusUpdate = true
	if _, err := svc.CancelBuyerOrder(context.Background(), 10, 1); func() bool {
		code, _ := apperror.HTTPStatusAndMessage(err)
		return code != http.StatusConflict
	}() {
		t.Fatalf("expected 409 on failed status update, got %v", err)
	}
	if repo.productStocks[101] != 10 {
		t.Fatalf("expected stock rolled back to 10, got %d", repo.productStocks[101])
	}
	if repo.orders[1].Status != model.OrderStatusPending {
		t.Fatalf("expected status rolled back to pending, got %s", repo.orders[1].Status)
	}
}
