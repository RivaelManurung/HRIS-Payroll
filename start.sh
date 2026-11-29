#!/usr/bin/env bash
set -e

echo "============================================================"
echo "🇮🇩 Sistem Payroll & HRIS Indonesia (Go + Next.js + shadcn)"
echo "   Kepatuhan Regulasi PPh 21 TER (PMK 168/2023) & BPJS"
echo "============================================================"

# Auto-detect free ports if 8080 or 3000 are already in use
API_PORT=8080
if ss -tulpn 2>/dev/null | grep -q ":8080 "; then
    API_PORT=8088
fi

FRONTEND_PORT=3000
if ss -tulpn 2>/dev/null | grep -q ":3000 "; then
    FRONTEND_PORT=3001
fi

export DATABASE_URL=${DATABASE_URL:-"postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable"}
export PORT=${PORT:-"$API_PORT"}
# LOCAL DEMO ONLY: lets the seeded accounts sign in with the shared demo password. The API refuses to start with this on when APP_ENV=production.
export DEMO_PASSWORD_LOGIN=${DEMO_PASSWORD_LOGIN:-"true"}
export NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL:-"http://localhost:$PORT"}

# Step 1: Ensure database exists and every migration is applied (checksummed runner, see docs/ops/RUNBOOK.md)
echo "1. Menyiapkan database PostgreSQL..."
psql "postgres://postgres:postgres@localhost:5432/postgres" -c "CREATE DATABASE payroll_db;" 2>/dev/null || true
if [ "$(psql "$DATABASE_URL" -Atc "SELECT to_regclass('public.users') IS NOT NULL AND to_regclass('public.schema_migrations') IS NULL")" = "t" ]; then
    echo "! Database sudah berisi skema tetapi belum tercatat oleh migration runner."
    echo "  Cadangkan dulu (pg_dump -Fc), lalu jalankan SEKALI: (cd backend && go run ./cmd/migrate baseline)"
    echo "  Perintah itu menandai semua migrasi sebagai sudah diterapkan tanpa menjalankannya."
    exit 1
fi
(cd backend && go run ./cmd/migrate up)
echo "✓ Skema database dan data tarif awal siap!"

# Step 2: Build backend binary
echo "2. Mengompilasi backend Golang (Clean Architecture)..."
(cd backend && go build -o bin/api ./cmd/api)
echo "✓ Backend binary berhasil dikompilasi!"

# Step 3: Run Unit Tests for Domain Engine
echo "3. Menjalankan Unit Tests (Payroll 25+ Skenario, Leave, KPI)..."
(cd backend && go test ./internal/domain/... -v -count=1)
echo "✓ Seluruh 25+ skenario unit test lulus 100%!"

# Step 4: Launch backend in background
echo "4. Menjalankan Backend API Server di http://localhost:$PORT..."
./backend/bin/api &
BACKEND_PID=$!

# Trap to kill backend when script exits
cleanup() {
    echo ""
    echo "Menghentikan layanan..."
    kill $BACKEND_PID 2>/dev/null || true
    exit 0
}
trap cleanup SIGINT SIGTERM EXIT

# Give backend a moment to bind port
sleep 1

# Step 5: Start Next.js frontend
echo "5. Menjalankan Frontend Next.js di http://localhost:$FRONTEND_PORT..."
echo ""
echo "============================================================"
echo "🎉 Sistem Siap Digunakan!"
echo "👉 Admin Dashboard : http://localhost:$FRONTEND_PORT/admin"
echo "👉 Portal Karyawan : http://localhost:$FRONTEND_PORT/portal"
echo "👉 Halaman Login   : http://localhost:$FRONTEND_PORT/login"
echo "👉 Backend API     : http://localhost:$PORT"
echo ""
echo "PERINGATAN: ini mode DEMO. Akun di bawah memakai kata sandi umum dan TIDAK BOLEH ada di server sungguhan."
echo "Sebelum go-live jalankan: (cd backend && go run ./cmd/migrate harden-production) -- lihat docs/ops/RUNBOOK.md"
echo "Kredensial Demo (Kata Sandi: password123):"
echo "• HR Payroll    : hr@payroll.com"
echo "• Super Admin   : admin@payroll.com"
echo "• Finance       : finance@payroll.com"
echo "• Supervisor    : supervisor@payroll.com"
echo "• Employee      : employee@payroll.com"
echo "============================================================"
echo ""

(cd frontend && pnpm next start -p $FRONTEND_PORT)
