package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	App    AppConfig
	DB     DBConfig
	JWT    JWTConfig
	Upload UploadConfig
	Admin  AdminSeedConfig
}

type AppConfig struct {
	Env  string
	Port string
}

type DBConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type JWTConfig struct {
	Secret     string
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type UploadConfig struct {
	Dir     string
	MaxSize int64
}

type AdminSeedConfig struct {
	Name     string
	Email    string
	Password string
	Phone    string
	Address  string
}

// Load reads .env (if present) and parses required/optional environment variables.
func Load() (*Config, error) {
	// Ignore missing .env so container/CI environment variables still work cleanly.
	_ = godotenv.Load()

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < 16 {
		return nil, fmt.Errorf("JWT_SECRET wajib diisi minimal 16 karakter")
	}

	dbUser := strings.TrimSpace(os.Getenv("DB_USER"))
	dbName := strings.TrimSpace(os.Getenv("DB_NAME"))
	if dbUser == "" || dbName == "" {
		return nil, fmt.Errorf("DB_USER dan DB_NAME wajib diisi")
	}

	maxOpenConns := getEnvInt("DB_MAX_OPEN_CONNS", 25)
	maxIdleConns := getEnvInt("DB_MAX_IDLE_CONNS", 10)
	connMaxLifeMin := getEnvInt("DB_CONN_MAX_LIFETIME_MINUTES", 30)
	accessTTLMin := getEnvInt("JWT_ACCESS_TTL_MINUTES", 15)
	refreshTTLHours := getEnvInt("JWT_REFRESH_TTL_HOURS", 168)
	maxUploadMB := getEnvInt("MAX_UPLOAD_SIZE_MB", 2)

	cfg := &Config{
		App: AppConfig{
			Env:  getEnv("APP_ENV", "development"),
			Port: getEnv("APP_PORT", "8080"),
		},
		DB: DBConfig{
			Host:            getEnv("DB_HOST", "127.0.0.1"),
			Port:            getEnv("DB_PORT", "3307"),
			User:            dbUser,
			Password:        os.Getenv("DB_PASSWORD"),
			Name:            dbName,
			MaxOpenConns:    maxOpenConns,
			MaxIdleConns:    maxIdleConns,
			ConnMaxLifetime: time.Duration(connMaxLifeMin) * time.Minute,
		},
		JWT: JWTConfig{
			Secret:     jwtSecret,
			Issuer:     getEnv("JWT_ISSUER", "panenin-api"),
			AccessTTL:  time.Duration(accessTTLMin) * time.Minute,
			RefreshTTL: time.Duration(refreshTTLHours) * time.Hour,
		},
		Upload: UploadConfig{
			Dir:     getEnv("UPLOAD_DIR", "uploads"),
			MaxSize: int64(maxUploadMB) * 1024 * 1024,
		},
		Admin: AdminSeedConfig{
			Name:     getEnv("ADMIN_NAME", "Admin Panenin"),
			Email:    getEnv("ADMIN_EMAIL", "admin@panenin.id"),
			Password: os.Getenv("ADMIN_PASSWORD"),
			Phone:    getEnv("ADMIN_PHONE", "081200000000"),
			Address:  getEnv("ADMIN_ADDRESS", "Kantor Pusat Panenin"),
		},
	}

	return cfg, nil
}

// DSN builds the MySQL DSN used by GORM and database/sql.
func (d DBConfig) DSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC",
		d.User, d.Password, d.Host, d.Port, d.Name,
	)
}

// MigrateDSN builds the MySQL DSN with multiStatements=true for golang-migrate.
func (d DBConfig) MigrateDSN() string {
	return d.DSN() + "&multiStatements=true"
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
