package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

const (
	minJWTSecretLen   = 32
	encryptionKeyLen  = 32 // AES-256; security.loadKey ignores any other length and falls back
	defaultMaxOpen    = 25
	defaultMaxIdle    = 5
	defaultConnMaxAge = 30 * time.Minute
)

// validateConfig checks the environment. In production every problem is collected into one error so an
// operator fixes them in one pass; elsewhere it only returns warnings about development fallbacks.
func validateConfig(getenv func(string) string) (warnings []string, err error) {
	if getenv("APP_ENV") != "production" {
		if len(getenv("JWT_SECRET")) < minJWTSecretLen {
			warnings = append(warnings, "JWT_SECRET belum diisi (minimal 32 karakter): memakai kunci pengembangan. Jangan dipakai di server sungguhan.")
		}
		if len(getenv("DATA_ENCRYPTION_KEY")) != encryptionKeyLen {
			warnings = append(warnings, "DATA_ENCRYPTION_KEY belum diisi (tepat 32 karakter): memakai kunci pengembangan. Jangan dipakai di server sungguhan.")
		}
		return warnings, nil
	}

	var problems []error
	add := func(msg string) { problems = append(problems, errors.New(msg)) }

	jwt := getenv("JWT_SECRET")
	switch {
	case len(jwt) < minJWTSecretLen:
		add("JWT_SECRET wajib diisi minimal 32 karakter")
	case strings.HasPrefix(jwt, auth.DevFallbackSecret):
		add("JWT_SECRET tidak boleh memakai nilai bawaan pengembangan")
	}
	key := getenv("DATA_ENCRYPTION_KEY")
	switch {
	case len(key) != encryptionKeyLen:
		add("DATA_ENCRYPTION_KEY wajib diisi tepat 32 karakter")
	case key == security.DevFallbackKey:
		add("DATA_ENCRYPTION_KEY tidak boleh memakai nilai bawaan pengembangan")
	}
	for _, name := range []string{"DATABASE_URL", "APP_URL", "CORS_ALLOWED_ORIGINS"} {
		if strings.TrimSpace(getenv(name)) == "" {
			add(name + " wajib diisi saat APP_ENV=production")
		}
	}
	if getenv("DEMO_PASSWORD_LOGIN") == "true" {
		add("DEMO_PASSWORD_LOGIN tidak boleh aktif saat APP_ENV=production")
	}
	return nil, errors.Join(problems...)
}

const (
	prodTokenTTL = 8 * time.Hour
	devTokenTTL  = 24 * time.Hour
)

// tokenTTL reads JWT_TTL (a Go duration such as 8h); an unset or invalid value falls back to the environment default.
func tokenTTL(getenv func(string) string) time.Duration {
	def := devTokenTTL
	if getenv("APP_ENV") == "production" {
		def = prodTokenTTL
	}
	return durationEnv(getenv, "JWT_TTL", def)
}

func intEnv(getenv func(string) string, name string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(getenv(name))); err == nil && n > 0 {
		return n
	}
	return def
}

func durationEnv(getenv func(string) string, name string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(getenv(name))); err == nil && d > 0 {
		return d
	}
	return def
}
