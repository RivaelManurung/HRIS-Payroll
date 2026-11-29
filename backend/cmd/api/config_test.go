package main

import (
	"strings"
	"testing"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func prodEnv() map[string]string {
	return map[string]string{
		"APP_ENV":              "production",
		"JWT_SECRET":           strings.Repeat("j", 40),
		"DATA_ENCRYPTION_KEY":  strings.Repeat("k", 32),
		"DATABASE_URL":         "postgres://u:p@db:5432/payroll?sslmode=require",
		"APP_URL":              "https://payroll.example.com",
		"CORS_ALLOWED_ORIGINS": "https://payroll.example.com",
	}
}

func TestValidateConfigProductionAcceptsCompleteEnv(t *testing.T) {
	if _, err := validateConfig(envOf(prodEnv())); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateConfigProductionRejections(t *testing.T) {
	cases := map[string]func(map[string]string){
		"JWT_SECRET kosong":          func(m map[string]string) { delete(m, "JWT_SECRET") },
		"JWT_SECRET pendek":          func(m map[string]string) { m["JWT_SECRET"] = "short" },
		"JWT_SECRET nilai cadangan":  func(m map[string]string) { m["JWT_SECRET"] = auth.DevFallbackSecret + "-padding-padding" },
		"DATA_ENCRYPTION_KEY kosong": func(m map[string]string) { delete(m, "DATA_ENCRYPTION_KEY") },
		"DATA_ENCRYPTION_KEY 31":     func(m map[string]string) { m["DATA_ENCRYPTION_KEY"] = strings.Repeat("k", 31) },
		"DATA_ENCRYPTION_KEY 33":     func(m map[string]string) { m["DATA_ENCRYPTION_KEY"] = strings.Repeat("k", 33) },
		"DATA_ENCRYPTION_KEY cadangan": func(m map[string]string) {
			m["DATA_ENCRYPTION_KEY"] = security.DevFallbackKey
		},
		"DATABASE_URL":         func(m map[string]string) { delete(m, "DATABASE_URL") },
		"APP_URL":              func(m map[string]string) { delete(m, "APP_URL") },
		"CORS_ALLOWED_ORIGINS": func(m map[string]string) { delete(m, "CORS_ALLOWED_ORIGINS") },
		"DEMO_PASSWORD_LOGIN":  func(m map[string]string) { m["DEMO_PASSWORD_LOGIN"] = "true" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m := prodEnv()
			mutate(m)
			_, err := validateConfig(envOf(m))
			if err == nil {
				t.Fatal("expected rejection")
			}
			key := strings.Fields(name)[0]
			if !strings.Contains(err.Error(), key) {
				t.Errorf("error should name %s: %v", key, err)
			}
		})
	}
}

func TestValidateConfigReportsEveryProblemAtOnce(t *testing.T) {
	_, err := validateConfig(envOf(map[string]string{"APP_ENV": "production"}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, k := range []string{"JWT_SECRET", "DATA_ENCRYPTION_KEY", "DATABASE_URL", "APP_URL", "CORS_ALLOWED_ORIGINS"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("missing %s in %v", k, err)
		}
	}
}

func TestValidateConfigDevelopmentWarnsOnFallbacks(t *testing.T) {
	warnings, err := validateConfig(envOf(map[string]string{}))
	if err != nil {
		t.Fatalf("development must start: %v", err)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "JWT_SECRET") || !strings.Contains(joined, "DATA_ENCRYPTION_KEY") {
		t.Errorf("expected fallback warnings, got %q", joined)
	}
	m := prodEnv()
	m["APP_ENV"] = "development"
	if w, err := validateConfig(envOf(m)); err != nil || len(w) != 0 {
		t.Errorf("configured dev env should be quiet: %v %v", w, err)
	}
}

func TestTokenTTL(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want time.Duration
	}{
		{"production default", map[string]string{"APP_ENV": "production"}, 8 * time.Hour},
		{"development default", map[string]string{}, 24 * time.Hour},
		{"explicit", map[string]string{"APP_ENV": "production", "JWT_TTL": "2h"}, 2 * time.Hour},
		{"invalid falls back", map[string]string{"JWT_TTL": "soon"}, 24 * time.Hour},
		{"non-positive falls back", map[string]string{"APP_ENV": "production", "JWT_TTL": "-1h"}, 8 * time.Hour},
	}
	for _, c := range cases {
		if got := tokenTTL(envOf(c.env)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
