# Panenin API

Backend REST API berbasis Go untuk marketplace hasil pertanian yang menghubungkan petani (*seller*) langsung dengan pembeli (*buyer*), dilengkapi autentikasi JWT + rotasi refresh token, manajemen katalog & upload gambar lokal, keranjang belanja, checkout multi-petani dengan proteksi *anti-overselling* (`SELECT ... FOR UPDATE`), siklus hidup pesanan dengan *rollback* stok atomik, serta monitoring & moderasi Admin.

## Tech Stack

- **Bahasa**: Go 1.22+
- **HTTP Router**: `github.com/go-chi/chi/v5`
- **Database**: MySQL 8.0 (`gorm.io/gorm` + `gorm.io/driver/mysql`)
- **Migrasi**: `golang-migrate` (`migrations/`)
- **Validasi**: `github.com/go-playground/validator/v10`
- **Auth**: JWT (`golang-jwt/jwt/v5`) + `bcrypt` + SHA-256 refresh token rotation
- **Storage**: Local filesystem (`uploads/`) dengan MIME sniffing & batas ukuran 2 MB

## Struktur Direktori

```text
Panenin/
├── bruno/                  # Koleksi Bruno untuk testing semua endpoint API
├── cmd/
│   ├── main.go             # Entry point HTTP server & graceful shutdown
│   ├── migrate/            # CLI migrasi database up/down
│   └── seed/               # CLI seeder akun Admin awal
├── docs/
│   ├── PRD.md              # Product Requirements Document
│   └── openapi.yaml        # Spesifikasi OpenAPI 3.0.3
├── internal/
│   ├── config/             # Loader konfigurasi .env
│   ├── database/           # Koneksi MySQL & connection pool
│   ├── handler/            # HTTP handler & validasi request
│   ├── middleware/         # JWT Auth, RBAC guard, Recoverer
│   ├── model/              # Entity GORM & request/response DTO
│   ├── pkg/                # apperror, jwt, response, storage, validator
│   ├── repository/         # Akses database & transaksi MySQL
│   ├── router/             # Definisi route Chi & middleware chain
│   └── service/            # Logika bisnis & orkestrasi transaksi
├── migrations/             # File SQL up/down
├── docker-compose.yml      # Container MySQL 8.0 untuk development
└── Makefile                # Shortcut perintah harian
```

## Menjalankan Secara Lokal

### Prasyarat
- Go 1.22+
- Docker & Docker Compose (untuk MySQL 8.0)

### Langkah Setup

1. **Salin konfigurasi environment**:
   ```bash
   cp .env.example .env
   ```
   Sesuaikan nilai di `.env` (terutama `JWT_SECRET` minimal 32 karakter).

2. **Jalankan MySQL via Docker Compose**:
   ```bash
   make db-up
   ```

3. **Jalankan migrasi database**:
   ```bash
   make migrate-up
   ```

4. **Buat akun Admin awal (seeder)**:
   ```bash
   make seed
   ```
   Kredensial default mengikuti `.env` (`admin@panenin.id` / `AdminPanenin123!`).

5. **Jalankan server API**:
   ```bash
   make run
   ```
   Server berjalan di `http://localhost:8080`. Cek kesehatan server lewat `GET /health`.

## Perintah Makefile

| Perintah | Deskripsi |
|---|---|
| `make db-up` | Menjalankan container MySQL 8.0 di background |
| `make db-down` | Menghentikan container MySQL |
| `make migrate-up` | Menjalankan seluruh migrasi database |
| `make migrate-down` | Rollback 1 langkah migrasi terakhir |
| `make seed` | Membuat akun Admin awal (idempoten) |
| `make run` | Menjalankan server Panenin API |
| `make test` | Menjalankan seluruh test suite dengan `-race` |

## Ringkasan Endpoint (`/api/v1`)

Dokumentasi kontrak lengkap tersedia di [`docs/openapi.yaml`](docs/openapi.yaml) dan [`docs/PRD.md`](docs/PRD.md).

- **Health & Media**: `GET /health`, `GET /uploads/{filename}`
- **Auth**: `POST /api/v1/auth/register`, `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`
- **Catalog (Public)**: `GET /api/v1/products`, `GET /api/v1/products/{id}`
- **Seller Products**: `GET /api/v1/seller/products`, `POST /api/v1/products`, `PUT /api/v1/products/{id}`, `DELETE /api/v1/products/{id}`, `PATCH /api/v1/products/{id}/status`, `POST /api/v1/products/{id}/image`
- **Buyer Cart**: `GET /api/v1/cart`, `POST /api/v1/cart/items`, `PATCH /api/v1/cart/items/{id}`, `DELETE /api/v1/cart/items/{id}`
- **Buyer Orders**: `POST /api/v1/checkout`, `GET /api/v1/orders`, `GET /api/v1/orders/{id}`, `PATCH /api/v1/orders/{id}/cancel`, `PATCH /api/v1/orders/{id}/complete`
- **Seller Orders**: `GET /api/v1/seller/orders`, `GET /api/v1/seller/orders/{id}`, `PATCH /api/v1/seller/orders/{id}/confirm`, `PATCH /api/v1/seller/orders/{id}/reject`
- **Admin**: `GET /api/v1/admin/products`, `PATCH /api/v1/admin/products/{id}/status`, `GET /api/v1/admin/users`, `GET /api/v1/admin/orders`

## Pengujian

### Automated Tests (Go)
Jalankan seluruh unit test, concurrency anti-overselling test, rollback stok, dan matriks RBAC:
```bash
go test -race ./...
go vet ./...
go build ./...
```

### API Testing dengan Bruno
Koleksi siap pakai tersedia di folder [`bruno/`](bruno/):
1. Buka aplikasi **Bruno** → **Open Collection** → pilih folder `bruno/`.
2. Pilih environment **Local** (`baseUrl: http://localhost:8080`).
3. Jalankan berurutan dari folder `01 Health` → `02 Auth` (`Register` & `Login` untuk buyer/seller/admin). Access token, refresh token, `productId`, `cartItemId`, dan `orderId` akan tersimpan otomatis ke environment melalui post-response script.
4. Lanjutkan pengujian ke `03 Catalog`, `04 Seller Products`, `05 Buyer Cart`, `06 Buyer Orders`, `07 Seller Orders`, hingga `08 Admin`.
