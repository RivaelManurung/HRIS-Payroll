.PHONY: all dev build test migrate migrate-status clean

all: build test

dev:
	./start.sh

build:
	@echo "==> Building Go Backend..."
	cd backend && go build -o bin/api ./cmd/api && go build -o bin/migrate ./cmd/migrate
	@echo "==> Building Next.js Frontend..."
	cd frontend && pnpm build

test:
	@echo "==> Running Pure Go Domain Engine Unit Tests (25+ Scenarios)..."
	cd backend && go test ./internal/domain/... -v -count=1
	@echo "==> Running Authorization and Security RBAC Tests..."
	cd backend && go test ./tests -v -count=1

migrate:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL wajib diisi"; exit 1)
	@echo "==> Applying all migrations (checksummed runner)..."
	cd backend && go run ./cmd/migrate up

migrate-status:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL wajib diisi"; exit 1)
	cd backend && go run ./cmd/migrate status

clean:
	rm -rf backend/bin
	rm -rf frontend/.next
