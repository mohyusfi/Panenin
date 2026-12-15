package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
)

// ProductRepository defines persistence operations for products.
type ProductRepository interface {
	Create(ctx context.Context, product *model.Product) error
	FindByID(ctx context.Context, id uint64) (*model.Product, error)
	FindPublicByID(ctx context.Context, id uint64) (*model.Product, error)
	ListPublic(ctx context.Context, filter model.PublicProductFilter) ([]model.Product, int64, error)
	ListBySeller(ctx context.Context, filter model.SellerProductFilter) ([]model.Product, int64, error)
	ListAdmin(ctx context.Context, filter model.AdminProductFilter) ([]model.Product, int64, error)
	Update(ctx context.Context, product *model.Product) error
	SoftDelete(ctx context.Context, id uint64) error
	UpdateStatus(ctx context.Context, id uint64, status model.ProductStatus) error
	UpdateImagePath(ctx context.Context, id uint64, imagePath string) error
}

type productRepository struct {
	db *gorm.DB
}

func NewProductRepository(db *gorm.DB) ProductRepository {
	return &productRepository{db: db}
}

func (r *productRepository) Create(ctx context.Context, product *model.Product) error {
	if err := r.db.WithContext(ctx).Create(product).Error; err != nil {
		return apperror.Internal("Gagal menyimpan produk baru", err)
	}
	return nil
}

func (r *productRepository) FindByID(ctx context.Context, id uint64) (*model.Product, error) {
	var product model.Product
	err := r.db.WithContext(ctx).First(&product, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal("Gagal mengambil data produk", err)
	}
	return &product, nil
}

func (r *productRepository) FindPublicByID(ctx context.Context, id uint64) (*model.Product, error) {
	var product model.Product
	err := r.db.WithContext(ctx).
		Where("id = ? AND status = ?", id, model.ProductStatusActive).
		First(&product).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal("Gagal mengambil detail produk", err)
	}
	return &product, nil
}

func (r *productRepository) ListPublic(ctx context.Context, filter model.PublicProductFilter) ([]model.Product, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Product{}).
		Where("status = ?", model.ProductStatusActive)

	if filter.Category != "" {
		q = q.Where("category = ?", filter.Category)
	}
	if filter.Location != "" {
		pattern := "%" + escapeLike(filter.Location) + "%"
		q = q.Where("location LIKE ? ESCAPE '\\\\'", pattern)
	}
	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		q = q.Where("(name LIKE ? ESCAPE '\\\\' OR description LIKE ? ESCAPE '\\\\')", pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal menghitung daftar produk", err)
	}

	orderClause := "created_at DESC, id DESC"
	switch filter.Sort {
	case model.SortPriceAsc:
		orderClause = "price ASC, id DESC"
	case model.SortPriceDesc:
		orderClause = "price DESC, id DESC"
	}

	items := make([]model.Product, 0)
	offset := (filter.Page - 1) * filter.Limit
	if err := q.Order(orderClause).Limit(filter.Limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal mengambil daftar produk", err)
	}

	return items, total, nil
}

func (r *productRepository) ListBySeller(ctx context.Context, filter model.SellerProductFilter) ([]model.Product, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Product{}).
		Where("seller_id = ?", filter.SellerID)

	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.Category != "" {
		q = q.Where("category = ?", filter.Category)
	}
	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		q = q.Where("(name LIKE ? ESCAPE '\\\\' OR description LIKE ? ESCAPE '\\\\')", pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal menghitung produk seller", err)
	}

	items := make([]model.Product, 0)
	offset := (filter.Page - 1) * filter.Limit
	if err := q.Order("created_at DESC, id DESC").Limit(filter.Limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal mengambil daftar produk seller", err)
	}

	return items, total, nil
}

func (r *productRepository) ListAdmin(ctx context.Context, filter model.AdminProductFilter) ([]model.Product, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Product{})

	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.Category != "" {
		q = q.Where("category = ?", filter.Category)
	}
	if filter.SellerID > 0 {
		q = q.Where("seller_id = ?", filter.SellerID)
	}
	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		q = q.Where("(name LIKE ? ESCAPE '\\\\' OR description LIKE ? ESCAPE '\\\\')", pattern, pattern)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal menghitung daftar produk", err)
	}

	items := make([]model.Product, 0)
	offset := (filter.Page - 1) * filter.Limit
	if err := q.Order("created_at DESC, id DESC").Limit(filter.Limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal mengambil daftar produk", err)
	}

	return items, total, nil
}

func (r *productRepository) Update(ctx context.Context, product *model.Product) error {
	res := r.db.WithContext(ctx).Model(product).
		Select("name", "description", "category", "price", "stock", "unit", "location").
		Updates(map[string]any{
			"name":        product.Name,
			"description": product.Description,
			"category":    product.Category,
			"price":       product.Price,
			"stock":       product.Stock,
			"unit":        product.Unit,
			"location":    product.Location,
		})
	if res.Error != nil {
		return apperror.Internal("Gagal memperbarui data produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	return nil
}

func (r *productRepository) SoftDelete(ctx context.Context, id uint64) error {
	res := r.db.WithContext(ctx).Delete(&model.Product{}, id)
	if res.Error != nil {
		return apperror.Internal("Gagal menghapus produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	return nil
}

func (r *productRepository) UpdateStatus(ctx context.Context, id uint64, status model.ProductStatus) error {
	res := r.db.WithContext(ctx).Model(&model.Product{}).
		Where("id = ?", id).
		Update("status", status)
	if res.Error != nil {
		return apperror.Internal("Gagal memperbarui status produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	return nil
}

func (r *productRepository) UpdateImagePath(ctx context.Context, id uint64, imagePath string) error {
	res := r.db.WithContext(ctx).Model(&model.Product{}).
		Where("id = ?", id).
		Update("image_path", imagePath)
	if res.Error != nil {
		return apperror.Internal("Gagal memperbarui gambar produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	return nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
