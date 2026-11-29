package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/dbconn"
	"sistem-payroll/backend/internal/infrastructure/hardening"
)

// Company time zones are loaded by name; embedding the database keeps Asia/Makassar and Asia/Jayapura available in minimal images.
import _ "time/tzdata"

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	// Exports and PDF generation can run for minutes.
	writeTimeout    = 5 * time.Minute
	idleTimeout     = 2 * time.Minute
	shutdownTimeout = 30 * time.Second
	startupTimeout  = 30 * time.Second
)

func main() {
	// log.Printf calls elsewhere also come out as JSON once the default slog handler is set.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	warnings, err := validateConfig(os.Getenv)
	if err != nil {
		log.Fatalf("Konfigurasi production tidak valid:\n%v", err)
	}
	for _, w := range warnings {
		log.Println("! " + w)
	}
	production := os.Getenv("APP_ENV") == "production"
	if secret := os.Getenv("JWT_SECRET"); len(secret) >= minJWTSecretLen {
		auth.JwtSecretKey = []byte(secret)
	}

	auth.TokenTTL = tokenTTL(os.Getenv)

	dbConnStr := os.Getenv("DATABASE_URL")
	if dbConnStr == "" {
		dbConnStr = "postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable"
	}
	db, err := sql.Open("postgres", dbconn.WithBusinessTimeZone(dbConnStr))
	if err != nil {
		log.Fatalf("Gagal membuka koneksi PostgreSQL: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(intEnv(os.Getenv, "DB_MAX_OPEN_CONNS", defaultMaxOpen))
	db.SetMaxIdleConns(intEnv(os.Getenv, "DB_MAX_IDLE_CONNS", defaultMaxIdle))
	db.SetConnMaxLifetime(durationEnv(os.Getenv, "DB_CONN_MAX_LIFETIME", defaultConnMaxAge))

	startCtx, cancelStart := context.WithTimeout(context.Background(), startupTimeout)
	if err := db.PingContext(startCtx); err != nil {
		log.Fatalf("PostgreSQL tidak dapat dihubungi: %v", err)
	}
	log.Println("Terhubung ke PostgreSQL")

	if production {
		weak, err := hardening.FindWeakPasswordUsers(startCtx, db)
		if err != nil {
			log.Fatalf("Gagal memeriksa kata sandi pengguna: %v", err)
		}
		if len(weak) > 0 {
			log.Fatalf("Ada %d pengguna aktif dengan kata sandi lemah/bawaan (contoh: %s). Jalankan `go run ./cmd/migrate harden-production` lalu reset kata sandinya sebelum menjalankan production.", len(weak), weak[0].Email)
		}
	}
	cancelStart()

	server := deliveryHttp.NewServer(db)
	server.DemoPasswordLogin = os.Getenv("DEMO_PASSWORD_LOGIN") == "true"

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.SetupRouter(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Printf("API Payroll berjalan di port %s", port)

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server berhenti: %v", err)
		}
	case sig := <-stop:
		log.Printf("Sinyal %s diterima, menutup server...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("Penutupan paksa setelah batas waktu: %v", err)
		}
	}
}
