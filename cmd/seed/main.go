package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/mohyusfi/Panenin/internal/config"
	"github.com/mohyusfi/Panenin/internal/database"
	"github.com/mohyusfi/Panenin/internal/model"
	"github.com/mohyusfi/Panenin/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}

	if len(cfg.Admin.Password) < 8 || len(cfg.Admin.Password) > 72 {
		log.Fatalf("ADMIN_PASSWORD wajib diisi (8-72 karakter)")
	}

	db, err := database.NewMySQL(cfg.DB, cfg.App.Env)
	if err != nil {
		log.Fatalf("gagal koneksi database: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userRepo := repository.NewUserRepository(db)
	email := strings.ToLower(strings.TrimSpace(cfg.Admin.Email))

	existing, err := userRepo.FindByEmail(ctx, email)
	if err != nil {
		log.Fatalf("gagal memeriksa akun admin: %v", err)
	}
	if existing != nil {
		fmt.Printf("Seeder dilewati: akun admin (%s) sudah tersedia (id=%d).\n", email, existing.ID)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.Admin.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("gagal meng-hash password admin: %v", err)
	}

	admin := &model.User{
		Name:         strings.TrimSpace(cfg.Admin.Name),
		Email:        email,
		PasswordHash: string(hash),
		Phone:        strings.TrimSpace(cfg.Admin.Phone),
		Address:      strings.TrimSpace(cfg.Admin.Address),
		Role:         model.RoleAdmin,
	}

	if err := userRepo.Create(ctx, admin); err != nil {
		log.Fatalf("gagal menyimpan akun admin: %v", err)
	}

	fmt.Printf("Akun admin berhasil dibuat: %s (id=%d)\n", admin.Email, admin.ID)
}
