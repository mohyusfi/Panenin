package service

import (
	"context"
	"strings"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

// AuthService defines authentication business operations.
type AuthService interface {
	Register(ctx context.Context, req model.RegisterRequest) (*model.User, error)
	Login(ctx context.Context, req model.LoginRequest) (*model.AuthTokenData, error)
	Refresh(ctx context.Context, req model.RefreshTokenRequest) (*model.AuthTokenData, error)
	Logout(ctx context.Context, userID uint64, req model.LogoutRequest) error
}

type authService struct {
	users         repository.UserRepository
	refreshTokens repository.RefreshTokenRepository
	jwtManager    *jwt.Manager
}

func NewAuthService(
	users repository.UserRepository,
	refreshTokens repository.RefreshTokenRepository,
	jwtManager *jwt.Manager,
) AuthService {
	return &authService{
		users:         users,
		refreshTokens: refreshTokens,
		jwtManager:    jwtManager,
	}
}

func (s *authService) Register(ctx context.Context, req model.RegisterRequest) (*model.User, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	existing, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.Conflict("Email sudah terdaftar")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperror.Internal("Gagal memproses password", err)
	}

	user := &model.User{
		Name:         strings.TrimSpace(req.Name),
		Email:        email,
		PasswordHash: string(hash),
		Phone:        strings.TrimSpace(req.Phone),
		Address:      strings.TrimSpace(req.Address),
		Role:         model.UserRole(req.Role),
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *authService) Login(ctx context.Context, req model.LoginRequest) (*model.AuthTokenData, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, apperror.Unauthorized("Email atau password salah")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, apperror.Unauthorized("Email atau password salah")
	}

	accessToken, err := s.jwtManager.GenerateAccessToken(user.ID, user.Role)
	if err != nil {
		return nil, apperror.Internal("Gagal membuat access token", err)
	}

	plainRefresh, hashRefresh, err := s.jwtManager.GenerateRefreshToken()
	if err != nil {
		return nil, apperror.Internal("Gagal membuat refresh token", err)
	}

	rt := &model.RefreshToken{
		UserID:    user.ID,
		TokenHash: hashRefresh,
		ExpiresAt: time.Now().UTC().Add(s.jwtManager.RefreshTTL()),
	}
	if err := s.refreshTokens.Create(ctx, rt); err != nil {
		return nil, err
	}

	return s.buildTokenData(accessToken, plainRefresh, *user), nil
}

func (s *authService) Refresh(ctx context.Context, req model.RefreshTokenRequest) (*model.AuthTokenData, error) {
	oldPlain := strings.TrimSpace(req.RefreshToken)
	if oldPlain == "" {
		return nil, apperror.Unauthorized("Refresh token tidak valid")
	}
	oldHash := jwt.HashRefreshToken(oldPlain)

	newPlain, newHash, err := s.jwtManager.GenerateRefreshToken()
	if err != nil {
		return nil, apperror.Internal("Gagal membuat refresh token baru", err)
	}

	newRecord := &model.RefreshToken{
		TokenHash: newHash,
		ExpiresAt: time.Now().UTC().Add(s.jwtManager.RefreshTTL()),
	}

	user, err := s.refreshTokens.Rotate(ctx, oldHash, newRecord)
	if err != nil {
		return nil, err
	}

	accessToken, err := s.jwtManager.GenerateAccessToken(user.ID, user.Role)
	if err != nil {
		return nil, apperror.Internal("Gagal membuat access token", err)
	}

	return s.buildTokenData(accessToken, newPlain, *user), nil
}

func (s *authService) Logout(ctx context.Context, userID uint64, req model.LogoutRequest) error {
	plain := strings.TrimSpace(req.RefreshToken)
	if plain == "" {
		return apperror.Unauthorized("Refresh token tidak valid")
	}
	return s.refreshTokens.Revoke(ctx, jwt.HashRefreshToken(plain), userID)
}

func (s *authService) buildTokenData(accessToken, refreshToken string, user model.User) *model.AuthTokenData {
	return &model.AuthTokenData{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    s.jwtManager.AccessTTLSeconds(),
		User:         user,
	}
}
