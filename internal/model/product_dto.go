package model

import (
	"strings"

	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

// CreateProductRequest represents the JSON payload for POST /api/v1/products.
type CreateProductRequest struct {
	Name        string `json:"name" validate:"required,min=2,max=150"`
	Description string `json:"description" validate:"required"`
	Category    string `json:"category" validate:"required,oneof=sayur buah beras rempah palawija lainnya"`
	Price       *int64 `json:"price" validate:"required,gt=0"`
	Stock       *int   `json:"stock" validate:"required,gte=0"`
	Unit        string `json:"unit" validate:"required,oneof=kg gram ikat karung ton pcs"`
	Location    string `json:"location" validate:"required,max=255"`
}

func (r *CreateProductRequest) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Description = strings.TrimSpace(r.Description)
	r.Category = strings.TrimSpace(r.Category)
	r.Unit = strings.TrimSpace(r.Unit)
	r.Location = strings.TrimSpace(r.Location)
}

// UpdateProductRequest represents the JSON payload for PUT /api/v1/products/{id}.
type UpdateProductRequest struct {
	Name        string `json:"name" validate:"required,min=2,max=150"`
	Description string `json:"description" validate:"required"`
	Category    string `json:"category" validate:"required,oneof=sayur buah beras rempah palawija lainnya"`
	Price       *int64 `json:"price" validate:"required,gt=0"`
	Stock       *int   `json:"stock" validate:"required,gte=0"`
	Unit        string `json:"unit" validate:"required,oneof=kg gram ikat karung ton pcs"`
	Location    string `json:"location" validate:"required,max=255"`
}

func (r *UpdateProductRequest) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Description = strings.TrimSpace(r.Description)
	r.Category = strings.TrimSpace(r.Category)
	r.Unit = strings.TrimSpace(r.Unit)
	r.Location = strings.TrimSpace(r.Location)
}

// SellerUpdateProductStatusRequest represents PATCH /api/v1/products/{id}/status.
type SellerUpdateProductStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=active inactive"`
}

func (r *SellerUpdateProductStatusRequest) Normalize() {
	r.Status = strings.TrimSpace(r.Status)
}

// PublicProductFilter defines query parameters for GET /api/v1/products.
type PublicProductFilter struct {
	Search   string
	Category ProductCategory
	Location string
	Sort     ProductSort
	Page     int
	Limit    int
}

// SellerProductFilter defines query parameters for GET /api/v1/seller/products.
type SellerProductFilter struct {
	SellerID uint64
	Status   ProductStatus
	Category ProductCategory
	Search   string
	Page     int
	Limit    int
}

// ProductListResult wraps paginated products and pagination metadata.
type ProductListResult struct {
	Items []Product
	Meta  response.PaginationMeta
}
