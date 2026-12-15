package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/service"
)

type AdminHandler struct {
	adminService service.AdminService
	validator    *validator.Validator
}

func NewAdminHandler(adminService service.AdminService, validator *validator.Validator) *AdminHandler {
	return &AdminHandler{
		adminService: adminService,
		validator:    validator,
	}
}

func (h *AdminHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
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

	var sellerID uint64
	if rawSellerID := strings.TrimSpace(q.Get("seller_id")); rawSellerID != "" {
		parsed, err := strconv.ParseUint(rawSellerID, 10, 64)
		if err != nil || parsed == 0 {
			response.Error(w, http.StatusBadRequest, "Parameter seller_id harus berupa bilangan bulat positif")
			return
		}
		sellerID = parsed
	}

	result, err := h.adminService.ListProducts(r.Context(), model.AdminProductFilter{
		Status:   status,
		Category: category,
		SellerID: sellerID,
		Search:   q.Get("search"),
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar produk", result.Items, result.Meta)
}

func (h *AdminHandler) UpdateProductStatus(w http.ResponseWriter, r *http.Request) {
	productID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	var req model.AdminUpdateProductStatusRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	product, err := h.adminService.UpdateProductStatus(r.Context(), productID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Status moderasi produk berhasil diperbarui", product)
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, limit, err := parsePaginationParams(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	var role model.UserRole
	if rawRole := strings.TrimSpace(r.URL.Query().Get("role")); rawRole != "" {
		role = model.UserRole(rawRole)
		if !role.IsValid() {
			response.Error(w, http.StatusBadRequest, "Parameter role tidak valid")
			return
		}
	}

	result, err := h.adminService.ListUsers(r.Context(), model.AdminUserFilter{
		Role:  role,
		Page:  page,
		Limit: limit,
	})
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar pengguna", result.Items, result.Meta)
}

func (h *AdminHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOrderListFilter(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	result, err := h.adminService.ListOrders(r.Context(), filter)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar pesanan", result.Items, result.Meta)
}
