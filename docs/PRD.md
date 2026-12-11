# Product Requirements Document (PRD) — Panenin API

- **Versi Dokumen**: 1.0
- **Tanggal**: 11 Desember 2026
- **Status**: Disetujui untuk Implementasi
- **Target Proyek**: Portfolio / Backend REST API siap dikembangkan & terstandar produksi

---

## 1. Ringkasan Produk & Tujuan

### 1.1 Latar Belakang
Petani (*seller*) sering kesulitan memasarkan hasil panen secara langsung ke pembeli (*buyer*) tanpa perantara panjang, sementara pembeli membutuhkan kepastian ketersediaan stok, transparansi harga, dan kejelasan status pesanan.

**Panenin API** adalah layanan backend REST API berbasis Go yang menghubungkan petani dan pembeli dalam satu platform marketplace hasil pertanian, lengkap dengan sistem otentikasi JWT, manajemen katalog produk, keranjang belanja (*cart*), checkout multi-petani yang aman dari *overselling*, pengelolaan pesanan oleh petani, serta moderasi produk oleh admin.

### 1.2 Sasaran Pengguna
1. **Buyer (Pembeli)**: Melihat katalog hasil panen aktif, mengelola keranjang, melakukan checkout, memantau pesanan, membatalkan pesanan yang masih `pending`, dan mengonfirmasi pesanan selesai (`completed`).
2. **Seller (Petani)**: Mengelola produk hasil panen sendiri (CRUD, *soft-delete*, upload gambar, atur status `active`/`inactive`) serta memproses pesanan masuk (`confirm`/`reject`).
3. **Admin**: Memantau seluruh produk (termasuk `inactive` & `suspended`), daftar pengguna, dan daftar pesanan secara *read-only*, serta melakukan moderasi dengan mengaktifkan atau menonaktifkan (`suspended`) produk tertentu.

### 1.3 Prinsip Desain Utama
- **Transaksi Aman dari Overselling**: Pengurangan stok saat checkout dilakukan dalam transaksi database dengan penguncian baris (`SELECT ... FOR UPDATE`) yang terurut untuk mencegah *race condition* dan *deadlock*.
- **Pemisahan Role Tegas**: Middleware RBAC memastikan setiap role hanya dapat mengakses resource sesuai kewenangannya; Admin sengaja dibatasi agar tidak dapat mengubah data produk ataupun ikut bertransaksi.
- **Arsitektur Layered Bersih**: Pemisahan jelas antara `handler` (HTTP/validasi), `service` (logika bisnis & transaksi), `repository` (akses database), dan `model` (entitas/DTO).

---

## 2. Tech Stack & Arsitektur Sistem

### 2.1 Tech Stack
| Komponen | Teknologi / Library | Catatan Penggunaan |
|---|---|---|
| Bahasa | Go | Go 1.22+ |
| HTTP Router | `github.com/go-chi/chi/v5` | Routing modular, URL param, middleware chain |
| Database | MySQL 8.x | Penyimpanan relasional & transaksi ACID |
| ORM | `gorm.io/gorm` + `gorm.io/driver/mysql` | Query builder, relasi, *soft delete*, *row locking* |
| Migrasi DB | `golang-migrate` | File migrasi `.sql` terpisah di `migrations/` |
| Validasi Input | `github.com/go-playground/validator/v10` | Validasi struct request JSON |
| Auth & Security | `github.com/golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt` | Access & Refresh Token, hashing password |
| Upload Gambar | Local Filesystem (`uploads/`) | Disajikan statis via `GET /uploads/{filename}` |

### 2.2 Struktur Direktori Proyek
Mengikuti struktur dasar yang sudah disiapkan di repositori:

