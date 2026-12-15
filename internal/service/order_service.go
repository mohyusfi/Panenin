package service

import (
	"context"
	"slices"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

// OrderService manages buyer and seller order queries and lifecycle state transitions.
type OrderService interface {
	ListBuyerOrders(ctx context.Context, buyerID uint64, filter model.OrderFilter) (*model.OrderListResult, error)
	GetBuyerOrderByID(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)
	CancelBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)
	CompleteBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error)

	ListSellerOrders(ctx context.Context, sellerID uint64, filter model.OrderFilter) (*model.OrderListResult, error)
	GetSellerOrderByID(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
	ConfirmSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
	RejectSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error)
}

type orderService struct {
	orders repository.OrderRepository
}

func NewOrderService(orders repository.OrderRepository) OrderService {
	return &orderService{orders: orders}
}

func (s *orderService) ListBuyerOrders(ctx context.Context, buyerID uint64, filter model.OrderFilter) (*model.OrderListResult, error) {
	filter.BuyerID = buyerID
	filter.SellerID = 0
	return s.listOrders(ctx, filter)
}

func (s *orderService) GetBuyerOrderByID(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	order, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, apperror.NotFound("Pesanan tidak ditemukan")
	}
	if order.BuyerID != buyerID {
		return nil, apperror.Forbidden("Anda tidak memiliki izin untuk mengakses pesanan ini")
	}
	return order, nil
}

func (s *orderService) CancelBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	return s.transitionOrder(ctx, orderTransitionSpec{
		orderID:          orderID,
		isOwner:          func(o *model.Order) bool { return o.BuyerID == buyerID },
		fromStatus:       model.OrderStatusPending,
		toStatus:         model.OrderStatusCancelled,
		invalidStatusMsg: "Pesanan hanya dapat dibatalkan saat berstatus pending",
		restoreStock:     true,
	})
}

func (s *orderService) CompleteBuyerOrder(ctx context.Context, buyerID, orderID uint64) (*model.Order, error) {
	return s.transitionOrder(ctx, orderTransitionSpec{
		orderID:          orderID,
		isOwner:          func(o *model.Order) bool { return o.BuyerID == buyerID },
		fromStatus:       model.OrderStatusConfirmed,
		toStatus:         model.OrderStatusCompleted,
		invalidStatusMsg: "Pesanan hanya dapat diselesaikan saat berstatus confirmed",
		restoreStock:     false,
	})
}

func (s *orderService) ListSellerOrders(ctx context.Context, sellerID uint64, filter model.OrderFilter) (*model.OrderListResult, error) {
	filter.BuyerID = 0
	filter.SellerID = sellerID
	return s.listOrders(ctx, filter)
}

func (s *orderService) GetSellerOrderByID(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	order, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, apperror.NotFound("Pesanan tidak ditemukan")
	}
	if order.SellerID != sellerID {
		return nil, apperror.Forbidden("Anda tidak memiliki izin untuk mengakses pesanan ini")
	}
	return order, nil
}

func (s *orderService) ConfirmSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	return s.transitionOrder(ctx, orderTransitionSpec{
		orderID:          orderID,
		isOwner:          func(o *model.Order) bool { return o.SellerID == sellerID },
		fromStatus:       model.OrderStatusPending,
		toStatus:         model.OrderStatusConfirmed,
		invalidStatusMsg: "Pesanan hanya dapat dikonfirmasi saat berstatus pending",
		restoreStock:     false,
	})
}

func (s *orderService) RejectSellerOrder(ctx context.Context, sellerID, orderID uint64) (*model.Order, error) {
	return s.transitionOrder(ctx, orderTransitionSpec{
		orderID:          orderID,
		isOwner:          func(o *model.Order) bool { return o.SellerID == sellerID },
		fromStatus:       model.OrderStatusPending,
		toStatus:         model.OrderStatusRejected,
		invalidStatusMsg: "Pesanan hanya dapat ditolak saat berstatus pending",
		restoreStock:     true,
	})
}

func (s *orderService) listOrders(ctx context.Context, filter model.OrderFilter) (*model.OrderListResult, error) {
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)

	items, total, err := s.orders.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &model.OrderListResult{
		Items: items,
		Meta:  buildPaginationMeta(filter.Page, filter.Limit, total),
	}, nil
}

type orderTransitionSpec struct {
	orderID          uint64
	isOwner          func(*model.Order) bool
	fromStatus       model.OrderStatus
	toStatus         model.OrderStatus
	invalidStatusMsg string
	restoreStock     bool
}

func (s *orderService) transitionOrder(ctx context.Context, spec orderTransitionSpec) (*model.Order, error) {
	var result *model.Order

	err := s.orders.RunInTx(ctx, func(tx repository.OrderTx) error {
		order, err := tx.LockOrderByID(ctx, spec.orderID)
		if err != nil {
			return err
		}
		if order == nil {
			return apperror.NotFound("Pesanan tidak ditemukan")
		}
		if !spec.isOwner(order) {
			return apperror.Forbidden("Anda tidak memiliki izin untuk mengakses pesanan ini")
		}
		if order.Status != spec.fromStatus {
			return apperror.Conflict(spec.invalidStatusMsg)
		}

		if spec.restoreStock && len(order.Items) > 0 {
			qtyByProduct := make(map[uint64]int, len(order.Items))
			productIDs := make([]uint64, 0, len(order.Items))
			for _, item := range order.Items {
				if _, exists := qtyByProduct[item.ProductID]; !exists {
					productIDs = append(productIDs, item.ProductID)
				}
				qtyByProduct[item.ProductID] += item.Quantity
			}
			// Lock products in ascending ID order to avoid deadlocks with concurrent checkouts or cancellations.
			slices.Sort(productIDs)

			if err := tx.LockProductsByIDs(ctx, productIDs); err != nil {
				return err
			}
			for _, pid := range productIDs {
				if err := tx.RestoreProductStock(ctx, pid, qtyByProduct[pid]); err != nil {
					return err
				}
			}
		}

		if err := tx.UpdateOrderStatus(ctx, order.ID, spec.fromStatus, spec.toStatus); err != nil {
			return err
		}

		order.Status = spec.toStatus
		result = order
		return nil
	})
	if err != nil {
		return nil, err
	}

	updated, err := s.orders.FindByID(ctx, spec.orderID)
	if err != nil || updated == nil {
		return result, nil
	}
	return updated, nil
}
