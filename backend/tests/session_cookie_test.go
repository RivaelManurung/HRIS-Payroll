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

const sessionPassword = "Sesi2026Aman"

type browserReq struct {
	method, path string
	body         interface{}
	header       map[string]string
	cookie       string
}

func (e *env) browser(r browserReq) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if r.body != nil {
		_ = json.NewEncoder(&buf).Encode(r.body)
	}
	req, _ := http.NewRequest(r.method, r.path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	if r.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "payroll_session", Value: r.cookie})
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func sessionCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == "payroll_session" {
			return c
		}
	}
	return nil
}

func (e *env) useKnownPassword(t *testing.T) {
	t.Helper()
	var orig string
	e.db.QueryRow(`SELECT password_hash FROM users WHERE id::text = $1`, otherEmp.userID).Scan(&orig)
	hash, _ := auth.HashPassword(sessionPassword)
	e.db.Exec(`UPDATE users SET password_hash = $1, password_changed_at = NULL, tokens_valid_after = NULL, must_change_password = FALSE WHERE id::text = $2`, hash, otherEmp.userID)
	t.Cleanup(func() {
		e.db.Exec(`UPDATE users SET password_hash = $1, password_changed_at = NULL, tokens_valid_after = NULL, must_change_password = FALSE WHERE id::text = $2`, orig, otherEmp.userID)
	})
}

func (e *env) browserLogin(t *testing.T, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	w := e.browser(browserReq{method: "POST", path: "/api/auth/login", header: extra, body: map[string]string{"email": otherEmp.email, "password": sessionPassword}})
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	return w
}

func TestLoginSetsSessionCookie(t *testing.T) {
	e := newEnv(t)
	e.useKnownPassword(t)

	w := e.browserLogin(t, nil)
	c := sessionCookie(w)
	if c == nil {
		t.Fatal("login must set the payroll_session cookie")
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("cookie attributes: httpOnly=%v sameSite=%v path=%q", c.HttpOnly, c.SameSite, c.Path)
	}
	if c.Secure {
		t.Error("outside production the cookie must not be Secure (plain http dev)")
	}
	if want := int(auth.TokenTTL / time.Second); c.MaxAge != want {
		t.Errorf("MaxAge: want %d got %d", want, c.MaxAge)
	}
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if _, has := out["token"]; has {
		t.Error("a browser login must not receive the token in JSON")
	}

	var api map[string]interface{}
	_ = json.Unmarshal(e.browserLogin(t, map[string]string{"X-Client": "api"}).Body.Bytes(), &api)
	if tok, _ := api["token"].(string); tok == "" {
		t.Error("X-Client: api must receive the token in JSON")
	}

	t.Setenv("APP_ENV", "production")
	if c := sessionCookie(e.browserLogin(t, nil)); c == nil || !c.Secure {
		t.Error("in production the cookie must be Secure")
	}
}

func TestCookieAuthAndCSRF(t *testing.T) {
	e := newEnv(t)
	e.useKnownPassword(t)
	cookie := sessionCookie(e.browserLogin(t, nil)).Value
	xhr := map[string]string{"X-Requested-With": "XMLHttpRequest"}

	cases := []struct {
		name string
		req  browserReq
		want int
	}{
		{"cookie GET needs no extra header", browserReq{method: "GET", path: "/api/auth/me", cookie: cookie}, 200},
		{"cookie POST without X-Requested-With", browserReq{method: "POST", path: "/api/notifications/read-all", cookie: cookie}, 403},
		{"cookie PUT without X-Requested-With", browserReq{method: "PUT", path: "/api/admin/departments/x", cookie: cookie}, 403},
		{"cookie POST with the header", browserReq{method: "POST", path: "/api/notifications/read-all", cookie: cookie, header: xhr}, 200},
		{"foreign Origin is refused", browserReq{method: "POST", path: "/api/notifications/read-all", cookie: cookie, header: map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "https://evil.example"}}, 403},
		{"allowed Origin passes", browserReq{method: "POST", path: "/api/notifications/read-all", cookie: cookie, header: map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "http://localhost:3000"}}, 200},
		{"a bearer request is exempt from CSRF checks", browserReq{method: "POST", path: "/api/notifications/read-all", header: map[string]string{"Authorization": "Bearer " + e.tokenFor(otherEmp)}}, 200},
		{"bearer wins over a bad cookie", browserReq{method: "GET", path: "/api/auth/me", cookie: "garbage", header: map[string]string{"Authorization": "Bearer " + e.tokenFor(otherEmp)}}, 200},
		{"a bad bearer is not rescued by a good cookie", browserReq{method: "GET", path: "/api/auth/me", cookie: cookie, header: map[string]string{"Authorization": "Bearer garbage"}}, 401},
		{"no credentials", browserReq{method: "GET", path: "/api/auth/me"}, 401},
		{"garbage cookie", browserReq{method: "GET", path: "/api/auth/me", cookie: "garbage"}, 401},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := e.browser(c.req)
			if w.Code != c.want {
				t.Fatalf("want %d got %d: %s", c.want, w.Code, w.Body.String())
			}
			if c.want == 403 {
				var out map[string]string
				_ = json.Unmarshal(w.Body.Bytes(), &out)
				if out["error"] == "" {
					t.Error("a CSRF refusal must carry an Indonesian message")
				}
			}
		})
	}
}