```text
Panenin/
├── cmd/
│   └── main.go                  # Entry point server, wiring dependencies, graceful shutdown
├── internal/
│   ├── config/                  # Loader konfigurasi .env (DB, JWT, Server, Upload)
│   ├── middleware/              # JWT Auth, Role Guard (RBAC), Request Logger, Recoverer
│   ├── model/                   # Struct GORM entity, request/response DTO, enum konstanta
│   ├── repository/              # Akses database MySQL via GORM
│   ├── service/                 # Logika bisnis, validasi alur, DB transaction
│   └── handler/                 # HTTP handler Chi, parsing JSON/multipart, response envelope
├── migrations/                  # File SQL up/down untuk golang-migrate
├── uploads/                     # Penyimpanan file gambar produk lokal (di-gitignore)
├── docs/
│   └── PRD.md                   # Dokumen ini
├── .env.example
├── go.mod
└── go.sum
```

### 2.3 Alur Request (Layered Architecture)

```mermaid
flowchart LR
    Client["Client (Buyer / Seller / Admin)"] --> Router["Chi Router + Global Middleware"]
    Router --> AuthMW["Auth & RBAC Middleware"]
    AuthMW --> Handler["Handler (Parse & Validate DTO)"]
    Handler --> Service["Service (Business Logic & DB Tx)"]
    Service --> Repo["Repository (GORM Queries)"]
    Repo --> MySQL[("MySQL Database")]
    Handler --> Storage[("Local Disk uploads/")]
```

---

## 3. Role & Matriks Hak Akses (RBAC)

| Kemampuan / Fitur | Public (Tanpa Login) | Buyer | Seller | Admin |
|---|:---:|:---:|:---:|:---:|
| Register (`buyer` / `seller`) & Login | ✅ | ✅ | ✅ | ✅ |
| Refresh Token & Logout | ❌ | ✅ | ✅ | ✅ |
| Lihat Katalog & Detail Produk (`active`) | ✅ | ✅ | ✅ | ✅ |
| Kelola Cart (lihat, tambah, ubah, hapus) | ❌ | ✅ | ❌ | ❌ |
| Checkout & Buat Pesanan | ❌ | ✅ | ❌ | ❌ |
| Lihat Pesanan Sendiri (Buyer) | ❌ | ✅ | ❌ | ❌ |
| Cancel Order (`pending`) & Complete Order (`confirmed`) | ❌ | ✅ | ❌ | ❌ |
| Lihat Daftar Produk Sendiri (termasuk `inactive`/`suspended`) | ❌ | ❌ | ✅ | ❌ |
| Buat, Edit, Soft-Delete Produk Sendiri | ❌ | ❌ | ✅ | ❌ |
| Upload Gambar Produk Sendiri | ❌ | ❌ | ✅ | ❌ |
| Ubah Status Produk Sendiri (`active` ↔ `inactive`) | ❌ | ❌ | ✅ *(kecuali `suspended`)* | ❌ |
| Lihat Pesanan Masuk (Seller) | ❌ | ❌ | ✅ | ❌ |
| Konfirmasi / Tolak Pesanan Masuk (`pending`) | ❌ | ❌ | ✅ | ❌ |
| Read Semua Produk (termasuk `inactive` & `suspended`) | ❌ | ❌ | ❌ | ✅ |
| Read Semua User & Semua Order | ❌ | ❌ | ❌ | ✅ |
| Toggle Moderasi Produk (`active` ↔ `suspended`) | ❌ | ❌ | ❌ | ✅ |

> **Aturan Khusus Admin:**
> - Akun `admin` **tidak dapat** dibuat melalui endpoint `POST /api/v1/auth/register`. Akun `admin` dibuat melalui DB seeder / perintah CLI setup.
> - Admin **hanya** memiliki akses **Read** (produk, user, order) dan **Nonaktifkan/Aktifkan kembali produk** (`suspended` ↔ `active`). Admin tidak boleh mengedit detail produk, menghapus produk, atau melakukan transaksi.

---

## 4. Kebutuhan Fungsional & Acceptance Criteria

