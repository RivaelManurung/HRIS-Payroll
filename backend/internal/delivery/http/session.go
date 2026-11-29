package http

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

const (
	// SessionCookieName carries the JWT for browsers so scripts never see it.
	SessionCookieName = "payroll_session"
	// clientHeader marks non-browser clients, which get the token in the login body instead of relying on the cookie.
	clientHeader = "X-Client"
	clientAPI    = "api"

	csrfHeader = "X-Requested-With"
	csrfValue  = "XMLHttpRequest"
)

func wantsTokenInBody(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get(clientHeader), clientAPI)
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(auth.TokenTTL / time.Second),
		Expires:  time.Now().Add(auth.TokenTTL),
		HttpOnly: true,
		Secure:   os.Getenv("APP_ENV") == "production",
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   os.Getenv("APP_ENV") == "production",
		SameSite: http.SameSiteLaxMode,
	})
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// csrfAllowed guards cookie-authenticated mutations: a cross-site form cannot set X-Requested-With, and a
// browser-supplied Origin must be one of ours. Bearer requests never reach this check.
func (s *Server) csrfAllowed(r *http.Request) bool {
	if r.Header.Get(csrfHeader) != csrfValue {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains(s.CORSOrigins, origin) {
		return false
	}
	return true
}

// AuthMiddleware validates the JWT and puts its claims in the request context. A Bearer header wins over the
// session cookie; only cookie requests need the CSRF check.
func (s *Server) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var tokenStr string
		viaCookie := false
		if header := r.Header.Get("Authorization"); header != "" {
			if !strings.HasPrefix(header, "Bearer ") {
				writeError(w, http.StatusUnauthorized, "Tidak diizinkan: header otorisasi tidak ada atau salah format")
				return
			}
			tokenStr = strings.TrimPrefix(header, "Bearer ")
		} else if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
			tokenStr, viaCookie = c.Value, true
		} else {
			writeError(w, http.StatusUnauthorized, "Tidak diizinkan: header otorisasi tidak ada atau salah format")
			return
		}

		claims, err := auth.ValidateToken(tokenStr)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Sesi tidak valid atau sudah kedaluwarsa. Silakan masuk kembali.")
			return
		}
		if viaCookie && isMutating(r.Method) && !s.csrfAllowed(r) {
			writeError(w, http.StatusForbidden, "Permintaan ditolak: asal atau header permintaan tidak valid. Muat ulang halaman lalu coba lagi.")
			return
		}

		noteUser(r, claims.UserID)
		ctx := contextWithClaims(r, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requirePasswordChange keeps an account with a temporary password inside the change-password flow.
func (s *Server) requirePasswordChange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := principalFrom(r.Context()); p != nil && p.MustChangePassword && !passwordChangeFlowPath(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "Anda harus mengganti kata sandi sementara sebelum melanjutkan.",
				"code":  "PASSWORD_CHANGE_REQUIRED",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func passwordChangeFlowPath(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/account/password", "/api/auth/logout":
		return r.Method == http.MethodPost
	case "/api/auth/me":
		return r.Method == http.MethodGet
	}
	return false
}
