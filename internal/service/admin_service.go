package service

import (
	"context"
	"strings"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/repository"
)

// AdminService defines read-only monitoring and product moderation operations for Admin.
type AdminService interface {
	ListProducts(ctx context.Context, filter model.AdminProductFilter) (*model.ProductListResult, error)
	UpdateProductStatus(ctx context.Context, productID uint64, req model.AdminUpdateProductStatusRequest) (*model.Product, error)
	ListUsers(ctx context.Context, filter model.AdminUserFilter) (*model.UserListResult, error)
	ListOrders(ctx context.Context, filter model.OrderFilter) (*model.OrderListResult, error)
}

type adminService struct {
	products repository.ProductRepository
	users    repository.UserRepository
	orders   repository.OrderRepository
}

func NewAdminService(
	products repository.ProductRepository,
	users repository.UserRepository,
	orders repository.OrderRepository,
) AdminService {
	return &adminService{
		products: products,
		users:    users,
		orders:   orders,
	}
}

func (s *adminService) ListProducts(ctx context.Context, filter model.AdminProductFilter) (*model.ProductListResult, error) {
	filter.Search = strings.TrimSpace(filter.Search)
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)

	items, total, err := s.products.ListAdmin(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &model.ProductListResult{
		Items: items,
		Meta:  buildPaginationMeta(filter.Page, filter.Limit, total),
	}, nil
}

func (s *adminService) UpdateProductStatus(ctx context.Context, productID uint64, req model.AdminUpdateProductStatusRequest) (*model.Product, error) {
	product, err := s.products.FindByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, apperror.NotFound("Produk tidak ditemukan")
	}

	targetStatus := model.ProductStatus(req.Status)
	if targetStatus != model.ProductStatusActive && targetStatus != model.ProductStatusSuspended {
		return nil, apperror.Unprocessable("Validasi input gagal", map[string]string{
			"status": "status harus salah satu dari: active, suspended",
		})
	}

	if product.Status != targetStatus {
		if err := s.products.UpdateStatus(ctx, productID, targetStatus); err != nil {
			return nil, err
		}
	}

	updated, err := s.products.FindByID(ctx, productID)
	if err != nil || updated == nil {
		product.Status = targetStatus
		return product, nil
	}
	return updated, nil
}

func (s *adminService) ListUsers(ctx context.Context, filter model.AdminUserFilter) (*model.UserListResult, error) {
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)

	items, total, err := s.users.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &model.UserListResult{
		Items: items,
		Meta:  buildPaginationMeta(filter.Page, filter.Limit, total),
	}, nil
}

func (s *adminService) ListOrders(ctx context.Context, filter model.OrderFilter) (*model.OrderListResult, error) {
	filter.BuyerID = 0
	filter.SellerID = 0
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
