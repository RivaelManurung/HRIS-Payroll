package http

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/infrastructure/auth"
)

const PrincipalContextKey contextKey = "principal"

// Principal is the caller as stored in the database right now, not as written in the token.
type Principal struct {
	UserID string
	RoleID string
	Role   string
	Perms  map[string]bool
	// PasswordChangedUnix is when the password last changed; tokens issued before it are no longer accepted.
	PasswordChangedUnix int64
	// TokensValidAfterUnix is set by logout; tokens issued at or before it are rejected.
	TokensValidAfterUnix int64
	// MustChangePassword is set while the account still uses an admin-issued temporary password (SEC-17).
	MustChangePassword bool
}

func (p *Principal) Has(permission string) bool { return p != nil && p.Perms[permission] }

func (p *Principal) List() []string {
	out := make([]string, 0, len(p.Perms))
	for _, c := range rbac.Catalog {
		if p.Perms[c.Key] {
			out = append(out, c.Key)
		}
	}
	return out
}

func principalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(PrincipalContextKey).(*Principal)
	return p
}

// loadPrincipal resolves the caller inside one company. The user needs a membership there
// (home company, a user_companies row, or the Super Admin role); a membership row may carry its
// own role for that company.
func (s *Server) loadPrincipal(userID, companyID string) (*Principal, error) {
	var p Principal
	var perms []string
	err := s.DB.QueryRow(`
		SELECT r.id::text, r.name, COALESCE(EXTRACT(EPOCH FROM u.password_changed_at), 0)::bigint,
		       COALESCE(FLOOR(EXTRACT(EPOCH FROM u.tokens_valid_after)), 0)::bigint, u.must_change_password,
		       COALESCE(ARRAY_AGG(rp.permission) FILTER (WHERE rp.permission IS NOT NULL), '{}')
		FROM users u
		LEFT JOIN user_companies uc ON uc.user_id = u.id AND uc.company_id = $2::uuid
		JOIN roles r ON r.id = COALESCE(uc.role_id, u.role_id)
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		WHERE u.id = $1 AND u.is_active = TRUE
		  AND (u.company_id = $2::uuid OR uc.user_id IS NOT NULL OR r.name = 'Super Admin')
		GROUP BY r.id, r.name, u.password_changed_at, u.tokens_valid_after, u.must_change_password`, userID, companyID).Scan(&p.RoleID, &p.Role, &p.PasswordChangedUnix, &p.TokensValidAfterUnix, &p.MustChangePassword, pq.Array(&perms))
	if err != nil {
		return nil, err
	}
	p.UserID = userID
	p.Perms = rbac.SetOf(perms)
	if p.Role == "Super Admin" {
		p.Perms = rbac.SetOf(rbac.DefaultRolePermissions["Super Admin"])
	}
	return &p, nil
}

// companyMember reports whether the user may enter the company: Super Admin anywhere, others by membership.
func (s *Server) companyMember(userID, companyID string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM users u
			JOIN roles r ON r.id = u.role_id
			JOIN companies c ON c.id = $2::uuid
			WHERE u.id = $1 AND u.is_active
			  AND (r.name = 'Super Admin' OR u.company_id = c.id
			       OR EXISTS (SELECT 1 FROM user_companies uc WHERE uc.user_id = u.id AND uc.company_id = c.id)))`,
		userID, companyID).Scan(&ok)
	return ok, err
}

// LoadPrincipal re-reads role and permissions on every request, so role changes and
// deactivation take effect immediately instead of when the 24h token expires.
func (s *Server) LoadPrincipal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
		if claims == nil {
			http.Error(w, `{"error": "Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		p, err := s.loadPrincipal(claims.UserID, claims.CompanyID)
		if err == sql.ErrNoRows {
			http.Error(w, `{"error": "Sesi tidak valid atau akun dinonaktifkan"}`, http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, `{"error": "Gagal memeriksa hak akses"}`, http.StatusInternalServerError)
			return
		}
		if claims.IssuedAt != nil && p.PasswordChangedUnix > 0 && claims.IssuedAt.Unix() < p.PasswordChangedUnix {
			http.Error(w, `{"error": "Kata sandi telah diubah. Silakan masuk kembali."}`, http.StatusUnauthorized)
			return
		}
		// <= because iat has whole-second resolution: a token minted in the logout second cannot be told apart.
		if claims.IssuedAt != nil && p.TokensValidAfterUnix > 0 && claims.IssuedAt.Unix() <= p.TokensValidAfterUnix {
			http.Error(w, `{"error": "Sesi sudah berakhir. Silakan masuk kembali."}`, http.StatusUnauthorized)
			return
		}
		fresh := *claims
		fresh.Role = p.Role
		ctx := context.WithValue(r.Context(), UserContextKey, &fresh)
		ctx = context.WithValue(ctx, PrincipalContextKey, p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequirePermission lets the request through if the caller holds any of the permissions.
func RequirePermission(permissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := principalFrom(r.Context())
			for _, want := range permissions {
				if p.Has(want) {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, `{"error": "Forbidden: Anda tidak memiliki hak akses untuk tindakan ini"}`, http.StatusForbidden)
		})
	}
}
