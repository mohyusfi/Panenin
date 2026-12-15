CREATE TABLE IF NOT EXISTS products (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    seller_id BIGINT UNSIGNED NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT NOT NULL,
    category ENUM('sayur', 'buah', 'beras', 'rempah', 'palawija', 'lainnya') NOT NULL,
    price BIGINT UNSIGNED NOT NULL,
    stock INT NOT NULL DEFAULT 0,
    unit ENUM('kg', 'gram', 'ikat', 'karung', 'ton', 'pcs') NOT NULL,
    location VARCHAR(255) NOT NULL,
    image_path VARCHAR(255) NULL DEFAULT NULL,
    status ENUM('active', 'inactive', 'suspended') NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL DEFAULT NULL,
    PRIMARY KEY (id),
    KEY idx_products_catalog (status, deleted_at, category),
    KEY idx_products_seller_id (seller_id),
    KEY idx_products_deleted_at (deleted_at),
    CONSTRAINT chk_products_price CHECK (price > 0),
    CONSTRAINT chk_products_stock CHECK (stock >= 0),
    CONSTRAINT fk_products_seller_id
        FOREIGN KEY (seller_id) REFERENCES users (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
