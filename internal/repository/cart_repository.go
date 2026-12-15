package repository

import (
	"context"
	"errors"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CartRepository defines persistence operations for buyer shopping carts.
type CartRepository interface {
	ListByBuyer(ctx context.Context, buyerID uint64) ([]model.CartItem, error)
	FindByID(ctx context.Context, id uint64) (*model.CartItem, error)
	AddOrIncrement(ctx context.Context, buyerID, productID uint64, quantity int) (*model.CartItem, error)
	UpdateQuantity(ctx context.Context, id uint64, quantity int) error
	Delete(ctx context.Context, id uint64) error
}

type cartRepository struct {
	db *gorm.DB
}

func NewCartRepository(db *gorm.DB) CartRepository {
	return &cartRepository{db: db}
}

func (r *cartRepository) ListByBuyer(ctx context.Context, buyerID uint64) ([]model.CartItem, error) {
	items := make([]model.CartItem, 0)
	err := r.db.WithContext(ctx).
		Preload("Product", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped()
		}).
		Preload("Product.Seller").
		Where("buyer_id = ?", buyerID).
		Order("created_at ASC, id ASC").
		Find(&items).Error
	if err != nil {
		return nil, apperror.Internal("Gagal mengambil isi keranjang", err)
	}
	return items, nil
}

func (r *cartRepository) FindByID(ctx context.Context, id uint64) (*model.CartItem, error) {
	var item model.CartItem
	err := r.db.WithContext(ctx).
		Preload("Product", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped()
		}).
		First(&item, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal("Gagal mengambil item keranjang", err)
	}
	return &item, nil
}

func (r *cartRepository) AddOrIncrement(ctx context.Context, buyerID, productID uint64, quantity int) (*model.CartItem, error) {
	var result model.CartItem

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var product model.Product
		err := tx.Unscoped().
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", productID).
			First(&product).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.NotFound("Produk tidak ditemukan")
		}
		if err != nil {
			return apperror.Internal("Gagal mengambil data produk", err)
		}

		if product.DeletedAt.Valid || product.Status != model.ProductStatusActive {
			return apperror.Conflict("Produk tidak tersedia untuk ditambahkan ke keranjang")
		}

		var existing model.CartItem
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("buyer_id = ? AND product_id = ?", buyerID, productID).
			First(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.Internal("Gagal memeriksa keranjang", err)
		}

		if errors.Is(err, gorm.ErrRecordNotFound) {
			if product.Stock < quantity {
				return apperror.Conflict("Stok produk tidak mencukupi")
			}

			result = model.CartItem{
				BuyerID:   buyerID,
				ProductID: productID,
				Quantity:  quantity,
			}
			if err := tx.Create(&result).Error; err != nil {
				return apperror.Internal("Gagal menambahkan produk ke keranjang", err)
			}
			result.Product = product
			return nil
		}

		newQty := existing.Quantity + quantity
		if product.Stock < newQty {
			return apperror.Conflict("Stok produk tidak mencukupi untuk jumlah total di keranjang")
		}

		if err := tx.Model(&model.CartItem{}).
			Where("id = ?", existing.ID).
			Update("quantity", newQty).Error; err != nil {
			return apperror.Internal("Gagal memperbarui jumlah item keranjang", err)
		}

		if err := tx.First(&result, existing.ID).Error; err != nil {
			return apperror.Internal("Gagal memuat ulang item keranjang", err)
		}
		result.Product = product
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (r *cartRepository) UpdateQuantity(ctx context.Context, id uint64, quantity int) error {
	res := r.db.WithContext(ctx).Model(&model.CartItem{}).
		Where("id = ?", id).
		Update("quantity", quantity)
	if res.Error != nil {
		return apperror.Internal("Gagal memperbarui jumlah item keranjang", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Item keranjang tidak ditemukan")
	}
	return nil
}

func (r *cartRepository) Delete(ctx context.Context, id uint64) error {
	res := r.db.WithContext(ctx).Delete(&model.CartItem{}, id)
	if res.Error != nil {
		return apperror.Internal("Gagal menghapus item keranjang", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Item keranjang tidak ditemukan")
	}
	return nil
}
