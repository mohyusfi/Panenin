package handler

import (
	"net/http"

	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/service"
)

type CartHandler struct {
	cartService service.CartService
	validator   *validator.Validator
}

func NewCartHandler(cartService service.CartService, validator *validator.Validator) *CartHandler {
	return &CartHandler{
		cartService: cartService,
		validator:   validator,
	}
}

func (h *CartHandler) GetCart(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	cart, err := h.cartService.GetCart(r.Context(), buyerID)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Berhasil mengambil isi keranjang", cart)
}

func (h *CartHandler) AddItem(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	var req model.AddCartItemRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	item, err := h.cartService.AddItem(r.Context(), buyerID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusCreated, "Item berhasil ditambahkan ke keranjang", item)
}

func (h *CartHandler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	itemID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	var req model.UpdateCartItemRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	item, err := h.cartService.UpdateItem(r.Context(), buyerID, itemID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusOK, "Quantity item keranjang berhasil diperbarui", item)
}

func (h *CartHandler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	itemID, err := parsePathUint64(r, "id")
	if err != nil {
		handleServiceError(w, err)
		return
	}

	if err := h.cartService.DeleteItem(r.Context(), buyerID, itemID); err != nil {
		handleServiceError(w, err)
		return
	}

	response.Message(w, http.StatusOK, "Item keranjang berhasil dihapus")
}