### 4.1 Modul 1 — Autentikasi & Manajemen Sesi (JWT)
1. **Register (`POST /api/v1/auth/register`)**:
   - Input: `name`, `email`, `password` (min. 8 karakter), `phone`, `address`, `role` (`buyer` atau `seller`).
   - Menolak `role = admin` atau nilai selain `buyer`/`seller` dengan status `422 Unprocessable Entity`.
   - Menolak email duplikat dengan status `409 Conflict`.
   - Password di-hash menggunakan `bcrypt`.
2. **Login (`POST /api/v1/auth/login`)**:
   - Input: `email`, `password`.
   - Mengembalikan **Access Token** (berlaku **15 menit**, membawa `user_id`, `role`, `exp`) dan **Refresh Token** (berlaku **7 hari**).
   - Refresh token disimpan di tabel `refresh_tokens` dalam bentuk hash **SHA-256** (bukan plaintext).
3. **Refresh Token (`POST /api/v1/auth/refresh`)**:
   - Memvalidasi refresh token terhadap record DB (`revoked_at IS NULL` dan `expires_at > NOW()`).
   - Menerapkan **token rotation**: token lama dicabut (`revoked_at = NOW()`) dan diterbitkan pasangan Access + Refresh Token baru.
4. **Logout (`POST /api/v1/auth/logout`)**:
   - Membutuhkan user login; mencabut refresh token terkait di database (`revoked_at = NOW()`).

### 4.2 Modul 2 — Katalog & Produk Pertanian (CRUD)
1. **Katalog Publik (`GET /api/v1/products`, `GET /api/v1/products/{id}`)**:
   - Hanya menampilkan produk dengan `status = 'active'` dan `deleted_at IS NULL`.
   - Mendukung query parameter:
     - `search`: pencarian pada `name` atau `description`.
     - `category`: filter (`sayur`, `buah`, `beras`, `rempah`, `palawija`, `lainnya`).
     - `location`: filter lokasi petani.
     - `sort`: `newest`, `price_asc`, `price_desc`.
     - `page` (default `1`) & `limit` (default `10`, maks `50`).
2. **CRUD Produk Seller**:
   - `GET /api/v1/seller/products`: melihat semua produk milik sendiri (termasuk `inactive` dan `suspended`).
   - `POST /api/v1/products`: membuat produk baru (`name`, `description`, `category`, `price` > 0 dalam IDR, `stock` >= 0, `unit` dalam `kg`/`gram`/`ikat`/`karung`/`ton`/`pcs`, `location`). Default status: `active`.
   - `PUT /api/v1/products/{id}`: hanya pemilik (`seller_id == current_user.id`) yang boleh mengubah detail produk.
   - `DELETE /api/v1/products/{id}`: melakukan *soft delete* (`deleted_at`) milik sendiri agar riwayat `order_items` tetap utuh.
3. **Status Produk 3 Kondisi (`PATCH /api/v1/products/{id}/status`)**:
   - Nilai status: `active`, `inactive`, `suspended`.
   - Seller hanya boleh mengubah status produk miliknya antara `active` ↔ `inactive`.
   - **Aturan Kunci Moderasi**: Jika status produk saat ini adalah `suspended` (dinonaktifkan admin), seller **dilarang** mengubah statusnya (`403 Forbidden`).
4. **Upload Gambar Produk (`POST /api/v1/products/{id}/image`)**:
   - Menerima `multipart/form-data` dengan field `image`.
   - Validasi: ukuran maksimal **2 MB**, tipe konten terverifikasi via *MIME sniffing* (`image/jpeg`, `image/png`, `image/webp`).
   - File disimpan di `uploads/` dengan nama acak (UUID + ekstensi aman) untuk mencegah *overwrite* dan *path traversal*.
   - Jika produk sudah punya gambar sebelumnya, file lama dihapus dari disk setelah update DB berhasil.
   - Dapat diakses publik melalui `GET /uploads/{filename}`.

