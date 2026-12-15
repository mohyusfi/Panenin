package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

const maxOrderCodeAttempts = 3

// CheckoutService handles atomic multi-seller checkout from a buyer's cart.
type CheckoutService interface {
	Checkout(ctx context.Context, buyerID uint64, req model.CheckoutRequest) ([]model.Order, error)
}

type checkoutService struct {
	store repository.CheckoutStore
	nowFn func() time.Time
}

func NewCheckoutService(store repository.CheckoutStore) CheckoutService {
	return &checkoutService{
		store: store,
		nowFn: func() time.Time { return time.Now().UTC() },
	}
}

func (s *checkoutService) Checkout(ctx context.Context, buyerID uint64, req model.CheckoutRequest) ([]model.Order, error) {
	selectedIDs := deduplicateUint64(req.CartItemIDs)
	var createdOrders []model.Order

	err := s.store.RunInTx(ctx, func(tx repository.CheckoutTx) error {
		cartItems, err := tx.LockCartItems(ctx, buyerID, selectedIDs)
		if err != nil {
			return err
		}
		if len(cartItems) == 0 {
			return apperror.BadRequest("Keranjang belanja kosong")
		}
		if len(selectedIDs) > 0 && len(cartItems) != len(selectedIDs) {
			return apperror.BadRequest("Sebagian item keranjang tidak ditemukan")
		}

		// Sort unique product IDs ascending so row locks are always acquired in deterministic order.
		qtyByProduct := make(map[uint64]int, len(cartItems))
		productIDs := make([]uint64, 0, len(cartItems))
		checkedOutIDs := make([]uint64, 0, len(cartItems))

		for _, ci := range cartItems {
			checkedOutIDs = append(checkedOutIDs, ci.ID)
			if _, exists := qtyByProduct[ci.ProductID]; !exists {
				productIDs = append(productIDs, ci.ProductID)
			}
			qtyByProduct[ci.ProductID] += ci.Quantity
		}
		slices.Sort(productIDs)

		lockedProducts, err := tx.LockProductsByIDs(ctx, productIDs)
		if err != nil {
			return err
		}

		productMap := make(map[uint64]model.Product, len(lockedProducts))
		for _, p := range lockedProducts {
			productMap[p.ID] = p
		}

		for _, pid := range productIDs {
			p, exists := productMap[pid]
			if !exists || p.DeletedAt.Valid {
				return apperror.Conflict("Sebagian produk di keranjang sudah dihapus dan tidak dapat di-checkout")
			}
			if p.Status != model.ProductStatusActive {
				return apperror.Conflict(fmt.Sprintf("Produk '%s' sedang tidak aktif", p.Name))
			}
			if p.Stock < qtyByProduct[pid] {
				return apperror.Conflict(fmt.Sprintf("Stok produk '%s' tidak mencukupi", p.Name))
			}
		}

		for _, pid := range productIDs {
			if err := tx.DeductProductStock(ctx, pid, qtyByProduct[pid]); err != nil {
				return err
			}
		}

		// Group items by seller_id (auto-split) sorted deterministically.
		itemsBySeller := make(map[uint64][]model.CartItem)
		sellerIDs := make([]uint64, 0)
		for _, ci := range cartItems {
			p := productMap[ci.ProductID]
			if _, exists := itemsBySeller[p.SellerID]; !exists {
				sellerIDs = append(sellerIDs, p.SellerID)
			}
			itemsBySeller[p.SellerID] = append(itemsBySeller[p.SellerID], ci)
		}
		slices.Sort(sellerIDs)

		createdOrders = make([]model.Order, 0, len(sellerIDs))
		for _, sellerID := range sellerIDs {
			sellerItems := itemsBySeller[sellerID]
			orderItems := make([]model.OrderItem, 0, len(sellerItems))
			var totalPrice int64

			for _, ci := range sellerItems {
				p := productMap[ci.ProductID]
				subtotal := p.Price * int64(ci.Quantity)
				totalPrice += subtotal
				orderItems = append(orderItems, model.OrderItem{
					ProductID:   p.ID,
					ProductName: p.Name,
					Unit:        string(p.Unit),
					UnitPrice:   p.Price,
					Quantity:    ci.Quantity,
					Subtotal:    subtotal,
				})
			}

			order := model.Order{
				BuyerID:         buyerID,
				SellerID:        sellerID,
				TotalPrice:      totalPrice,
				ShippingAddress: req.ShippingAddress,
				Notes:           req.Notes,
				Status:          model.OrderStatusPending,
				Items:           orderItems,
			}

			if err := s.createOrderWithRetry(ctx, tx, &order); err != nil {
				return err
			}
			createdOrders = append(createdOrders, order)
		}

		if err := tx.DeleteCartItems(ctx, buyerID, checkedOutIDs); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return createdOrders, nil
}

func (s *checkoutService) createOrderWithRetry(ctx context.Context, tx repository.CheckoutTx, order *model.Order) error {
	for attempt := 0; attempt < maxOrderCodeAttempts; attempt++ {
		code, err := generateOrderCode(s.nowFn())
		if err != nil {
			return apperror.Internal("Gagal membuat kode pesanan", err)
		}
		order.OrderCode = code

		err = tx.CreateOrder(ctx, order)
		if err == nil {
			return nil
		}
		if !errors.Is(err, repository.ErrOrderCodeCollision) {
			return err
		}
	}
	return apperror.Internal("Gagal menghasilkan kode pesanan unik", repository.ErrOrderCodeCollision)
}

func generateOrderCode(now time.Time) (string, error) {
	var buf [3]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	suffix := fmt.Sprintf("%06X", buf)
	return fmt.Sprintf("PN-%s-%s", now.Format("20060102"), suffix), nil
}

func deduplicateUint64(ids []uint64) []uint64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
