package repository

import (
	"context"
	"errors"
	"time"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/apperror"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RefreshTokenRepository defines persistence operations for refresh token lifecycle.
type RefreshTokenRepository interface {
	Create(ctx context.Context, token *model.RefreshToken) error
	Rotate(ctx context.Context, oldTokenHash string, newToken *model.RefreshToken) (*model.User, error)
	Revoke(ctx context.Context, tokenHash string, userID uint64) error
}

type refreshTokenRepository struct {
	db *gorm.DB
}

func NewRefreshTokenRepository(db *gorm.DB) RefreshTokenRepository {
	return &refreshTokenRepository{db: db}
}

func (r *refreshTokenRepository) Create(ctx context.Context, token *model.RefreshToken) error {
	if err := r.db.WithContext(ctx).Create(token).Error; err != nil {
		return apperror.Internal("Gagal menyimpan refresh token", err)
	}
	return nil
}

// Rotate atomically validates, revokes the old refresh token (with FOR UPDATE), and stores the new one.
func (r *refreshTokenRepository) Rotate(ctx context.Context, oldTokenHash string, newToken *model.RefreshToken) (*model.User, error) {
	var owner model.User

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token_hash = ?", oldTokenHash).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.Unauthorized("Refresh token tidak valid")
		}
		if err != nil {
			return apperror.Internal("Gagal memvalidasi refresh token", err)
		}

		now := time.Now().UTC()
		if existing.RevokedAt != nil || !existing.ExpiresAt.After(now) {
			return apperror.Unauthorized("Refresh token sudah dicabut atau kedaluwarsa")
		}

		if err := tx.First(&owner, existing.UserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperror.Unauthorized("Pengguna tidak ditemukan")
			}
			return apperror.Internal("Gagal mengambil data pengguna", err)
		}

		if err := tx.Model(&model.RefreshToken{}).
			Where("id = ?", existing.ID).
			Update("revoked_at", now).Error; err != nil {
			return apperror.Internal("Gagal mencabut refresh token lama", err)
		}

		newToken.UserID = existing.UserID
		if err := tx.Create(newToken).Error; err != nil {
			return apperror.Internal("Gagal menyimpan refresh token baru", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &owner, nil
}

func (r *refreshTokenRepository) Revoke(ctx context.Context, tokenHash string, userID uint64) error {
	now := time.Now().UTC()
	res := r.db.WithContext(ctx).Model(&model.RefreshToken{}).
		Where("token_hash = ? AND user_id = ? AND revoked_at IS NULL", tokenHash, userID).
		Update("revoked_at", now)
	if res.Error != nil {
		return apperror.Internal("Gagal mencabut refresh token", res.Error)
	}
	if res.RowsAffected == 0 {
		return apperror.Unauthorized("Refresh token tidak valid atau sudah dicabut")
	}
	return nil
}