### 4.3 Modul 3 — Keranjang & Checkout ("Buy Product")
1. **Manajemen Cart (`/api/v1/cart`, `/api/v1/cart/items`, `/api/v1/cart/items/{id}`)**:
   - Hanya untuk role `buyer`.
   - Buyer tidak boleh menambahkan produk yang statusnya bukan `active`, sudah di-soft-delete, atau `stock < quantity`.
   - Jika produk yang sama ditambahkan ulang ke cart, `quantity` dijumlahkan (tetap divalidasi tidak melebihi `stock` tersedia).
2. **Checkout dengan Auto-Split per Seller (`POST /api/v1/checkout`)**:
   - Input: `shipping_address`, `notes` (opsional). Memproses seluruh item di cart buyer (atau daftar `cart_item_ids` terpilih jika dikirim).
   - **Auto-Split**: Item di cart dikelompokkan berdasarkan `seller_id` produk. Satu checkout dapat menghasilkan 1 atau lebih `orders` (1 order per petani).
   - **Proteksi Concurrency & Integritas (dalam 1 DB Transaction)**:
     1. Ambil item cart buyer; jika kosong kembalikan `400 Bad Request`.
     2. Urutkan `product_id` secara ascending (`ORDER BY id ASC`) lalu kunci baris produk dengan `SELECT ... FOR UPDATE` untuk mencegah *deadlock*.
     3. Validasi ulang tiap produk: `deleted_at IS NULL`, `status == 'active'`, dan `stock >= quantity`. Jika salah satu gagal, **seluruh transaksi di-rollback** dan kembalikan error spesifik (`409 Conflict` / `422`).
     4. Kurangi `products.stock` sesuai `quantity`.
     5. Buat record `orders` per `seller_id` (dengan `order_code` unik `PN-YYYYMMDD-XXXXXX` dan status awal `pending`) beserta `order_items` yang menyimpan *snapshot* `product_name`, `unit`, dan `unit_price` saat checkout.
     6. Hapus item yang sudah di-checkout dari `cart_items`.

### 4.4 Modul 4 — Pengelolaan Pesanan ("Jual Product" & Konfirmasi Buyer)
1. **State Machine Status Order**:

```mermaid
stateDiagram-v2
    [*] --> pending : "Buyer checkout (stok dipotong)"
    pending --> confirmed : "Seller konfirmasi"
    pending --> rejected : "Seller tolak (stok dikembalikan)"
    pending --> cancelled : "Buyer batalkan (stok dikembalikan)"
    confirmed --> completed : "Buyer terima barang"
    rejected --> [*]
    cancelled --> [*]
    completed --> [*]
```

2. **Aksi Seller ("Jual Product")**:
   - `GET /api/v1/seller/orders` & `GET /api/v1/seller/orders/{id}`: melihat daftar & detail pesanan yang masuk ke produknya (mendukung filter `status`).
   - `PATCH /api/v1/seller/orders/{id}/confirm`: mengubah `pending` → `confirmed`.
   - `PATCH /api/v1/seller/orders/{id}/reject`: mengubah `pending` → `rejected` dalam DB transaction sekaligus **mengembalikan stok** ke tabel `products`.
3. **Aksi Buyer**:
   - `GET /api/v1/orders` & `GET /api/v1/orders/{id}`: melihat riwayat & detail pesanan miliknya.
   - `PATCH /api/v1/orders/{id}/cancel`: hanya boleh saat status masih `pending`. Mengubah status → `cancelled` dalam DB transaction sekaligus **mengembalikan stok** ke `products`.
   - `PATCH /api/v1/orders/{id}/complete`: hanya boleh saat status `confirmed`. Mengubah status → `completed`.
4. **Aturan Transisi Invalid**: Setiap percobaan transisi status di luar diagram di atas harus ditolak dengan `409 Conflict` atau `422 Unprocessable Entity`.

