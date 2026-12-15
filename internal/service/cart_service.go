package service

import (
	"context"
	"slices"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

// CartService defines business operations for managing a buyer's shopping cart.
type CartService interface {
	GetCart(ctx context.Context, buyerID uint64) (*model.CartResponse, error)
	AddItem(ctx context.Context, buyerID uint64, req model.AddCartItemRequest) (*model.CartItemResponse, error)
	UpdateItem(ctx context.Context, buyerID, itemID uint64, req model.UpdateCartItemRequest) (*model.CartItemResponse, error)
	DeleteItem(ctx context.Context, buyerID, itemID uint64) error
}

type cartService struct {
	carts repository.CartRepository
}

func NewCartService(carts repository.CartRepository) CartService {
	return &cartService{carts: carts}
}

func (s *cartService) GetCart(ctx context.Context, buyerID uint64) (*model.CartResponse, error) {
	items, err := s.carts.ListByBuyer(ctx, buyerID)
	if err != nil {
		return nil, err
	}

	groupMap := make(map[uint64]*model.CartSellerGroup)
	sellerIDs := make([]uint64, 0)
	var totalPrice int64

	for _, item := range items {
		itemResp := toCartItemResponse(item)
		sellerID := item.Product.SellerID
		group, exists := groupMap[sellerID]
		if !exists {
			sellerName := ""
			if item.Product.Seller != nil {
				sellerName = item.Product.Seller.Name
			}
			group = &model.CartSellerGroup{
				SellerID:   sellerID,
				SellerName: sellerName,
				Items:      make([]model.CartItemResponse, 0),
			}
			groupMap[sellerID] = group
			sellerIDs = append(sellerIDs, sellerID)
		}

		group.Items = append(group.Items, itemResp)
		group.Subtotal += itemResp.Subtotal
		totalPrice += itemResp.Subtotal
	}

	slices.Sort(sellerIDs)
	groups := make([]model.CartSellerGroup, 0, len(sellerIDs))
	for _, sid := range sellerIDs {
		groups = append(groups, *groupMap[sid])
	}

	return &model.CartResponse{
		Groups:     groups,
		TotalItems: len(items),
		TotalPrice: totalPrice,
	}, nil
}

func (s *cartService) AddItem(ctx context.Context, buyerID uint64, req model.AddCartItemRequest) (*model.CartItemResponse, error) {
	item, err := s.carts.AddOrIncrement(ctx, buyerID, req.ProductID, req.Quantity)
	if err != nil {
		return nil, err
	}

	resp := toCartItemResponse(*item)
	return &resp, nil
}

func (s *cartService) UpdateItem(ctx context.Context, buyerID, itemID uint64, req model.UpdateCartItemRequest) (*model.CartItemResponse, error) {
	item, err := s.findOwnedItem(ctx, buyerID, itemID)
	if err != nil {
		return nil, err
	}

	if item.Product.DeletedAt.Valid || item.Product.Status != model.ProductStatusActive {
		return nil, apperror.Conflict("Produk tidak tersedia atau tidak aktif")
	}
	if item.Product.Stock < req.Quantity {
		return nil, apperror.Conflict("Stok produk tidak mencukupi")
	}

	if err := s.carts.UpdateQuantity(ctx, itemID, req.Quantity); err != nil {
		return nil, err
	}

	updated, err := s.carts.FindByID(ctx, itemID)
	if err != nil || updated == nil {
		item.Quantity = req.Quantity
		resp := toCartItemResponse(*item)
		return &resp, nil
	}

	resp := toCartItemResponse(*updated)
	return &resp, nil
}

func (s *cartService) DeleteItem(ctx context.Context, buyerID, itemID uint64) error {
	if _, err := s.findOwnedItem(ctx, buyerID, itemID); err != nil {
		return err
	}
	return s.carts.Delete(ctx, itemID)
}

func (s *cartService) findOwnedItem(ctx context.Context, buyerID, itemID uint64) (*model.CartItem, error) {
	item, err := s.carts.FindByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, apperror.NotFound("Item keranjang tidak ditemukan")
	}
	if item.BuyerID != buyerID {
		return nil, apperror.Forbidden("Anda tidak memiliki izin untuk mengakses item keranjang ini")
	}
	return item, nil
}

func toCartItemResponse(item model.CartItem) model.CartItemResponse {
	return model.CartItemResponse{
		ID:        item.ID,
		BuyerID:   item.BuyerID,
		ProductID: item.ProductID,
		Quantity:  item.Quantity,
		Subtotal:  item.Product.Price * int64(item.Quantity),
		Product:   item.Product,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
