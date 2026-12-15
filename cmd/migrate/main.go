package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"path/filepath"

	_ "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/mysql"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/mohyusfi/Panenin/internal/config"
)

func main() {
	direction := flag.String("direction", "up", "arah migrasi: up atau down")
	steps := flag.Int("steps", 0, "jumlah langkah migrasi (0 = semua)")
	migrationsPath := flag.String("path", "migrations", "direktori file SQL migrasi")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}

	db, err := sql.Open("mysql", cfg.DB.MigrateDSN())
	if err != nil {
		log.Fatalf("gagal membuka koneksi MySQL untuk migrasi: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("gagal terhubung ke MySQL: %v", err)
	}

	driver, err := mysql.WithInstance(db, &mysql.Config{})
	if err != nil {
		log.Fatalf("gagal membuat driver migrasi MySQL: %v", err)
	}

	absPath, err := filepath.Abs(*migrationsPath)
	if err != nil {
		log.Fatalf("gagal memproses path migrasi: %v", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://"+absPath, "mysql", driver)
	if err != nil {
		log.Fatalf("gagal inisialisasi golang-migrate: %v", err)
	}

	switch *direction {
	case "up":
		if *steps > 0 {
			err = m.Steps(*steps)
		} else {
			err = m.Up()
		}
	case "down":
		if *steps > 0 {
			err = m.Steps(-(*steps))
		} else {
			err = m.Down()
		}
	default:
		log.Fatalf("direction tidak valid %q (gunakan 'up' atau 'down')", *direction)
	}

	if err != nil {
		if errors.Is(err, migrate.ErrNoChange) {
			fmt.Println("Migrasi: tidak ada perubahan skema.")
			return
		}
		log.Fatalf("migrasi %s gagal: %v", *direction, err)
	}

	fmt.Printf("Migrasi %s berhasil dijalankan.\n", *direction)
}