### 4.5 Modul 5 — Moderasi & Monitoring Admin
1. `GET /api/v1/admin/products`: membaca seluruh produk (mendukung filter `status`: `active`, `inactive`, `suspended`, `category`, `seller_id`, `search`, dan pagination).
2. `PATCH /api/v1/admin/products/{id}/status`: admin mengubah status moderasi produk (`suspended` ↔ `active`).
   - Jika produk di-`suspended`, produk langsung hilang dari katalog publik dan tidak bisa di-checkout walau sudah ada di cart buyer.
3. `GET /api/v1/admin/users`: membaca daftar seluruh user (mendukung filter `role` & pagination; `password_hash` wajib disembunyikan).
4. `GET /api/v1/admin/orders`: membaca daftar seluruh order lintas buyer dan seller (mendukung filter `status` & pagination).

---

## 5. Model Data & ERD

### 5.1 Entity Relationship Diagram

```mermaid
erDiagram
    users ||--o{ refresh_tokens : "memiliki"
    users ||--o{ products : "menjual (seller_id)"
    users ||--o{ cart_items : "menyimpan (buyer_id)"
    products ||--o{ cart_items : "ada di"
    users ||--o{ orders : "membeli (buyer_id)"
    users ||--o{ orders : "menerima (seller_id)"
    orders ||--|{ order_items : "berisi"
    products ||--o{ order_items : "dirujuk"

    users {
        bigint id PK
        varchar name
        varchar email UK
        varchar password_hash
        varchar phone
        text address
        enum role
        timestamp created_at
        timestamp updated_at
    }

    refresh_tokens {
        bigint id PK
        bigint user_id FK
        varchar token_hash UK
        timestamp expires_at
        timestamp revoked_at
        timestamp created_at
    }

    products {
        bigint id PK
        bigint seller_id FK
        varchar name
        text description
        enum category
        bigint price
        int stock
        enum unit
        varchar location
        varchar image_path
        enum status
        timestamp created_at
        timestamp updated_at
        timestamp deleted_at
    }

    cart_items {
        bigint id PK
        bigint buyer_id FK
        bigint product_id FK
        int quantity
        timestamp created_at
        timestamp updated_at
    }

    orders {
        bigint id PK
        varchar order_code UK
        bigint buyer_id FK
        bigint seller_id FK
        bigint total_price
        text shipping_address
        text notes
        enum status
        timestamp created_at
        timestamp updated_at
    }

    order_items {
        bigint id PK
        bigint order_id FK
        bigint product_id FK
        varchar product_name
        varchar unit
        bigint unit_price
        int quantity
        bigint subtotal
    }
```

### 5.2 Catatan Skema & Index Penting
- `users.email`: `UNIQUE INDEX`
- `refresh_tokens.token_hash`: `UNIQUE INDEX`; index tambahan pada `user_id`
- `products`:
  - `price`: `BIGINT UNSIGNED` (satuan Rupiah, tanpa floating-point rounding issue)
  - `status`: `ENUM('active', 'inactive', 'suspended') DEFAULT 'active'`
  - Index komposit pada `(status, deleted_at, category)` untuk mempercepat query katalog publik, dan index pada `seller_id`.
- `cart_items`: `UNIQUE INDEX` pada `(buyer_id, product_id)` agar 1 produk hanya punya 1 baris per keranjang buyer.
- `orders.order_code`: `UNIQUE INDEX` (format `PN-YYYYMMDD-XXXXXX`), index pada `buyer_id`, `seller_id`, dan `status`.

---

## 6. Kontrak API (Ringkasan Endpoint)

### 6.1 Standar Response Envelope
Seluruh endpoint menggunakan format JSON yang konsisten:

**Sukses (single / list dengan pagination):**
```json
{
  "success": true,
  "message": "Berhasil mengambil daftar produk",
  "data": [...],
  "meta": {
    "page": 1,
    "limit": 10,
    "total_items": 42,
    "total_pages": 5
  }
}
```

