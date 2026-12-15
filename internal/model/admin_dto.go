package model

import (
	"strings"

	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

// AdminUpdateProductStatusRequest represents PATCH /api/v1/admin/products/{id}/status.
type AdminUpdateProductStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=active suspended"`
}

func (r *AdminUpdateProductStatusRequest) Normalize() {
	r.Status = strings.TrimSpace(r.Status)
}

// AdminProductFilter defines query parameters for GET /api/v1/admin/products.
type AdminProductFilter struct {
	Status   ProductStatus
	Category ProductCategory
	SellerID uint64
	Search   string
	Page     int
	Limit    int
}

// AdminUserFilter defines query parameters for GET /api/v1/admin/users.
type AdminUserFilter struct {
	Role  UserRole
	Page  int
	Limit int
}

// UserListResult wraps paginated users and pagination metadata.
type UserListResult struct {
	Items []User
	Meta  response.PaginationMeta
}
