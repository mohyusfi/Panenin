package repository

import (
	"context"
	"errors"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrOrderCodeCollision indicates a unique constraint violation on orders.order_code.
var ErrOrderCodeCollision = errors.New("order code collision")

// CheckoutTx defines transactional persistence operations executed during checkout.
type CheckoutTx interface {
	LockCartItems(ctx context.Context, buyerID uint64, itemIDs []uint64) ([]model.CartItem, error)
	LockProductsByIDs(ctx context.Context, productIDs []uint64) ([]model.Product, error)
	DeductProductStock(ctx context.Context, productID uint64, quantity int) error
	CreateOrder(ctx context.Context, order *model.Order) error
	DeleteCartItems(ctx context.Context, buyerID uint64, itemIDs []uint64) error
}

// CheckoutStore runs checkout operations inside a single database transaction.
type CheckoutStore interface {
	RunInTx(ctx context.Context, fn func(tx CheckoutTx) error) error
}

type checkoutStore struct {
	db *gorm.DB
}

func NewCheckoutStore(db *gorm.DB) CheckoutStore {
	return &checkoutStore{db: db}
}

func (s *checkoutStore) RunInTx(ctx context.Context, fn func(tx CheckoutTx) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&checkoutTx{tx: tx})
	})
}

type checkoutTx struct {
	tx *gorm.DB
}

func (t *checkoutTx) LockCartItems(ctx context.Context, buyerID uint64, itemIDs []uint64) ([]model.CartItem, error) {
	q := t.tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("buyer_id = ?", buyerID)
	if len(itemIDs) > 0 {
		q = q.Where("id IN ?", itemIDs)
	}

	items := make([]model.CartItem, 0)
	if err := q.Order("id ASC").Find(&items).Error; err != nil {
		return nil, apperror.Internal("Gagal mengunci item keranjang", err)
	}
	return items, nil
}

func (t *checkoutTx) LockProductsByIDs(ctx context.Context, productIDs []uint64) ([]model.Product, error) {
	products := make([]model.Product, 0)
	if len(productIDs) == 0 {
		return products, nil
	}

	err := t.tx.WithContext(ctx).
		Unscoped().
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", productIDs).
		Order("id ASC").
		Find(&products).Error
	if err != nil {
		return nil, apperror.Internal("Gagal mengunci data produk", err)
	}
	return products, nil
}

func (t *checkoutTx) DeductProductStock(ctx context.Context, productID uint64, quantity int) error {
	res := t.tx.WithContext(ctx).Model(&model.Product{}).
		Where("id = ? AND stock >= ?", productID, quantity).
		UpdateColumn("stock", gorm.Expr("stock - ?", quantity))
	if res.Error != nil {
		return apperror.Internal("Gagal memotong stok produk", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.Conflict("Stok produk tidak mencukupi")
	}
	return nil
}

func (t *checkoutTx) CreateOrder(ctx context.Context, order *model.Order) error {
	if err := t.tx.WithContext(ctx).Create(order).Error; err != nil {
		if isDuplicateEntryError(err) {
			return ErrOrderCodeCollision
		}
		return apperror.Internal("Gagal membuat pesanan", err)
	}
	return nil
}

func (t *checkoutTx) DeleteCartItems(ctx context.Context, buyerID uint64, itemIDs []uint64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	if err := t.tx.WithContext(ctx).
		Where("buyer_id = ? AND id IN ?", buyerID, itemIDs).
		Delete(&model.CartItem{}).Error; err != nil {
		return apperror.Internal("Gagal menghapus item keranjang setelah checkout", err)
	}
	return nil
}
