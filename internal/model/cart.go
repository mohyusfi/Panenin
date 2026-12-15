package model

import "time"

// CartItem represents a product entry in a buyer's shopping cart.
type CartItem struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	BuyerID   uint64    `gorm:"not null;uniqueIndex:uk_cart_items_buyer_product;index:idx_cart_items_buyer_id" json:"buyer_id"`
	ProductID uint64    `gorm:"not null;uniqueIndex:uk_cart_items_buyer_product;index:idx_cart_items_product_id" json:"product_id"`
	Quantity  int       `gorm:"not null" json:"quantity"`
	Product   Product   `gorm:"foreignKey:ProductID" json:"product"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (CartItem) TableName() string {
	return "cart_items"
}
