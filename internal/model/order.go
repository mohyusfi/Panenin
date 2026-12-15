package model

import "time"

// OrderStatus defines the lifecycle states of an order.
type OrderStatus string

const (
	OrderStatusPending   OrderStatus = "pending"
	OrderStatusConfirmed OrderStatus = "confirmed"
	OrderStatusRejected  OrderStatus = "rejected"
	OrderStatusCancelled OrderStatus = "cancelled"
	OrderStatusCompleted OrderStatus = "completed"
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusPending, OrderStatusConfirmed, OrderStatusRejected, OrderStatusCancelled, OrderStatusCompleted:
		return true
	default:
		return false
	}
}

// Order represents a per-seller purchase order created during checkout.
type Order struct {
	ID              uint64      `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderCode       string      `gorm:"size:32;not null;uniqueIndex:uk_orders_order_code" json:"order_code"`
	BuyerID         uint64      `gorm:"not null;index:idx_orders_buyer_id" json:"buyer_id"`
	SellerID        uint64      `gorm:"not null;index:idx_orders_seller_id" json:"seller_id"`
	TotalPrice      int64       `gorm:"not null" json:"total_price"`
	ShippingAddress string      `gorm:"type:text;not null" json:"shipping_address"`
	Notes           *string     `gorm:"type:text" json:"notes"`
	Status          OrderStatus `gorm:"type:enum('pending','confirmed','rejected','cancelled','completed');not null;default:'pending';index:idx_orders_status" json:"status"`
	Items           []OrderItem `gorm:"foreignKey:OrderID" json:"items"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

func (Order) TableName() string {
	return "orders"
}

// OrderItem stores an immutable product snapshot at the time of checkout.
type OrderItem struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderID     uint64 `gorm:"not null;index:idx_order_items_order_id" json:"order_id"`
	ProductID   uint64 `gorm:"not null;index:idx_order_items_product_id" json:"product_id"`
	ProductName string `gorm:"size:150;not null" json:"product_name"`
	Unit        string `gorm:"size:20;not null" json:"unit"`
	UnitPrice   int64  `gorm:"not null" json:"unit_price"`
	Quantity    int    `gorm:"not null" json:"quantity"`
	Subtotal    int64  `gorm:"not null" json:"subtotal"`
}

func (OrderItem) TableName() string {
	return "order_items"
}
