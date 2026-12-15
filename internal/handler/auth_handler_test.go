package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/router"
)

type stubAuthService struct{}

func (s *stubAuthService) Register(_ context.Context, req model.RegisterRequest) (*model.User, error) {
	if req.Email == "dup@panenin.id" {
		return nil, apperror.Conflict("Email sudah terdaftar")
	}
	return &model.User{
		ID:      1,
		Name:    req.Name,
		Email:   req.Email,
		Phone:   req.Phone,
		Address: req.Address,
		Role:    model.UserRole(req.Role),
	}, nil
}

func (s *stubAuthService) Login(_ context.Context, req model.LoginRequest) (*model.AuthTokenData, error) {
	if req.Password != "rahasia123" {
		return nil, apperror.Unauthorized("Email atau password salah")
	}
	return &model.AuthTokenData{
		AccessToken:  "access-token",
		RefreshToken: "refresh-token",
		TokenType:    "Bearer",
		ExpiresIn:    900,
		User: model.User{
			ID:    1,
			Email: req.Email,
			Role:  model.RoleBuyer,
		},
	}, nil
}

func (s *stubAuthService) Refresh(_ context.Context, _ model.RefreshTokenRequest) (*model.AuthTokenData, error) {
	return &model.AuthTokenData{
		AccessToken:  "new-access-token",
		RefreshToken: "new-refresh-token",
		TokenType:    "Bearer",
		ExpiresIn:    900,
	}, nil
}

func (s *stubAuthService) Logout(_ context.Context, _ uint64, _ model.LogoutRequest) error {
	return nil
}

func setupTestRouter() (http.Handler, *jwt.Manager) {
	jwtMgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)
	healthH := handler.NewHealthHandler(func(context.Context) error { return nil })
	authH := handler.NewAuthHandler(&stubAuthService{}, validator.New())
	return router.New(router.Dependencies{
		JWTManager:    jwtMgr,
		HealthHandler: healthH,
		AuthHandler:   authH,
	}), jwtMgr
}

func TestAuthAndHealthEndpoints(t *testing.T) {
	r, jwtMgr := setupTestRouter()

	t.Run("GET /health returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST /api/v1/auth/register malformed JSON returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"email":`))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("POST /api/v1/auth/register admin role returns 422 with errors map", func(t *testing.T) {
		body := `{"name":"Admin","email":"a@panenin.id","password":"password123","phone":"081234567890","address":"Jakarta","role":"admin"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d (%s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool              `json:"success"`
			Errors  map[string]string `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json response: %v", err)
		}
		if resp.Success || resp.Errors["role"] == "" {
			t.Fatalf("expected role validation error, got %+v", resp)
		}
	})

	t.Run("POST /api/v1/auth/register duplicate email returns 409", func(t *testing.T) {
		body := `{"name":"Buyer","email":"dup@panenin.id","password":"password123","phone":"081234567890","address":"Bandung","role":"buyer"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rec.Code)
		}
	})

	t.Run("POST /api/v1/auth/register valid buyer returns 201", func(t *testing.T) {
		body := `{"name":"Buyer","email":"buyer@panenin.id","password":"password123","phone":"081234567890","address":"Bandung","role":"buyer"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("POST /api/v1/auth/logout requires JWT and returns 200 with valid token", func(t *testing.T) {
		reqUnauth := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", bytes.NewBufferString(`{"refresh_token":"abc"}`))
		recUnauth := httptest.NewRecorder()
		r.ServeHTTP(recUnauth, reqUnauth)
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
		}

		tok, err := jwtMgr.GenerateAccessToken(1, model.RoleBuyer)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		reqAuth := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", bytes.NewBufferString(`{"refresh_token":"abc"}`))
		reqAuth.Header.Set("Authorization", "Bearer "+tok)
		recAuth := httptest.NewRecorder()
		r.ServeHTTP(recAuth, reqAuth)
		if recAuth.Code != http.StatusOK {
			t.Fatalf("expected 200 with valid token, got %d (%s)", recAuth.Code, recAuth.Body.String())
		}
	})
}
