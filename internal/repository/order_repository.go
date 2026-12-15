package repository

import (
	"context"
	"errors"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OrderTx defines transactional persistence operations for order lifecycle transitions.
type OrderTx interface {
	LockOrderByID(ctx context.Context, orderID uint64) (*model.Order, error)
	LockProductsByIDs(ctx context.Context, productIDs []uint64) error
	RestoreProductStock(ctx context.Context, productID uint64, quantity int) error
	UpdateOrderStatus(ctx context.Context, orderID uint64, fromStatus, toStatus model.OrderStatus) error
}

// OrderRepository defines persistence operations for querying and updating orders.
type OrderRepository interface {
	List(ctx context.Context, filter model.OrderFilter) ([]model.Order, int64, error)
	FindByID(ctx context.Context, orderID uint64) (*model.Order, error)
	RunInTx(ctx context.Context, fn func(tx OrderTx) error) error
}

type orderRepository struct {
	db *gorm.DB
}

func NewOrderRepository(db *gorm.DB) OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) List(ctx context.Context, filter model.OrderFilter) ([]model.Order, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Order{})

	if filter.BuyerID > 0 {
		q = q.Where("buyer_id = ?", filter.BuyerID)
	}
	if filter.SellerID > 0 {
		q = q.Where("seller_id = ?", filter.SellerID)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, apperror.Internal("Gagal menghitung daftar pesanan", err)
	}

	orders := make([]model.Order, 0)
	offset := (filter.Page - 1) * filter.Limit
	err := q.Preload("Items", func(db *gorm.DB) *gorm.DB {
		return db.Order("id ASC")
	}).
		Order("created_at DESC, id DESC").
		Limit(filter.Limit).
		Offset(offset).
		Find(&orders).Error
	if err != nil {
		return nil, 0, apperror.Internal("Gagal mengambil daftar pesanan", err)
	}

	for i := range orders {
		if orders[i].Items == nil {
			orders[i].Items = []model.OrderItem{}
		}
	}

	return orders, total, nil
}

func (r *orderRepository) FindByID(ctx context.Context, orderID uint64) (*model.Order, error) {
	var order model.Order
	err := r.db.WithContext(ctx).
		Preload("Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		First(&order, orderID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal("Gagal mengambil detail pesanan", err)
	}
	if order.Items == nil {
		order.Items = []model.OrderItem{}
	}
	return &order, nil
}

func (r *orderRepository) RunInTx(ctx context.Context, fn func(tx OrderTx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&orderTx{tx: tx})
	})
}

type orderTx struct {
	tx *gorm.DB
}

func (t *orderTx) LockOrderByID(ctx context.Context, orderID uint64) (*model.Order, error) {
	var order model.Order
	err := t.tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Items", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		First(&order, orderID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal("Gagal mengunci data pesanan", err)
	}
	if order.Items == nil {
		order.Items = []model.OrderItem{}
	}
	return &order, nil
}

func (t *orderTx) LockProductsByIDs(ctx context.Context, productIDs []uint64) error {
	if len(productIDs) == 0 {
		return nil
	}
	products := make([]model.Product, 0, len(productIDs))
	err := t.tx.WithContext(ctx).
		Unscoped().
		Select("id").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", productIDs).
		Order("id ASC").
		Find(&products).Error
	if err != nil {
		return apperror.Internal("Gagal mengunci data produk", err)
	}
	return nil
}

func (t *orderTx) RestoreProductStock(ctx context.Context, productID uint64, quantity int) error {
	res := t.tx.WithContext(ctx).
		Unscoped().
		Model(&model.Product{}).
		Where("id = ?", productID).
		UpdateColumn("stock", gorm.Expr("stock + ?", quantity))
	if res.Error != nil {
		return apperror.Internal("Gagal mengembalikan stok produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("Produk pada pesanan tidak ditemukan")
	}
	return nil
}

func (t *orderTx) UpdateOrderStatus(ctx context.Context, orderID uint64, fromStatus, toStatus model.OrderStatus) error {
	res := t.tx.WithContext(ctx).Model(&model.Order{}).
		Where("id = ? AND status = ?", orderID, fromStatus).
		Update("status", toStatus)
	if res.Error != nil {
		return apperror.Internal("Gagal memperbarui status pesanan", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.Conflict("Status pesanan telah berubah dan tidak dapat diproses")
	}
	return nil
}
