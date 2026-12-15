package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/service"
)

type ProductHandler struct {
	productService service.ProductService
	validator      *validator.Validator
	maxUploadSize  int64
}

func NewProductHandler(
	productService service.ProductService,
	validator *validator.Validator,
	maxUploadSize int64,
) *ProductHandler {
	return &ProductHandler{
		productService: productService,
		validator:      validator,
		maxUploadSize:  maxUploadSize,
	}
}

func (h *ProductHandler) ListPublic(w http.ResponseWriter, r *http.Request) {
	page, limit, err := parsePaginationParams(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	q := r.URL.Query()
	var category model.ProductCategory
	if rawCat := strings.TrimSpace(q.Get("category")); rawCat != "" {
		category = model.ProductCategory(rawCat)
		if !category.IsValid() {
			response.Error(w, http.StatusBadRequest, "Parameter category tidak valid")
			return
		}
	}

	sort := model.SortNewest
	if rawSort := strings.TrimSpace(q.Get("sort")); rawSort != "" {
		sort = model.ProductSort(rawSort)
		if !sort.IsValid() {
			response.Error(w, http.StatusBadRequest, "Parameter sort tidak valid")
			return
		}
	}

	result, err := h.productService.ListPublic(r.Context(), model.PublicProductFilter{
		Search:   q.Get("search"),
		Category: category,
		Location: q.Get("location"),
		Sort:     sort,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar produk", result.Items, result.Meta)
}

func (h *ProductHandler) GetPublicByID(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	product, err := h.productService.GetPublicByID(r.Context(), id)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil detail produk", product)
}

func (h *ProductHandler) ListSeller(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	page, limit, err := parsePaginationParams(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	q := r.URL.Query()
	var status model.ProductStatus
	if rawStatus := strings.TrimSpace(q.Get("status")); rawStatus != "" {
		status = model.ProductStatus(rawStatus)
		if !status.IsValid() {
			response.Error(w, http.StatusBadRequest, "Parameter status tidak valid")
			return
		}
	}

	var category model.ProductCategory
	if rawCat := strings.TrimSpace(q.Get("category")); rawCat != "" {
		category = model.ProductCategory(rawCat)
		if !category.IsValid() {
			response.Error(w, http.StatusBadRequest, "Parameter category tidak valid")
			return
		}
	}

	result, err := h.productService.ListSellerProducts(r.Context(), sellerID, model.SellerProductFilter{
		Status:   status,
		Category: category,
		Search:   q.Get("search"),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar produk seller", result.Items, result.Meta)
}

func (h *ProductHandler) Create(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	var req model.CreateProductRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	product, err := h.productService.Create(r.Context(), sellerID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusCreated, "Produk berhasil dibuat", product)
}

func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	productID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	var req model.UpdateProductRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	product, err := h.productService.Update(r.Context(), sellerID, productID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Produk berhasil diperbarui", product)
}

func (h *ProductHandler) Delete(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	productID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	if err := h.productService.Delete(r.Context(), sellerID, productID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.Message(w, http.StatusOK, "Produk berhasil dihapus")
}

func (h *ProductHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	productID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	var req model.SellerUpdateProductStatusRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	product, err := h.productService.UpdateStatus(r.Context(), sellerID, productID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Status produk berhasil diperbarui", product)
}

func (h *ProductHandler) UploadImage(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	productID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	// Add small overhead for multipart boundaries while enforcing the 2 MB payload limit.
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadSize+4096)
	if err := r.ParseMultipartForm(h.maxUploadSize); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response.Error(w, http.StatusBadRequest, fmt.Sprintf("Ukuran gambar maksimal %d MB", h.maxUploadSize/(1024*1024)))
			return
		}
		response.Error(w, http.StatusBadRequest, "Format multipart/form-data tidak valid")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, _, err := r.FormFile("image")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Field file 'image' wajib diisi")
		return
	}
	defer file.Close()

	product, err := h.productService.UploadImage(r.Context(), sellerID, productID, file)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Gambar produk berhasil diunggah", product)
}
