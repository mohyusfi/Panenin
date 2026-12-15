package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/storage"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/router"
)

type stubProductService struct {
	listPublicFn   func(ctx context.Context, filter model.PublicProductFilter) (*model.ProductListResult, error)
	getPublicFn    func(ctx context.Context, id uint64) (*model.Product, error)
	listSellerFn   func(ctx context.Context, sellerID uint64, filter model.SellerProductFilter) (*model.ProductListResult, error)
	createFn       func(ctx context.Context, sellerID uint64, req model.CreateProductRequest) (*model.Product, error)
	updateFn       func(ctx context.Context, sellerID, productID uint64, req model.UpdateProductRequest) (*model.Product, error)
	deleteFn       func(ctx context.Context, sellerID, productID uint64) error
	updateStatusFn func(ctx context.Context, sellerID, productID uint64, req model.SellerUpdateProductStatusRequest) (*model.Product, error)
	uploadImageFn  func(ctx context.Context, sellerID, productID uint64, file io.Reader) (*model.Product, error)
}

func (s *stubProductService) ListPublic(ctx context.Context, filter model.PublicProductFilter) (*model.ProductListResult, error) {
	if s.listPublicFn != nil {
		return s.listPublicFn(ctx, filter)
	}
	return &model.ProductListResult{Items: []model.Product{}, Meta: response.PaginationMeta{Page: 1, Limit: 10}}, nil
}

func (s *stubProductService) GetPublicByID(ctx context.Context, id uint64) (*model.Product, error) {
	if s.getPublicFn != nil {
		return s.getPublicFn(ctx, id)
	}
	return nil, apperror.NotFound("Produk tidak ditemukan")
}

func (s *stubProductService) ListSellerProducts(ctx context.Context, sellerID uint64, filter model.SellerProductFilter) (*model.ProductListResult, error) {
	if s.listSellerFn != nil {
		return s.listSellerFn(ctx, sellerID, filter)
	}
	return &model.ProductListResult{Items: []model.Product{}, Meta: response.PaginationMeta{Page: 1, Limit: 10}}, nil
}

func (s *stubProductService) Create(ctx context.Context, sellerID uint64, req model.CreateProductRequest) (*model.Product, error) {
	if s.createFn != nil {
		return s.createFn(ctx, sellerID, req)
	}
	return &model.Product{ID: 1, SellerID: sellerID, Name: req.Name, Status: model.ProductStatusActive}, nil
}

func (s *stubProductService) Update(ctx context.Context, sellerID, productID uint64, req model.UpdateProductRequest) (*model.Product, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, sellerID, productID, req)
	}
	return &model.Product{ID: productID, SellerID: sellerID, Name: req.Name}, nil
}

func (s *stubProductService) Delete(ctx context.Context, sellerID, productID uint64) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, sellerID, productID)
	}
	return nil
}

func (s *stubProductService) UpdateStatus(ctx context.Context, sellerID, productID uint64, req model.SellerUpdateProductStatusRequest) (*model.Product, error) {
	if s.updateStatusFn != nil {
		return s.updateStatusFn(ctx, sellerID, productID, req)
	}
	return &model.Product{ID: productID, SellerID: sellerID, Status: model.ProductStatus(req.Status)}, nil
}

func (s *stubProductService) UploadImage(ctx context.Context, sellerID, productID uint64, file io.Reader) (*model.Product, error) {
	if s.uploadImageFn != nil {
		return s.uploadImageFn(ctx, sellerID, productID, file)
	}
	img := "/uploads/test.png"
	return &model.Product{ID: productID, SellerID: sellerID, ImagePath: &img}, nil
}

func setupProductRouter(t *testing.T, svc *stubProductService) (http.Handler, *jwt.Manager, *storage.LocalStorage) {
	t.Helper()
	jwtMgr := jwt.NewManager("super-secret-jwt-key-for-testing-1234", "panenin-test", 15*time.Minute, 24*time.Hour)
	st, err := storage.NewLocalStorage(t.TempDir(), 2*1024*1024)
	if err != nil {
		t.Fatalf("NewLocalStorage error: %v", err)
	}
	val := validator.New()
	r := router.New(router.Dependencies{
		JWTManager:     jwtMgr,
		HealthHandler:  handler.NewHealthHandler(func(context.Context) error { return nil }),
		AuthHandler:    handler.NewAuthHandler(&stubAuthService{}, val),
		ProductHandler: handler.NewProductHandler(svc, val, 2*1024*1024),
		MediaHandler:   handler.NewMediaHandler(st),
	})
	return r, jwtMgr, st
}

