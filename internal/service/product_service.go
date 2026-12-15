package service

import (
	"context"
	"io"
	"strings"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/storage"
	"github.com/mohyusfi/Panenin/internal/repository"
)

const (
	defaultPage  = 1
	defaultLimit = 10
	maxLimit     = 50
)

// ProductService defines business operations for catalog browsing and seller product management.
type ProductService interface {
	ListPublic(ctx context.Context, filter model.PublicProductFilter) (*model.ProductListResult, error)
	GetPublicByID(ctx context.Context, id uint64) (*model.Product, error)
	ListSellerProducts(ctx context.Context, sellerID uint64, filter model.SellerProductFilter) (*model.ProductListResult, error)
	Create(ctx context.Context, sellerID uint64, req model.CreateProductRequest) (*model.Product, error)
	Update(ctx context.Context, sellerID, productID uint64, req model.UpdateProductRequest) (*model.Product, error)
	Delete(ctx context.Context, sellerID, productID uint64) error
	UpdateStatus(ctx context.Context, sellerID, productID uint64, req model.SellerUpdateProductStatusRequest) (*model.Product, error)
	UploadImage(ctx context.Context, sellerID, productID uint64, file io.Reader) (*model.Product, error)
}

type productService struct {
	products repository.ProductRepository
	storage  storage.ImageStorage
}

func NewProductService(products repository.ProductRepository, imageStorage storage.ImageStorage) ProductService {
	return &productService{
		products: products,
		storage:  imageStorage,
	}
}

func (s *productService) ListPublic(ctx context.Context, filter model.PublicProductFilter) (*model.ProductListResult, error) {
	filter.Search = strings.TrimSpace(filter.Search)
	filter.Location = strings.TrimSpace(filter.Location)
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)
	if filter.Sort == "" {
		filter.Sort = model.SortNewest
	}

	items, total, err := s.products.ListPublic(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &model.ProductListResult{
		Items: items,
		Meta:  buildPaginationMeta(filter.Page, filter.Limit, total),
	}, nil
}

func (s *productService) GetPublicByID(ctx context.Context, id uint64) (*model.Product, error) {
	product, err := s.products.FindPublicByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, apperror.NotFound("Produk tidak ditemukan")
	}
	return product, nil
}

func (s *productService) ListSellerProducts(ctx context.Context, sellerID uint64, filter model.SellerProductFilter) (*model.ProductListResult, error) {
	filter.SellerID = sellerID
	filter.Search = strings.TrimSpace(filter.Search)
	filter.Page, filter.Limit = normalizePagination(filter.Page, filter.Limit)

	items, total, err := s.products.ListBySeller(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &model.ProductListResult{
		Items: items,
		Meta:  buildPaginationMeta(filter.Page, filter.Limit, total),
	}, nil
}

func (s *productService) Create(ctx context.Context, sellerID uint64, req model.CreateProductRequest) (*model.Product, error) {
	product := &model.Product{
		SellerID:    sellerID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Category:    model.ProductCategory(req.Category),
		Price:       *req.Price,
		Stock:       *req.Stock,
		Unit:        model.ProductUnit(req.Unit),
		Location:    strings.TrimSpace(req.Location),
		Status:      model.ProductStatusActive,
	}

	if err := s.products.Create(ctx, product); err != nil {
		return nil, err
	}
	return product, nil
}

func (s *productService) Update(ctx context.Context, sellerID, productID uint64, req model.UpdateProductRequest) (*model.Product, error) {
	product, err := s.findOwnedProduct(ctx, sellerID, productID)
	if err != nil {
		return nil, err
	}

	product.Name = strings.TrimSpace(req.Name)
	product.Description = strings.TrimSpace(req.Description)
	product.Category = model.ProductCategory(req.Category)
	product.Price = *req.Price
	product.Stock = *req.Stock
	product.Unit = model.ProductUnit(req.Unit)
	product.Location = strings.TrimSpace(req.Location)

	if err := s.products.Update(ctx, product); err != nil {
		return nil, err
	}
	updated, err := s.products.FindByID(ctx, productID)
	if err != nil || updated == nil {
		return product, nil
	}
	return updated, nil
}

func (s *productService) Delete(ctx context.Context, sellerID, productID uint64) error {
	if _, err := s.findOwnedProduct(ctx, sellerID, productID); err != nil {
		return err
	}
	return s.products.SoftDelete(ctx, productID)
}

func (s *productService) UpdateStatus(ctx context.Context, sellerID, productID uint64, req model.SellerUpdateProductStatusRequest) (*model.Product, error) {
	product, err := s.findOwnedProduct(ctx, sellerID, productID)
	if err != nil {
		return nil, err
	}

	// Seller cannot unlock a product suspended by an Admin.
	if product.Status == model.ProductStatusSuspended {
		return nil, apperror.Forbidden("Produk sedang dinonaktifkan (suspended) oleh Admin dan tidak dapat diubah")
	}

	targetStatus := model.ProductStatus(req.Status)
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

func (s *productService) UploadImage(ctx context.Context, sellerID, productID uint64, file io.Reader) (*model.Product, error) {
	product, err := s.findOwnedProduct(ctx, sellerID, productID)
	if err != nil {
		return nil, err
	}

	var oldImagePath string
	if product.ImagePath != nil {
		oldImagePath = *product.ImagePath
	}

	newPublicPath, err := s.storage.SaveProductImage(file)
	if err != nil {
		return nil, err
	}

	if err := s.products.UpdateImagePath(ctx, productID, newPublicPath); err != nil {
		_ = s.storage.DeleteByPublicPath(newPublicPath)
		return nil, err
	}

	if oldImagePath != "" && oldImagePath != newPublicPath {
		_ = s.storage.DeleteByPublicPath(oldImagePath)
	}

	updated, err := s.products.FindByID(ctx, productID)
	if err != nil || updated == nil {
		product.ImagePath = &newPublicPath
		return product, nil
	}
	return updated, nil
}

func (s *productService) findOwnedProduct(ctx context.Context, sellerID, productID uint64) (*model.Product, error) {
	product, err := s.products.FindByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, apperror.NotFound("Produk tidak ditemukan")
	}
	if product.SellerID != sellerID {
		return nil, apperror.Forbidden("Anda tidak memiliki izin untuk mengakses produk ini")
	}
	return product, nil
}

func normalizePagination(page, limit int) (int, int) {
	if page < 1 {
		page = defaultPage
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

func buildPaginationMeta(page, limit int, total int64) response.PaginationMeta {
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		TotalItems: total,
		TotalPages: totalPages,
	}
}