**Error (validasi / bisnis / auth):**
```json
{
  "success": false,
  "message": "Validasi input gagal",
  "errors": {
    "price": "harga harus lebih besar dari 0"
  }
}
```

Mapping HTTP Status Code:
- `200 OK`, `201 Created`
- `400 Bad Request` (JSON rusak / parameter tidak valid / cart kosong)
- `401 Unauthorized` (token hilang, tidak valid, atau kedaluwarsa)
- `403 Forbidden` (role tidak berhak / bukan pemilik resource / produk dikunci admin)
- `404 Not Found` (resource tidak ditemukan)
- `409 Conflict` (email duplikat / stok tidak cukup / transisi status order tidak valid)
- `422 Unprocessable Entity` (gagal validasi `go-playground/validator`)
- `500 Internal Server Error`

### 6.2 Daftar Endpoint (`/api/v1`)

| Grup | Method & Path | Role | Deskripsi Singkat |
|---|---|---|---|
| **Health** | `GET /health` | Public | Cek status server & koneksi DB |
| **Auth** | `POST /api/v1/auth/register` | Public | Daftar akun `buyer` atau `seller` |
| **Auth** | `POST /api/v1/auth/login` | Public | Login & dapatkan Access + Refresh Token |
| **Auth** | `POST /api/v1/auth/refresh` | Public | Rotasi Refresh Token untuk token baru |
| **Auth** | `POST /api/v1/auth/logout` | Auth | Cabut Refresh Token aktif |
| **Katalog** | `GET /api/v1/products` | Public | List produk `active` (search, filter, sort, pagination) |
| **Katalog** | `GET /api/v1/products/{id}` | Public | Detail produk `active` |
| **Media** | `GET /uploads/{filename}` | Public | Akses file gambar produk lokal |
| **Seller Product** | `GET /api/v1/seller/products` | Seller | List semua produk milik seller sendiri |
| **Seller Product** | `POST /api/v1/products` | Seller | Tambah produk baru |
| **Seller Product** | `PUT /api/v1/products/{id}` | Seller | Update detail produk milik sendiri |
| **Seller Product** | `DELETE /api/v1/products/{id}` | Seller | Soft-delete produk milik sendiri |
| **Seller Product** | `PATCH /api/v1/products/{id}/status` | Seller | Toggle `active` ↔ `inactive` (ditolak jika `suspended`) |
| **Seller Product** | `POST /api/v1/products/{id}/image` | Seller | Upload/ganti gambar utama produk (multipart) |
| **Buyer Cart** | `GET /api/v1/cart` | Buyer | Lihat isi keranjang (dikelompokkan / info seller) |
| **Buyer Cart** | `POST /api/v1/cart/items` | Buyer | Tambah produk ke keranjang |
| **Buyer Cart** | `PATCH /api/v1/cart/items/{id}` | Buyer | Ubah quantity item di keranjang |
| **Buyer Cart** | `DELETE /api/v1/cart/items/{id}` | Buyer | Hapus item dari keranjang |
| **Buyer Order** | `POST /api/v1/checkout` | Buyer | Checkout keranjang (auto-split per seller) |
| **Buyer Order** | `GET /api/v1/orders` | Buyer | List pesanan milik buyer |
| **Buyer Order** | `GET /api/v1/orders/{id}` | Buyer | Detail pesanan milik buyer |
| **Buyer Order** | `PATCH /api/v1/orders/{id}/cancel` | Buyer | Batalkan pesanan (`pending` → `cancelled`) |
| **Buyer Order** | `PATCH /api/v1/orders/{id}/complete` | Buyer | Selesaikan pesanan (`confirmed` → `completed`) |
| **Seller Order** | `GET /api/v1/seller/orders` | Seller | List pesanan masuk ke seller |
| **Seller Order** | `GET /api/v1/seller/orders/{id}` | Seller | Detail pesanan masuk |
| **Seller Order** | `PATCH /api/v1/seller/orders/{id}/confirm` | Seller | Terima pesanan (`pending` → `confirmed`) |
| **Seller Order** | `PATCH /api/v1/seller/orders/{id}/reject` | Seller | Tolak pesanan (`pending` → `rejected`, stok balik) |
| **Admin** | `GET /api/v1/admin/products` | Admin | Read semua produk (termasuk `inactive` & `suspended`) |
| **Admin** | `PATCH /api/v1/admin/products/{id}/status` | Admin | Toggle moderasi produk (`active` ↔ `suspended`) |
| **Admin** | `GET /api/v1/admin/users` | Admin | Read semua akun pengguna |
| **Admin** | `GET /api/v1/admin/orders` | Admin | Read semua pesanan lintas buyer & seller |