func TestProductHandler_PublicCatalogAndRBAC(t *testing.T) {
	var capturedFilter model.PublicProductFilter
	svc := &stubProductService{
		listPublicFn: func(_ context.Context, filter model.PublicProductFilter) (*model.ProductListResult, error) {
			capturedFilter = filter
			return &model.ProductListResult{
				Items: []model.Product{{ID: 101, Name: "Beras Pandan", Status: model.ProductStatusActive}},
				Meta:  response.PaginationMeta{Page: filter.Page, Limit: filter.Limit, TotalItems: 1, TotalPages: 1},
			}, nil
		},
	}

	r, jwtMgr, _ := setupProductRouter(t, svc)

	t.Run("public_list_parses_query_params", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/products?search=beras&category=beras&location=Cianjur&sort=price_asc&page=2&limit=5", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if capturedFilter.Category != model.CategoryBeras || capturedFilter.Sort != model.SortPriceAsc || capturedFilter.Page != 2 || capturedFilter.Limit != 5 {
			t.Fatalf("unexpected captured filter: %+v", capturedFilter)
		}
	})

	t.Run("buyer_forbidden_on_create_product", func(t *testing.T) {
		buyerToken, err := jwtMgr.GenerateAccessToken(25, model.RoleBuyer)
		if err != nil {
			t.Fatalf("token error: %v", err)
		}

		body := `{"name":"Cabai","description":"Segar","category":"sayur","price":12000,"stock":10,"unit":"kg","location":"Bandung"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+buyerToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for buyer, got %d", rec.Code)
		}
	})

	t.Run("seller_create_product_allows_zero_stock", func(t *testing.T) {
		sellerToken, err := jwtMgr.GenerateAccessToken(12, model.RoleSeller)
		if err != nil {
			t.Fatalf("token error: %v", err)
		}

		body := `{"name":"Cabai Rawit","description":"Panen pagi","category":"sayur","price":25000,"stock":0,"unit":"kg","location":"Garut"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+sellerToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("seller_status_rejects_suspended_with_422", func(t *testing.T) {
		sellerToken, _ := jwtMgr.GenerateAccessToken(12, model.RoleSeller)
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/products/10/status", strings.NewReader(`{"status":"suspended"}`))
		req.Header.Set("Authorization", "Bearer "+sellerToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestProductHandler_UploadAndServeMedia(t *testing.T) {
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	}

	var st *storage.LocalStorage
	svc := &stubProductService{
		uploadImageFn: func(_ context.Context, sellerID, productID uint64, file io.Reader) (*model.Product, error) {
			path, err := st.SaveProductImage(file)
			if err != nil {
				return nil, err
			}
			return &model.Product{ID: productID, SellerID: sellerID, ImagePath: &path}, nil
		},
	}

	r, jwtMgr, localSt := setupProductRouter(t, svc)
	st = localSt
	sellerToken, _ := jwtMgr.GenerateAccessToken(12, model.RoleSeller)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("image", "foto.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write(pngBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/products/1/image", &body)
	req.Header.Set("Authorization", "Bearer "+sellerToken)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Success bool          `json:"success"`
		Data    model.Product `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Data.ImagePath == nil {
		t.Fatal("expected image_path in response")
	}

	// Serve uploaded file
	serveReq := httptest.NewRequest(http.MethodGet, *resp.Data.ImagePath, nil)
	serveRec := httptest.NewRecorder()
	r.ServeHTTP(serveRec, serveReq)
	if serveRec.Code != http.StatusOK {
		t.Fatalf("expected 200 serving image, got %d", serveRec.Code)
	}

	// Hidden files like .gitkeep must return 404
	abs, _ := localSt.ResolvePath(strings.TrimPrefix(*resp.Data.ImagePath, "/uploads/"))
	_ = os.WriteFile(filepath.Join(filepath.Dir(abs), ".gitkeep"), []byte{}, 0o644)
	dotReq := httptest.NewRequest(http.MethodGet, "/uploads/.gitkeep", nil)
	dotRec := httptest.NewRecorder()
	r.ServeHTTP(dotRec, dotReq)
	if dotRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for .gitkeep, got %d", dotRec.Code)
	}
}
