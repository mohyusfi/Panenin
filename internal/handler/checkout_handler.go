package handler

import (
	"net/http"

	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/service"
)

type CheckoutHandler struct {
	checkoutService service.CheckoutService
	validator       *validator.Validator
}

func NewCheckoutHandler(checkoutService service.CheckoutService, validator *validator.Validator) *CheckoutHandler {
	return &CheckoutHandler{
		checkoutService: checkoutService,
		validator:       validator,
	}
}

func (h *CheckoutHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	buyerID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	var req model.CheckoutRequest
	if !decodeAndValidate(w, r, h.validator, &req) {
		return
	}

	orders, err := h.checkoutService.Checkout(r.Context(), buyerID, req)
	if err != nil {
		handleServiceError(w, err)
		return
	}

	response.Success(w, http.StatusCreated, "Checkout berhasil", orders)
}
