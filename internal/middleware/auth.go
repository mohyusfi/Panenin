package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/response"
)

type contextKey string

const (
	userIDContextKey   contextKey = "auth_user_id"
	userRoleContextKey contextKey = "auth_user_role"
)

// Authenticate validates the Bearer JWT access token and injects user_id and role into context.
func Authenticate(jwtManager *jwt.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHeader == "" {
				response.Error(w, http.StatusUnauthorized, "Token autentikasi tidak ditemukan")
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
				response.Error(w, http.StatusUnauthorized, "Format token autentikasi tidak valid")
				return
			}

			claims, err := jwtManager.ParseAccessToken(strings.TrimSpace(parts[1]))
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "Token tidak valid atau telah kedaluwarsa")
				return
			}

			ctx := context.WithValue(r.Context(), userIDContextKey, claims.UserID)
			ctx = context.WithValue(ctx, userRoleContextKey, claims.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoles ensures the authenticated user has one of the allowed roles.
func RequireRoles(roles ...model.UserRole) func(http.Handler) http.Handler {
	allowed := make(map[model.UserRole]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := UserRoleFromContext(r.Context())
			if !ok {
				response.Error(w, http.StatusUnauthorized, "Autentikasi diperlukan")
				return
			}
			if _, permitted := allowed[role]; !permitted {
				response.Error(w, http.StatusForbidden, "Anda tidak memiliki izin untuk mengakses resource ini")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// UserIDFromContext returns the authenticated user's ID from request context.
func UserIDFromContext(ctx context.Context) (uint64, bool) {
	id, ok := ctx.Value(userIDContextKey).(uint64)
	return id, ok && id > 0
}

// UserRoleFromContext returns the authenticated user's role from request context.
func UserRoleFromContext(ctx context.Context) (model.UserRole, bool) {
	role, ok := ctx.Value(userRoleContextKey).(model.UserRole)
	return role, ok && role != ""
}
