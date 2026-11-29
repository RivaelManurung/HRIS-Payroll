package tests

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestAccessLogIsStructuredWithoutSensitiveData(t *testing.T) {
	e := newEnv(t)
	buf := captureLogs(t)
	tok := e.tokenFor(employee)

	req := httptest.NewRequest("GET", "/api/auth/me?nik=3171234567890123&secret=abc", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)

	var rec map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == "request" {
			rec = m
		}
	}
	if rec == nil {
		t.Fatalf("no structured access log line in %q", buf.String())
	}
	for _, k := range []string{"method", "path", "status", "duration_ms", "request_id", "user_id"} {
		if _, ok := rec[k]; !ok {
			t.Errorf("access log lacks %q: %v", k, rec)
		}
	}
	if rec["user_id"] != employee.userID {
		t.Errorf("user_id = %v", rec["user_id"])
	}
	all := buf.String()
	for _, leaked := range []string{"3171234567890123", "secret=abc", tok} {
		if strings.Contains(all, leaked) {
			t.Errorf("log leaks %q", leaked)
		}
	}
}

func TestSecurityHeadersOnAPIResponses(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/health", "/api/auth/me"} {
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		h := w.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" ||
			h.Get("Referrer-Policy") == "" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s: missing security headers: %v", path, h)
		}
		if h.Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: HSTS must be off outside production", path)
		}
	}
	_ = http.StatusOK
}
