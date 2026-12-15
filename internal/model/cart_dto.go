package model

import "time"

// AddCartItemRequest represents POST /api/v1/cart/items.
type AddCartItemRequest struct {
	ProductID uint64 `json:"product_id" validate:"required,gt=0"`
	Quantity  int    `json:"quantity" validate:"required,gt=0"`
}

// UpdateCartItemRequest represents PATCH /api/v1/cart/items/{id}.
type UpdateCartItemRequest struct {
	Quantity int `json:"quantity" validate:"required,gt=0"`
}

// CartItemResponse matches the CartItem schema in docs/openapi.yaml.
type CartItemResponse struct {
	ID        uint64    `json:"id"`
	BuyerID   uint64    `json:"buyer_id"`
	ProductID uint64    `json:"product_id"`
	Quantity  int       `json:"quantity"`
	Subtotal  int64     `json:"subtotal"`
	Product   Product   `json:"product"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CartSellerGroup groups cart items by seller with a per-seller subtotal.
type CartSellerGroup struct {
	SellerID   uint64             `json:"seller_id"`
	SellerName string             `json:"seller_name"`
	Subtotal   int64              `json:"subtotal"`
	Items      []CartItemResponse `json:"items"`
}

// CartResponse matches the Cart schema in docs/openapi.yaml.
type CartResponse struct {
	Groups     []CartSellerGroup `json:"groups"`
	TotalItems int               `json:"total_items"`
	TotalPrice int64             `json:"total_price"`
}
