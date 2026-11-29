package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

func (e *env) rawCall(token, method, path string, body interface{}) (int, map[string]interface{}) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client", "api")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *env) tokenFor(a actor) string {
	tok, err := auth.GenerateToken(a.userID, companyID, a.ext, a.email, a.role, a.role)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func TestPasswordLifecycle(t *testing.T) {
	e := newEnv(t)
	var origHash string
	e.db.QueryRow(`SELECT password_hash FROM users WHERE id::text = $1`, otherEmp.userID).Scan(&origHash)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE users SET password_hash = $1, password_changed_at = NULL, must_change_password = FALSE WHERE id::text = $2`, origHash, otherEmp.userID)
		e.db.Exec(`DELETE FROM company_settings WHERE key = 'security.password_min_length'`)
	})
	start, _ := auth.HashPassword("Mulai2026Aman")
	e.db.Exec(`UPDATE users SET password_hash = $1, password_changed_at = NULL WHERE id::text = $2`, start, otherEmp.userID)

	t.Run("the shared demo password is not accepted unless the demo flag is on", func(t *testing.T) {
		if code, _ := e.rawCall("", "POST", "/api/auth/login", map[string]string{"email": otherEmp.email, "password": "password123"}); code != http.StatusUnauthorized {
			t.Errorf("demo password with the flag off: want 401 got %d", code)
		}
		if code, _ := e.rawCall("", "POST", "/api/auth/login", map[string]string{"email": otherEmp.email, "password": "Mulai2026Aman"}); code != http.StatusOK {
			t.Errorf("real password: want 200 got %d", code)
		}
	})

	old := e.tokenFor(otherEmp)
	time.Sleep(1100 * time.Millisecond) // tokens carry whole seconds; the change must land in a later second than the old token

	t.Run("changing the password checks the old one and the policy", func(t *testing.T) {
		for name, body := range map[string]map[string]string{
			"wrong current":      {"current_password": "Salah12345", "new_password": "Baru2026Aman"},
			"same as current":    {"current_password": "Mulai2026Aman", "new_password": "Mulai2026Aman"},
			"too short":          {"current_password": "Mulai2026Aman", "new_password": "Ab1"},
			"letters only":       {"current_password": "Mulai2026Aman", "new_password": "HurufSajaPanjang"},
			"contains the email": {"current_password": "Mulai2026Aman", "new_password": "joko12345678"},
		} {
			if code, _ := e.rawCall(old, "POST", "/api/account/password", body); code != http.StatusBadRequest {
				t.Errorf("%s: want 400 got %d", name, code)
			}
		}
	})

	t.Run("a successful change ends older sessions and returns a working token", func(t *testing.T) {
		code, out := e.rawCall(old, "POST", "/api/account/password", map[string]string{"current_password": "Mulai2026Aman", "new_password": "Baru2026Aman"})
		if code != http.StatusOK {
			t.Fatalf("change: %d %v", code, out)
		}
		if code, _ := e.rawCall(old, "GET", "/api/auth/me", nil); code != http.StatusUnauthorized {
			t.Errorf("old token after the change: want 401 got %d", code)
		}
		fresh, _ := out["token"].(string)
		if code, _ := e.rawCall(fresh, "GET", "/api/auth/me", nil); code != http.StatusOK {
			t.Errorf("returned token: want 200 got %d", code)
		}
		if code, _ := e.rawCall("", "POST", "/api/auth/login", map[string]string{"email": otherEmp.email, "password": "Baru2026Aman"}); code != http.StatusOK {
			t.Errorf("login with the new password: want 200 got %d", code)
		}
		if code, _ := e.rawCall("", "POST", "/api/auth/login", map[string]string{"email": otherEmp.email, "password": "Mulai2026Aman"}); code != http.StatusUnauthorized {
			t.Errorf("login with the old password: want 401 got %d", code)
		}
	})

	t.Run("repeated wrong current passwords are throttled", func(t *testing.T) {
		purgeExec(e, `DELETE FROM audit_logs WHERE action = 'PASSWORD_CHANGE_FAILED' AND user_id::text = $1`, otherEmp.userID)
		tok := e.tokenFor(otherEmp)
		var last int
		for i := 0; i < 6; i++ {
			last, _ = e.rawCall(tok, "POST", "/api/account/password", map[string]string{"current_password": "Salah12345", "new_password": "Baru2026Aman9"})
		}
		if last != http.StatusTooManyRequests {
			t.Errorf("sixth wrong attempt: want 429 got %d", last)
		}
		purgeExec(e, `DELETE FROM audit_logs WHERE action = 'PASSWORD_CHANGE_FAILED' AND user_id::text = $1`, otherEmp.userID)
	})

	t.Run("an admin resets another user's password within their own authority", func(t *testing.T) {
		if code, _ := e.call(hr, "POST", "/api/admin/users/"+admin.userID+"/reset-password", nil); code != http.StatusForbidden {
			t.Errorf("hr resetting a Super Admin: want 403 got %d", code)
		}
		if code, _ := e.call(admin, "POST", "/api/admin/users/"+admin.userID+"/reset-password", nil); code != http.StatusForbidden {
			t.Errorf("resetting oneself through the admin route: want 403 got %d", code)
		}
		if code, _ := e.call(employee, "POST", "/api/admin/users/"+otherEmp.userID+"/reset-password", nil); code != http.StatusForbidden {
			t.Errorf("employee resetting: want 403 got %d", code)
		}
		before := e.tokenFor(otherEmp)
		time.Sleep(1100 * time.Millisecond)
		code, out := e.call(admin, "POST", "/api/admin/users/"+otherEmp.userID+"/reset-password", nil)
		if code != http.StatusOK || out["temporary_password"] == "" {
			t.Fatalf("reset: %d %v", code, out)
		}
		if code, _ := e.rawCall(before, "GET", "/api/auth/me", nil); code != http.StatusUnauthorized {
			t.Errorf("the target's session after a reset: want 401 got %d", code)
		}
		if code, _ := e.rawCall("", "POST", "/api/auth/login", map[string]string{"email": otherEmp.email, "password": out["temporary_password"].(string)}); code != http.StatusOK {
			t.Errorf("login with the temporary password: want 200 got %d", code)
		}
		var leaked int
		if err := e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'PASSWORD_RESET' AND changes_json::text LIKE '%' || $1 || '%'`, out["temporary_password"]).Scan(&leaked); err != nil {
			t.Fatalf("audit query: %v", err)
		}
		if leaked != 0 {
			t.Error("the temporary password must never be written to the audit log")
		}
	})
}
