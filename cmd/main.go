package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/mohyusfi/Panenin/internal/config"
	"github.com/mohyusfi/Panenin/internal/database"
	"github.com/mohyusfi/Panenin/internal/handler"
	"github.com/mohyusfi/Panenin/internal/pkg/jwt"
	"github.com/mohyusfi/Panenin/internal/pkg/storage"
	"github.com/mohyusfi/Panenin/internal/pkg/validator"
	"github.com/mohyusfi/Panenin/internal/repository"
	"github.com/mohyusfi/Panenin/internal/router"
	"github.com/mohyusfi/Panenin/internal/service"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}

	db, err := database.NewMySQL(cfg.DB, cfg.App.Env)
	if err != nil {
		log.Fatalf("gagal terhubung ke MySQL: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("gagal mengambil sql.DB: %v", err)
	}
	defer sqlDB.Close()

	jwtManager := jwt.NewManager(
		cfg.JWT.Secret,
		cfg.JWT.Issuer,
		cfg.JWT.AccessTTL,
		cfg.JWT.RefreshTTL,
	)
	val := validator.New()

	localStorage, err := storage.NewLocalStorage(cfg.Upload.Dir, cfg.Upload.MaxSize)
	if err != nil {
		log.Fatalf("gagal menyiapkan direktori upload: %v", err)
	}

	userRepo := repository.NewUserRepository(db)
	refreshTokenRepo := repository.NewRefreshTokenRepository(db)
	productRepo := repository.NewProductRepository(db)
	cartRepo := repository.NewCartRepository(db)
	checkoutStore := repository.NewCheckoutStore(db)
	orderRepo := repository.NewOrderRepository(db)

	authService := service.NewAuthService(userRepo, refreshTokenRepo, jwtManager)
	productService := service.NewProductService(productRepo, localStorage)
	cartService := service.NewCartService(cartRepo)
	checkoutService := service.NewCheckoutService(checkoutStore)
	orderService := service.NewOrderService(orderRepo)
	adminService := service.NewAdminService(productRepo, userRepo, orderRepo)

	healthHandler := handler.NewHealthHandler(func(ctx context.Context) error {
		return database.Ping(ctx, db)
	})
	authHandler := handler.NewAuthHandler(authService, val)
	productHandler := handler.NewProductHandler(productService, val, cfg.Upload.MaxSize)
	mediaHandler := handler.NewMediaHandler(localStorage)
	cartHandler := handler.NewCartHandler(cartService, val)
	checkoutHandler := handler.NewCheckoutHandler(checkoutService, val)
	orderHandler := handler.NewOrderHandler(orderService)
	adminHandler := handler.NewAdminHandler(adminService, val)

	appRouter := router.New(router.Dependencies{
		JWTManager:      jwtManager,
		HealthHandler:   healthHandler,
		AuthHandler:     authHandler,
		ProductHandler:  productHandler,
		MediaHandler:    mediaHandler,
		CartHandler:     cartHandler,
		CheckoutHandler: checkoutHandler,
		OrderHandler:    orderHandler,
		AdminHandler:    adminHandler,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.App.Port,
		Handler:           appRouter,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Listen for SIGINT/SIGTERM for graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("Panenin API berjalan di port :%s (env=%s)", cfg.App.Port, cfg.App.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server berhenti dengan error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Menerima sinyal berhenti, memulai graceful shutdown...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("error saat shutdown HTTP server: %v", err)
	}
	closeDB(db)
	log.Println("Server berhenti dengan aman.")
}

func closeDB(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
