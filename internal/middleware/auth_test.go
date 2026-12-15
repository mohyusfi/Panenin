package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/middleware"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
)

func TestAuthenticateAndRequireRoles(t *testing.T) {
	mgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)

	protectedHandler := middleware.Authenticate(mgr)(
		middleware.RequireRoles(model.RoleSeller)(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				uid, ok := middleware.UserIDFromContext(r.Context())
				if !ok || uid != 7 {
					t.Fatalf("expected userID=7 in context, got %d (ok=%v)", uid, ok)
				}
				role, ok := middleware.UserRoleFromContext(r.Context())
				if !ok || role != model.RoleSeller {
					t.Fatalf("expected role=seller in context, got %s (ok=%v)", role, ok)
				}
				w.WriteHeader(http.StatusOK)
			}),
		),
	)

	t.Run("missing authorization header returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/seller/test", nil)
		rec := httptest.NewRecorder()
		protectedHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("invalid bearer token returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/seller/test", nil)
		req.Header.Set("Authorization", "Bearer invalid.jwt.token")
		rec := httptest.NewRecorder()
		protectedHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("wrong role returns 403", func(t *testing.T) {
		buyerToken, err := mgr.GenerateAccessToken(5, model.RoleBuyer)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/seller/test", nil)
		req.Header.Set("Authorization", "Bearer "+buyerToken)
		rec := httptest.NewRecorder()
		protectedHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("allowed role returns 200", func(t *testing.T) {
		sellerToken, err := mgr.GenerateAccessToken(7, model.RoleSeller)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/seller/test", nil)
		req.Header.Set("Authorization", "Bearer "+sellerToken)
		rec := httptest.NewRecorder()
		protectedHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}
