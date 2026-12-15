package jwt_test

import (
	"testing"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
)

func TestGenerateAndParseAccessToken(t *testing.T) {
	mgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)

	token, err := mgr.GenerateAccessToken(42, model.RoleSeller)
	if err != nil {
		t.Fatalf("expected no error generating token, got: %v", err)
	}

	claims, err := mgr.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("expected valid token, got error: %v", err)
	}
	if claims.UserID != 42 {
		t.Fatalf("expected user_id=42, got %d", claims.UserID)
	}
	if claims.Role != model.RoleSeller {
		t.Fatalf("expected role=seller, got %s", claims.Role)
	}
	if mgr.AccessTTLSeconds() != 900 {
		t.Fatalf("expected access TTL 900s, got %d", mgr.AccessTTLSeconds())
	}
}

func TestParseAccessToken_RejectsInvalidTokens(t *testing.T) {
	mgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)
	otherMgr := jwt.NewManager("different-secret-key-for-testing-5678", "panenin-api", 15*time.Minute, 7*24*time.Hour)

	t.Run("wrong secret", func(t *testing.T) {
		tok, err := otherMgr.GenerateAccessToken(1, model.RoleBuyer)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := mgr.ParseAccessToken(tok); err == nil {
			t.Fatal("expected error for token signed with wrong secret")
		}
	})

	t.Run("expired token", func(t *testing.T) {
		expiredMgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", -1*time.Minute, time.Hour)
		tok, err := expiredMgr.GenerateAccessToken(1, model.RoleBuyer)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := mgr.ParseAccessToken(tok); err == nil {
			t.Fatal("expected error for expired token")
		}
	})

	t.Run("alg none rejected", func(t *testing.T) {
		tok := jwtv5.NewWithClaims(jwtv5.SigningMethodNone, jwt.Claims{
			UserID: 1,
			Role:   model.RoleAdmin,
		})
		unsigned, err := tok.SignedString(jwtv5.UnsafeAllowNoneSignatureType)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := mgr.ParseAccessToken(unsigned); err == nil {
			t.Fatal("expected error for alg=none token")
		}
	})
}

func TestGenerateAndHashRefreshToken(t *testing.T) {
	mgr := jwt.NewManager("super-secret-key-for-testing-1234", "panenin-api", 15*time.Minute, 7*24*time.Hour)

	plain1, hash1, err := mgr.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	plain2, hash2, err := mgr.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if plain1 == plain2 || hash1 == hash2 {
		t.Fatal("expected unique random refresh tokens")
	}
	if len(hash1) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex hash, got len=%d", len(hash1))
	}
	if jwt.HashRefreshToken(plain1) != hash1 {
		t.Fatal("expected HashRefreshToken to match generated hash")
	}
}
