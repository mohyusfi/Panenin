package service_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/service"
)

type mockUserRepo struct {
	mu     sync.Mutex
	nextID uint64
	users  map[uint64]*model.User
	byMail map[string]*model.User
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{
		nextID: 1,
		users:  make(map[uint64]*model.User),
		byMail: make(map[string]*model.User),
	}
}

func (m *mockUserRepo) Create(_ context.Context, user *model.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.byMail[user.Email]; exists {
		return apperror.Conflict("Email sudah terdaftar")
	}
	user.ID = m.nextID
	m.nextID++
	copyUser := *user
	m.users[user.ID] = &copyUser
	m.byMail[user.Email] = &copyUser
	return nil
}

func (m *mockUserRepo) FindByEmail(_ context.Context, email string) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byMail[email]
	if !ok {
		return nil, nil
	}
	copyUser := *u
	return &copyUser, nil
}

func (m *mockUserRepo) FindByID(_ context.Context, id uint64) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, nil
	}
	copyUser := *u
	return &copyUser, nil
}

func (m *mockUserRepo) List(_ context.Context, filter model.AdminUserFilter) ([]model.User, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.User, 0, len(m.users))
	for _, u := range m.users {
		if filter.Role != "" && u.Role != filter.Role {
			continue
		}
		out = append(out, *u)
	}
	return out, int64(len(out)), nil
}

type mockRefreshTokenRepo struct {
	mu     sync.Mutex
	nextID uint64
	tokens map[string]*model.RefreshToken
	users  *mockUserRepo
}

func newMockRefreshTokenRepo(users *mockUserRepo) *mockRefreshTokenRepo {
	return &mockRefreshTokenRepo{
		nextID: 1,
		tokens: make(map[string]*model.RefreshToken),
		users:  users,
	}
}

func (m *mockRefreshTokenRepo) Create(_ context.Context, token *model.RefreshToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	token.ID = m.nextID
	m.nextID++
	copyTok := *token
	m.tokens[token.TokenHash] = &copyTok
	return nil
}

func (m *mockRefreshTokenRepo) Rotate(ctx context.Context, oldHash string, newToken *model.RefreshToken) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.tokens[oldHash]
	if !ok {
		return nil, apperror.Unauthorized("Refresh token tidak valid")
	}
	now := time.Now().UTC()
	if existing.RevokedAt != nil || !existing.ExpiresAt.After(now) {
		return nil, apperror.Unauthorized("Refresh token sudah dicabut atau kedaluwarsa")
	}

	user, err := m.users.FindByID(ctx, existing.UserID)
	if err != nil || user == nil {
		return nil, apperror.Unauthorized("Pengguna tidak ditemukan")
	}

	existing.RevokedAt = &now
	newToken.ID = m.nextID
	m.nextID++
	newToken.UserID = existing.UserID
	copyNew := *newToken
	m.tokens[newToken.TokenHash] = &copyNew

	return user, nil
}

func (m *mockRefreshTokenRepo) Revoke(_ context.Context, tokenHash string, userID uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.tokens[tokenHash]
	if !ok || existing.UserID != userID || existing.RevokedAt != nil {
		return apperror.Unauthorized("Refresh token tidak valid atau sudah dicabut")
	}
	now := time.Now().UTC()
	existing.RevokedAt = &now
	return nil
}

func TestAuthService_Lifecycle(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepo()
	rtRepo := newMockRefreshTokenRepo(userRepo)
	jwtMgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)
	svc := service.NewAuthService(userRepo, rtRepo, jwtMgr)

	// 1. Register succeeds and normalizes email
	user, err := svc.Register(ctx, model.RegisterRequest{
		Name:     "Budi Petani",
		Email:    "Budi@Petani.ID",
		Password: "password123",
		Phone:    "081234567890",
		Address:  "Lembang, Bandung",
		Role:     "seller",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if user.Email != "budi@petani.id" {
		t.Fatalf("expected lowercased email, got %q", user.Email)
	}

	// 2. Duplicate register returns 409 Conflict
	_, err = svc.Register(ctx, model.RegisterRequest{
		Name:     "Budi Lain",
		Email:    "budi@petani.id",
		Password: "password123",
		Phone:    "081234567899",
		Address:  "Bandung",
		Role:     "buyer",
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d (%v)", status, err)
	}

	// 3. Login with wrong password returns 401
	_, err = svc.Login(ctx, model.LoginRequest{
		Email:    "budi@petani.id",
		Password: "wrong-password",
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d (%v)", status, err)
	}

	// 4. Login succeeds and returns access + refresh token
	loginData, err := svc.Login(ctx, model.LoginRequest{
		Email:    "budi@petani.id",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if loginData.AccessToken == "" || loginData.RefreshToken == "" || loginData.ExpiresIn != 900 {
		t.Fatalf("unexpected login token data: %+v", loginData)
	}

	// 5. Refresh rotates token; reusing old token fails with 401
	refreshed, err := svc.Refresh(ctx, model.RefreshTokenRequest{
		RefreshToken: loginData.RefreshToken,
	})
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if refreshed.RefreshToken == loginData.RefreshToken {
		t.Fatal("expected rotated refresh token to differ from old token")
	}

	_, err = svc.Refresh(ctx, model.RefreshTokenRequest{
		RefreshToken: loginData.RefreshToken,
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing rotated refresh token, got %d (%v)", status, err)
	}

	// 6. Logout revokes new refresh token; refreshing after logout fails with 401
	if err := svc.Logout(ctx, user.ID, model.LogoutRequest{RefreshToken: refreshed.RefreshToken}); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	_, err = svc.Refresh(ctx, model.RefreshTokenRequest{
		RefreshToken: refreshed.RefreshToken,
	})
	if status, _ := apperror.HTTPStatusAndMessage(err); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d (%v)", status, err)
	}
}
