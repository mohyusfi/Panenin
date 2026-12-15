package handler

import (
	"net/http"
	"strings"

	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/service"
)

type OrderHandler struct {
	orderService service.OrderService
}

func NewOrderHandler(orderService service.OrderService) *OrderHandler {
	return &OrderHandler{orderService: orderService}
}

func (h *OrderHandler) ListBuyer(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	filter, err := parseOrderListFilter(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	result, err := h.orderService.ListBuyerOrders(r.Context(), buyerID, filter)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar pesanan", result.Items, result.Meta)
}

func (h *OrderHandler) GetBuyerByID(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.GetBuyerOrderByID(r.Context(), buyerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil detail pesanan", order)
}

func (h *OrderHandler) CancelBuyerOrder(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.CancelBuyerOrder(r.Context(), buyerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Pesanan berhasil dibatalkan", order)
}

func (h *OrderHandler) CompleteBuyerOrder(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.CompleteBuyerOrder(r.Context(), buyerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Pesanan berhasil diselesaikan", order)
}

func (h *OrderHandler) ListSeller(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	filter, err := parseOrderListFilter(r)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	result, err := h.orderService.ListSellerOrders(r.Context(), sellerID, filter)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.SuccessWithMeta(w, http.StatusOK, "Berhasil mengambil daftar pesanan masuk", result.Items, result.Meta)
}

func (h *OrderHandler) GetSellerByID(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.GetSellerOrderByID(r.Context(), sellerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil detail pesanan masuk", order)
}

func (h *OrderHandler) ConfirmSellerOrder(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.ConfirmSellerOrder(r.Context(), sellerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Pesanan berhasil dikonfirmasi", order)
}

func (h *OrderHandler) RejectSellerOrder(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	orderID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	order, err := h.orderService.RejectSellerOrder(r.Context(), sellerID, orderID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Pesanan berhasil ditolak", order)
}

func parseOrderListFilter(r *http.Request) (model.OrderFilter, error) {
	page, limit, err := parsePaginationParams(r)
	if err != nil {
		return model.OrderFilter{}, err
	}

	var status model.OrderStatus
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		status = model.OrderStatus(rawStatus)
		if !status.IsValid() {
			return model.OrderFilter{}, apperror.BadRequest("Parameter status tidak valid")
		}
	}

	return model.OrderFilter{
		Status: status,
		Page:   page,
		Limit:  limit,
	}, nil
}
