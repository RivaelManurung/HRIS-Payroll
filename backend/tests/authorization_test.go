package tests

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

func setupTestServer(t *testing.T) (*deliveryHttp.Server, *sql.DB) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || !strings.Contains(url, "_test") {
		t.Skip("TEST_DATABASE_URL must point at a *_test database")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skip("Postgres not available, skipping DB auth tests")
	}
	return deliveryHttp.NewServer(db), db
}

func TestAuthorizationRules(t *testing.T) {
	server, db := setupTestServer(t)
	defer db.Close()

	router := server.SetupRouter()

	// 1. Employee A cannot read Employee B's payslip
	t.Run("Employee A cannot read Employee B's payslip", func(t *testing.T) {
		// Generate token for Employee A
		tokenEmpA, err := auth.GenerateToken(
			"30000000-0000-0000-0000-000000000005",
			"20000000-0000-0000-0000-000000000001",
			"EMP-001",
			"employee@payroll.com",
			"Employee",
			"Dewi Lestari",
		)
		if err != nil {
			t.Fatalf("Failed to generate token: %v", err)
		}

		// Try to access a payslip belonging to EMP-002 (or non-owned)
		// Query an existing payslip if any, or mock request
		req, _ := http.NewRequest("GET", "/api/portal/payslips/00000000-0000-0000-0000-000000000000/pdf", nil)
		req.Header.Set("Authorization", "Bearer "+tokenEmpA)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Must return 404 (not found) or 403 (forbidden), NEVER 200 OK
		if w.Code == http.StatusOK {
			t.Errorf("Expected unauthorized/forbidden or not found, got %d", w.Code)
		}
	})

	// 2. Supervisor cannot access Admin Payroll Processing (restricted to HR and Finance)
	t.Run("Supervisor cannot access Admin Payroll Processing", func(t *testing.T) {
		tokenSup, err := auth.GenerateToken(
			"30000000-0000-0000-0000-000000000004",
			"20000000-0000-0000-0000-000000000001",
			"EMP-SUP-01",
			"supervisor@payroll.com",
			"Supervisor",
			"Hendro Supervisor",
		)
		if err != nil {
			t.Fatalf("Failed to generate token: %v", err)
		}

		req, _ := http.NewRequest("GET", "/api/admin/payroll/periods", nil)
		req.Header.Set("Authorization", "Bearer "+tokenSup)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Must be 403 Forbidden for Supervisor
		if w.Code != http.StatusForbidden {
			t.Errorf("Expected 403 Forbidden for supervisor accessing payroll admin, got %d", w.Code)
		}
	})

	// 3. Regular Employee cannot access Admin Employee Sync
	t.Run("Regular Employee cannot access Admin Employee Sync", func(t *testing.T) {
		tokenEmp, err := auth.GenerateToken(
			"30000000-0000-0000-0000-000000000005",
			"20000000-0000-0000-0000-000000000001",
			"EMP-001",
			"employee@payroll.com",
			"Employee",
			"Dewi Lestari",
		)
		if err != nil {
			t.Fatalf("Failed to generate token: %v", err)
		}

		req, _ := http.NewRequest("GET", "/api/admin/employees", nil)
		req.Header.Set("Authorization", "Bearer "+tokenEmp)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("Expected 403 Forbidden for employee accessing admin endpoints, got %d", w.Code)
		}
	})

	// 4. HR Payroll can access Admin Payroll Processing
	t.Run("HR Payroll can access Admin Payroll Processing", func(t *testing.T) {
		tokenHR, err := auth.GenerateToken(
			"30000000-0000-0000-0000-000000000002",
			"20000000-0000-0000-0000-000000000001",
			"EMP-HR-01",
			"hr@payroll.com",
			"HR Payroll",
			"Siti Rahma HR",
		)
		if err != nil {
			t.Fatalf("Failed to generate token: %v", err)
		}

		req, _ := http.NewRequest("GET", "/api/admin/payroll/periods", nil)
		req.Header.Set("Authorization", "Bearer "+tokenHR)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected 200 OK for HR Payroll accessing periods, got %d", w.Code)
		}
	})
}
