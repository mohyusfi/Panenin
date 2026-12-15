package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
)

type fakeProductRepo struct {
	products      map[uint64]*model.Product
	nextID        uint64
	updateImgErr  error
	softDeletedID uint64
}

func newFakeProductRepo() *fakeProductRepo {
	return &fakeProductRepo{
		products: make(map[uint64]*model.Product),
		nextID:   1,
	}
}

func (r *fakeProductRepo) Create(_ context.Context, p *model.Product) error {
	p.ID = r.nextID
	r.nextID++
	cp := *p
	r.products[p.ID] = &cp
	return nil
}

func (r *fakeProductRepo) FindByID(_ context.Context, id uint64) (*model.Product, error) {
	p, ok := r.products[id]
	if !ok {
		return nil, nil
	}
	cp := *p
	return &cp, nil
}

func (r *fakeProductRepo) FindPublicByID(_ context.Context, id uint64) (*model.Product, error) {
	p, ok := r.products[id]
	if !ok || p.Status != model.ProductStatusActive {
		return nil, nil
	}
	cp := *p
	return &cp, nil
}

func (r *fakeProductRepo) ListPublic(_ context.Context, filter model.PublicProductFilter) ([]model.Product, int64, error) {
	var out []model.Product
	for _, p := range r.products {
		if p.Status == model.ProductStatusActive {
			out = append(out, *p)
		}
	}
	return out, int64(len(out)), nil
}

func (r *fakeProductRepo) ListBySeller(_ context.Context, filter model.SellerProductFilter) ([]model.Product, int64, error) {
	var out []model.Product
	for _, p := range r.products {
		if p.SellerID == filter.SellerID {
			out = append(out, *p)
		}
	}
	return out, int64(len(out)), nil
}

func (r *fakeProductRepo) ListAdmin(_ context.Context, filter model.AdminProductFilter) ([]model.Product, int64, error) {
	var out []model.Product
	for _, p := range r.products {
		if filter.Status != "" && p.Status != filter.Status {
			continue
		}
		if filter.Category != "" && p.Category != filter.Category {
			continue
		}
		if filter.SellerID > 0 && p.SellerID != filter.SellerID {
			continue
		}
		if filter.Search != "" &&
			!strings.Contains(strings.ToLower(p.Name), strings.ToLower(filter.Search)) &&
			!strings.Contains(strings.ToLower(p.Description), strings.ToLower(filter.Search)) {
			continue
		}
		out = append(out, *p)
	}
	return out, int64(len(out)), nil
}

