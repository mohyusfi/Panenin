package validator_test

import (
	"testing"

	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
)

func TestValidator_RegisterRequest(t *testing.T) {
	v := validator.New()

	t.Run("valid buyer registration", func(t *testing.T) {
		req := model.RegisterRequest{
			Name:     "Siti Aminah",
			Email:    "siti@buyer.id",
			Password: "password123",
			Phone:    "081234567890",
			Address:  "Jl. Dago No. 10, Bandung",
			Role:     "buyer",
		}
		if errs := v.Struct(req); errs != nil {
			t.Fatalf("expected no validation errors, got: %v", errs)
		}
	})

	t.Run("rejects admin role", func(t *testing.T) {
		req := model.RegisterRequest{
			Name:     "Hacker",
			Email:    "hacker@example.com",
			Password: "password123",
			Phone:    "081234567890",
			Address:  "Jl. Merdeka No. 1",
			Role:     "admin",
		}
		errs := v.Struct(req)
		if errs == nil {
			t.Fatal("expected validation error when role=admin")
		}
		if _, ok := errs["role"]; !ok {
			t.Fatalf("expected error on json field 'role', got keys: %v", errs)
		}
	})

	t.Run("rejects short password and bad email", func(t *testing.T) {
		req := model.RegisterRequest{
			Name:     "A",
			Email:    "bukan-email",
			Password: "123",
			Phone:    "081234567890",
			Address:  "Bandung",
			Role:     "seller",
		}
		errs := v.Struct(req)
		if errs == nil {
			t.Fatal("expected validation errors")
		}
		for _, field := range []string{"name", "email", "password"} {
			if _, ok := errs[field]; !ok {
				t.Fatalf("expected validation error for field %q, got %v", field, errs)
			}
		}
	})
}
