package model

import "strings"

// CheckoutRequest represents POST /api/v1/checkout.
type CheckoutRequest struct {
	ShippingAddress string   `json:"shipping_address" validate:"required,min=5"`
	Notes           *string  `json:"notes"`
	CartItemIDs     []uint64 `json:"cart_item_ids" validate:"omitempty,dive,gt=0"`
}

func (r *CheckoutRequest) Normalize() {
	r.ShippingAddress = strings.TrimSpace(r.ShippingAddress)
	if r.Notes != nil {
		trimmed := strings.TrimSpace(*r.Notes)
		if trimmed == "" {
			r.Notes = nil
		} else {
			r.Notes = &trimmed
		}
	}
}