func (r *fakeProductRepo) Update(_ context.Context, product *model.Product) error {
	existing, ok := r.products[product.ID]
	if !ok {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	existing.Name = product.Name
	existing.Description = product.Description
	existing.Category = product.Category
	existing.Price = product.Price
	existing.Stock = product.Stock
	existing.Unit = product.Unit
	existing.Location = product.Location
	return nil
}

func (r *fakeProductRepo) SoftDelete(_ context.Context, id uint64) error {
	if _, ok := r.products[id]; !ok {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	delete(r.products, id)
	r.softDeletedID = id
	return nil
}

func (r *fakeProductRepo) UpdateStatus(_ context.Context, id uint64, status model.ProductStatus) error {
	p, ok := r.products[id]
	if !ok {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	p.Status = status
	return nil
}

func (r *fakeProductRepo) UpdateImagePath(_ context.Context, id uint64, imagePath string) error {
	if r.updateImgErr != nil {
		return r.updateImgErr
	}
	p, ok := r.products[id]
	if !ok {
		return apperror.NotFound("Produk tidak ditemukan")
	}
	p.ImagePath = &imagePath
	return nil
}

type fakeImageStorage struct {
	savedPaths   []string
	deletedPaths []string
	saveErr      error
}

func (s *fakeImageStorage) SaveProductImage(r io.Reader) (string, error) {
	if s.saveErr != nil {
		return "", s.saveErr
	}
	_, _ = io.ReadAll(r)
	path := "/uploads/new-image.png"
	s.savedPaths = append(s.savedPaths, path)
	return path, nil
}

func (s *fakeImageStorage) DeleteByPublicPath(publicPath string) error {
	s.deletedPaths = append(s.deletedPaths, publicPath)
	return nil
}

func (s *fakeImageStorage) ResolvePath(filename string) (string, error) {
	return "/tmp/" + filename, nil
}

func int64Ptr(v int64) *int64 { return &v }
func intPtr(v int) *int       { return &v }

func TestProductService_CreateAndGetPublic(t *testing.T) {
	repo := newFakeProductRepo()
	st := &fakeImageStorage{}
	svc := NewProductService(repo, st)

	created, err := svc.Create(context.Background(), 10, model.CreateProductRequest{
		Name:        "  Beras Cianjur  ",
		Description: "  Pulen dan organik  ",
		Category:    "beras",
		Price:       int64Ptr(16500),
		Stock:       intPtr(0),
		Unit:        "kg",
		Location:    "Cianjur",
	})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if created.Status != model.ProductStatusActive {
		t.Fatalf("expected active status, got %s", created.Status)
	}
	if created.Stock != 0 {
		t.Fatalf("expected stock 0, got %d", created.Stock)
	}

	got, err := svc.GetPublicByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetPublicByID error: %v", err)
	}
	if got.Name != "Beras Cianjur" {
		t.Fatalf("expected trimmed name, got %q", got.Name)
	}
}

func TestProductService_OwnershipAndModerationLock(t *testing.T) {
	repo := newFakeProductRepo()
	oldImg := "/uploads/old.jpg"
	repo.products[1] = &model.Product{
		ID:        1,
		SellerID:  10,
		Name:      "Cabai Merah",
		Status:    model.ProductStatusActive,
		ImagePath: &oldImg,
	}
	repo.products[2] = &model.Product{
		ID:       2,
		SellerID: 10,
		Name:     "Tomat Segar",
		Status:   model.ProductStatusSuspended,
	}

	st := &fakeImageStorage{}
	svc := NewProductService(repo, st)

	t.Run("non_owner_update_forbidden", func(t *testing.T) {
		_, err := svc.Update(context.Background(), 99, 1, model.UpdateProductRequest{
			Name:        "Cabai",
			Description: "Desc",
			Category:    "sayur",
			Price:       int64Ptr(10000),
			Stock:       intPtr(5),
			Unit:        "kg",
			Location:    "Garut",
		})
		status, _ := apperror.HTTPStatusAndMessage(err)
		if status != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", status)
		}
	})

	t.Run("suspended_product_locked_for_seller", func(t *testing.T) {
		_, err := svc.UpdateStatus(context.Background(), 10, 2, model.SellerUpdateProductStatusRequest{
			Status: "active",
		})
		status, _ := apperror.HTTPStatusAndMessage(err)
		if status != http.StatusForbidden {
			t.Fatalf("expected 403 for suspended product, got %d", status)
		}
	})

	t.Run("upload_image_replaces_old_file", func(t *testing.T) {
		updated, err := svc.UploadImage(context.Background(), 10, 1, strings.NewReader("img"))
		if err != nil {
			t.Fatalf("UploadImage error: %v", err)
		}
		if updated.ImagePath == nil || *updated.ImagePath != "/uploads/new-image.png" {
			t.Fatalf("unexpected ImagePath: %v", updated.ImagePath)
		}
		if len(st.deletedPaths) != 1 || st.deletedPaths[0] != oldImg {
			t.Fatalf("expected old image %q to be deleted, got %v", oldImg, st.deletedPaths)
		}
	})

	t.Run("upload_image_rolls_back_new_file_on_db_error", func(t *testing.T) {
		stRollback := &fakeImageStorage{}
		repo.updateImgErr = errors.New("db down")
		svcRollback := NewProductService(repo, stRollback)

		_, err := svcRollback.UploadImage(context.Background(), 10, 1, strings.NewReader("img"))
		if err == nil {
			t.Fatal("expected error when db update fails")
		}
		if len(stRollback.deletedPaths) != 1 || stRollback.deletedPaths[0] != "/uploads/new-image.png" {
			t.Fatalf("expected rollback deletion of new image, got %v", stRollback.deletedPaths)
		}
	})
}
