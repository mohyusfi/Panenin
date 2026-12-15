package model

import (
	"time"

	"gorm.io/gorm"
)

// ProductCategory defines supported agricultural product categories.
type ProductCategory string

const (
	CategorySayur    ProductCategory = "sayur"
	CategoryBuah     ProductCategory = "buah"
	CategoryBeras    ProductCategory = "beras"
	CategoryRempah   ProductCategory = "rempah"
	CategoryPalawija ProductCategory = "palawija"
	CategoryLainnya  ProductCategory = "lainnya"
)

func (c ProductCategory) IsValid() bool {
	switch c {
	case CategorySayur, CategoryBuah, CategoryBeras, CategoryRempah, CategoryPalawija, CategoryLainnya:
		return true
	default:
		return false
	}
}

// ProductUnit defines supported measurement units for agricultural products.
type ProductUnit string

const (
	UnitKg     ProductUnit = "kg"
	UnitGram   ProductUnit = "gram"
	UnitIkat   ProductUnit = "ikat"
	UnitKarung ProductUnit = "karung"
	UnitTon    ProductUnit = "ton"
	UnitPcs    ProductUnit = "pcs"
)

func (u ProductUnit) IsValid() bool {
	switch u {
	case UnitKg, UnitGram, UnitIkat, UnitKarung, UnitTon, UnitPcs:
		return true
	default:
		return false
	}
}

// ProductStatus defines the 3 moderation/visibility states of a product.
type ProductStatus string

const (
	ProductStatusActive    ProductStatus = "active"
	ProductStatusInactive  ProductStatus = "inactive"
	ProductStatusSuspended ProductStatus = "suspended"
)

func (s ProductStatus) IsValid() bool {
	switch s {
	case ProductStatusActive, ProductStatusInactive, ProductStatusSuspended:
		return true
	default:
		return false
	}
}

// ProductSort defines supported catalog sorting modes.
type ProductSort string

const (
	SortNewest    ProductSort = "newest"
	SortPriceAsc  ProductSort = "price_asc"
	SortPriceDesc ProductSort = "price_desc"
)

func (s ProductSort) IsValid() bool {
	switch s {
	case SortNewest, SortPriceAsc, SortPriceDesc:
		return true
	default:
		return false
	}
}

// Product represents an agricultural harvest listing owned by a seller.
type Product struct {
	ID          uint64          `gorm:"primaryKey;autoIncrement" json:"id"`
	SellerID    uint64          `gorm:"not null;index:idx_products_seller_id" json:"seller_id"`
	Name        string          `gorm:"size:150;not null" json:"name"`
	Description string          `gorm:"type:text;not null" json:"description"`
	Category    ProductCategory `gorm:"type:enum('sayur','buah','beras','rempah','palawija','lainnya');not null" json:"category"`
	Price       int64           `gorm:"not null" json:"price"`
	Stock       int             `gorm:"not null;default:0" json:"stock"`
	Unit        ProductUnit     `gorm:"type:enum('kg','gram','ikat','karung','ton','pcs');not null" json:"unit"`
	Location    string          `gorm:"size:255;not null" json:"location"`
	ImagePath   *string         `gorm:"size:255" json:"image_path"`
	Status      ProductStatus   `gorm:"type:enum('active','inactive','suspended');not null;default:'active'" json:"status"`
	Seller      *User           `gorm:"foreignKey:SellerID" json:"-"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	DeletedAt   gorm.DeletedAt  `gorm:"index:idx_products_deleted_at" json:"-"`
}

func (Product) TableName() string {
	return "products"
}