func TestCORSAllowsRequestedWithHeader(t *testing.T) {
	e := newEnv(t)
	w := e.browser(browserReq{method: "OPTIONS", path: "/api/auth/me", header: map[string]string{
		"Origin": "http://localhost:3000", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "x-requested-with",
	}})
	if got := w.Header().Get("Access-Control-Allow-Headers"); got == "" {
		t.Errorf("preflight must allow X-Requested-With, headers: %v", w.Header())
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Error("credentials must stay allowed")
	}
}

func TestCookieLogoutClearsAndRevokes(t *testing.T) {
	e := newEnv(t)
	e.useKnownPassword(t)
	cookie := sessionCookie(e.browserLogin(t, nil)).Value

	w := e.browser(browserReq{method: "POST", path: "/api/auth/logout", cookie: cookie, header: map[string]string{"X-Requested-With": "XMLHttpRequest"}})
	if w.Code != http.StatusOK {
		t.Fatalf("logout: %d %s", w.Code, w.Body.String())
	}
	if c := sessionCookie(w); c == nil || c.MaxAge >= 0 || !c.HttpOnly {
		t.Errorf("logout must expire the cookie, got %+v", c)
	}
	if w := e.browser(browserReq{method: "GET", path: "/api/auth/me", cookie: cookie}); w.Code != http.StatusUnauthorized {
		t.Errorf("the old cookie after logout: want 401 got %d", w.Code)
	}
}

func TestMustChangePassword(t *testing.T) {
	e := newEnv(t)
	e.useKnownPassword(t)
	xhr := map[string]string{"X-Requested-With": "XMLHttpRequest"}

	t.Run("the flag is off for ordinary accounts", func(t *testing.T) {
		var out map[string]interface{}
		_ = json.Unmarshal(e.browserLogin(t, nil).Body.Bytes(), &out)
		if out["must_change_password"] != false {
			t.Errorf("login flag: %v", out["must_change_password"])
		}
	})

	time.Sleep(1100 * time.Millisecond)
	code, out := e.call(admin, "POST", "/api/admin/users/"+otherEmp.userID+"/reset-password", nil)
	if code != http.StatusOK {
		t.Fatalf("reset: %d %v", code, out)
	}
	temp, _ := out["temporary_password"].(string)
	var flagged bool
	e.db.QueryRow(`SELECT must_change_password FROM users WHERE id::text = $1`, otherEmp.userID).Scan(&flagged)
	if !flagged {
		t.Fatal("an admin reset must switch the flag on")
	}

	login := e.browser(browserReq{method: "POST", path: "/api/auth/login", body: map[string]string{"email": otherEmp.email, "password": temp}})
	var lo map[string]interface{}
	_ = json.Unmarshal(login.Body.Bytes(), &lo)
	if login.Code != 200 || lo["must_change_password"] != true {
		t.Fatalf("login must report the flag: %d %v", login.Code, lo)
	}
	cookie := sessionCookie(login).Value

	for _, c := range []struct{ method, path string }{
		{"GET", "/api/notifications"}, {"GET", "/api/menus"}, {"GET", "/api/portal/payslips"}, {"GET", "/api/admin/people"}, {"POST", "/api/notifications/read-all"},
	} {
		w := e.browser(browserReq{method: c.method, path: c.path, cookie: cookie, header: xhr})
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != http.StatusForbidden || body["code"] != "PASSWORD_CHANGE_REQUIRED" {
			t.Errorf("%s %s while flagged: want 403 PASSWORD_CHANGE_REQUIRED got %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
	if w := e.browser(browserReq{method: "GET", path: "/api/auth/me", cookie: cookie}); w.Code != 200 {
		t.Errorf("/api/auth/me while flagged: want 200 got %d", w.Code)
	} else {
		var me map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &me)
		if me["must_change_password"] != true {
			t.Errorf("me must expose the flag: %v", me)
		}
	}

	time.Sleep(1100 * time.Millisecond) // iat and password_changed_at have whole-second resolution
	change := e.browser(browserReq{method: "POST", path: "/api/account/password", cookie: cookie, header: xhr,
		body: map[string]string{"current_password": temp, "new_password": "Pilihan2026Aman"}})
	if change.Code != 200 {
		t.Fatalf("change while flagged: %d %s", change.Code, change.Body.String())
	}
	e.db.QueryRow(`SELECT must_change_password FROM users WHERE id::text = $1`, otherEmp.userID).Scan(&flagged)
	if flagged {
		t.Error("a successful change must switch the flag off")
	}
	fresh := sessionCookie(change)
	if fresh == nil {
		t.Fatal("change-password must refresh the session cookie")
	}
	if w := e.browser(browserReq{method: "GET", path: "/api/notifications", cookie: fresh.Value}); w.Code != 200 {
		t.Errorf("after the change the account must work: %d %s", w.Code, w.Body.String())
	}
	if w := e.browser(browserReq{method: "GET", path: "/api/auth/me", cookie: cookie}); w.Code != http.StatusUnauthorized {
		t.Errorf("the pre-change session must end: got %d", w.Code)
	}
}

func TestLogoutAllowedWhileFlagged(t *testing.T) {
	e := newEnv(t)
	e.useKnownPassword(t)
	e.db.Exec(`UPDATE users SET must_change_password = TRUE WHERE id::text = $1`, otherEmp.userID)
	if code, _ := e.rawCall(e.tokenFor(otherEmp), "POST", "/api/auth/logout", nil); code != http.StatusOK {
		t.Errorf("logout while flagged: want 200 got %d", code)
	}
}
