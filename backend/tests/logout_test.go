package tests

import (
	"net/http"
	"testing"
	"time"
)

func TestLogoutRevokesEarlierTokens(t *testing.T) {
	e := newEnv(t)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE users SET tokens_valid_after = NULL WHERE id::text = $1`, otherEmp.userID)
	})
	e.db.Exec(`UPDATE users SET tokens_valid_after = NULL WHERE id::text = $1`, otherEmp.userID)

	tok := e.tokenFor(otherEmp)
	other := e.tokenFor(employee)
	if code, _ := e.rawCall(tok, "GET", "/api/auth/me", nil); code != http.StatusOK {
		t.Fatalf("before logout: want 200 got %d", code)
	}
	if code, _ := e.rawCall("", "POST", "/api/auth/logout", nil); code != http.StatusUnauthorized {
		t.Errorf("logout without a token: want 401 got %d", code)
	}
	if code, out := e.rawCall(tok, "POST", "/api/auth/logout", nil); code != http.StatusOK {
		t.Fatalf("logout: %d %v", code, out)
	}
	if code, _ := e.rawCall(tok, "GET", "/api/auth/me", nil); code != http.StatusUnauthorized {
		t.Errorf("revoked token: want 401 got %d", code)
	}
	if code, _ := e.rawCall(other, "GET", "/api/auth/me", nil); code != http.StatusOK {
		t.Errorf("another user's token must survive: got %d", code)
	}
	var audited int
	e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'LOGOUT' AND user_id::text = $1`, otherEmp.userID).Scan(&audited)
	if audited == 0 {
		t.Error("logout must be audited")
	}

	time.Sleep(1100 * time.Millisecond) // iat has whole-second resolution
	if code, _ := e.rawCall(e.tokenFor(otherEmp), "GET", "/api/auth/me", nil); code != http.StatusOK {
		t.Errorf("a token issued after logout: want 200 got %d", code)
	}
}