---

## 7. Kebutuhan Non-Fungsional & Keamanan

1. **Keamanan Kredensial & Token**:
   - Password wajib di-hash dengan `bcrypt` (`DefaultCost` atau lebih tinggi).
   - `JWT_SECRET` dan konfigurasi sensitif dimuat dari environment variable (`.env`), tidak di-hardcode.
   - Refresh token disimpan sebagai hash SHA-256 di database.
2. **Keamanan Upload File**:
   - Batas ukuran body request upload maksimal 2 MB (`http.MaxBytesReader`).
   - Deteksi tipe file via `http.DetectContentType` (512 byte pertama), bukan mengandalkan header `Content-Type` atau ekstensi asli dari client.
   - Nama file selalu di-generate ulang menggunakan UUID; pastikan path file dibersihkan dari karakter `..` atau `/`.
3. **Reliabilitas Server**:
   - Mendukung *graceful shutdown* saat menerima sinyal `SIGINT`/`SIGTERM`.
   - Middleware `Recoverer` agar panic tidak menjatuhkan seluruh proses server.
   - Konfigurasi connection pool MySQL (`SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`).

---

## 8. Batasan Scope (Out of Scope v1)

Hal-hal berikut sengaja **tidak** masuk di versi 1 agar fokus pada fondasi inti:
- Integrasi payment gateway (Midtrans/Xendit) & simulasi pembayaran.
- Perhitungan ongkos kirim & integrasi kurir logistik.
- Fitur chat real-time antara buyer dan seller.
- Multi-gambar per produk & penyimpanan cloud object storage (S3/R2).
- Sistem ulasan/rating produk setelah order selesai.

---

## 9. Roadmap Implementasi Bertahap

1. **Fase 1 — Fondasi & Auth**:
   - Inisialisasi `go.mod`, config `.env`, koneksi MySQL + GORM, setup `golang-migrate`, migrasi tabel awal, seeder akun Admin, dan modul Auth JWT (`/register`, `/login`, `/refresh`, `/logout`).
2. **Fase 2 — Modul Produk & Upload Gambar**:
   - Katalog publik (`GET /products`, `GET /products/{id}`), CRUD & soft-delete Seller, status 3 kondisi, serta endpoint upload & serving gambar lokal.
3. **Fase 3 — Modul Cart & Checkout**:
   - CRUD Cart Buyer + proses Checkout dengan auto-split per seller, `SELECT ... FOR UPDATE`, dan proteksi deadlock.
4. **Fase 4 — Modul Order Lifecycle**:
   - Endpoint order Buyer (`cancel`, `complete`) dan Seller (`confirm`, `reject`) beserta logika rollback stok saat `reject`/`cancel`.
5. **Fase 5 — Modul Admin, Pengujian & Dokumentasi**:
   - Endpoint Read & Moderasi Admin, unit/integration test untuk alur kritis (auth, checkout concurrency, rollback stok, RBAC), serta `docker-compose.yml` MySQL & `README.md`.
