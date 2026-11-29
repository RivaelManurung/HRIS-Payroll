package tests

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Routes that are public on purpose; anything else must answer 401 without a token.
var publicRoutes = map[string]bool{
	"GET /health":          true,
	"GET /ready":           true,
	"POST /api/auth/login": true,
}

func TestEveryRouteRejectsMissingToken(t *testing.T) {
	e := newEnv(t)
	routes, ok := e.router.(chi.Routes)
	if !ok {
		t.Fatal("router does not expose its routes")
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if publicRoutes[method+" "+route] {
			return nil
		}
		path := param.ReplaceAllString(route, "00000000-0000-0000-0000-000000000000")
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: want 401 got %d", method, route, w.Code)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 100 {
		t.Errorf("only %d routes were checked; the walk is not covering the router", checked)
	}
}
