package tests

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	deliveryHttp "sistem-payroll/backend/internal/delivery/http"
)

func TestHealthAndReady(t *testing.T) {
	e := newEnv(t)
	get := func(h http.Handler, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}

	if w := get(e.router, "/health"); w.Code != 200 || strings.Contains(w.Body.String(), "sistem-payroll") {
		t.Errorf("/health: %d %s", w.Code, w.Body.String())
	}
	if w := get(e.router, "/ready"); w.Code != 200 {
		t.Errorf("/ready with database: %d %s", w.Code, w.Body.String())
	}

	broken, err := sql.Open("postgres", os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	broken.Close()
	w := get(deliveryHttp.NewServer(broken).SetupRouter(), "/ready")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("/ready with closed database: %d", w.Code)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), "sql") || strings.Contains(w.Body.String(), "closed") {
		t.Errorf("/ready leaks detail: %s", w.Body.String())
	}
	if w := get(e.router, "/health"); w.Header().Get("Content-Type") == "" {
		t.Error("missing content type")
	}
}
