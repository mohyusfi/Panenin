package jwt

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
	"github.com/mohyusfi/Panenin/internal/model"
)

// Claims defines the JWT access token payload carrying user_id and role.
type Claims struct {
	UserID uint64         `json:"user_id"`
	Role   model.UserRole `json:"role"`
	jwtv5.RegisteredClaims
}

// Manager issues and verifies access tokens and generates/hashes refresh tokens.
type Manager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewManager(secret, issuer string, accessTTL, refreshTTL time.Duration) *Manager {
	return &Manager{
		secret:     []byte(secret),
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

// AccessTTLSeconds returns access token lifetime in seconds for auth responses.
func (m *Manager) AccessTTLSeconds() int64 {
	return int64(m.accessTTL.Seconds())
}

// RefreshTTL returns refresh token lifetime duration.
func (m *Manager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

// GenerateAccessToken signs an HS256 JWT containing user_id, role, and standard claims.
func (m *Manager) GenerateAccessToken(userID uint64, role model.UserRole) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwtv5.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   strconv.FormatUint(userID, 10),
			IssuedAt:  jwtv5.NewNumericDate(now),
			ExpiresAt: jwtv5.NewNumericDate(now.Add(m.accessTTL)),
		},
	}

	token := jwtv5.NewWithClaims(jwtv5.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("gagal menandatangani access token: %w", err)
	}
	return signed, nil
}

// ParseAccessToken validates the HS256 signature and expiration of an access token.
func (m *Manager) ParseAccessToken(tokenString string) (*Claims, error) {
	token, err := jwtv5.ParseWithClaims(
		tokenString,
		&Claims{},
		func(t *jwtv5.Token) (any, error) {
			if t.Method.Alg() != jwtv5.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("algoritma token tidak didukung: %s", t.Method.Alg())
			}
			return m.secret, nil
		},
		jwtv5.WithIssuer(m.issuer),
		jwtv5.WithValidMethods([]string{jwtv5.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.UserID == 0 {
		return nil, errors.New("claims token tidak valid")
	}

	return claims, nil
}

// GenerateRefreshToken creates a random 32-byte hex token and its SHA-256 hash.
func (m *Manager) GenerateRefreshToken() (plain string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("gagal membuat refresh token acak: %w", err)
	}
	plain = hex.EncodeToString(buf)
	return plain, HashRefreshToken(plain), nil
}

// HashRefreshToken returns the SHA-256 hex digest of a plain refresh token.
func HashRefreshToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
