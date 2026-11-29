package http

import (
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	jsonBodyLimit   = 1 << 20
	uploadBodyLimit = 12 << 20
)

// limitBody caps every request body in one place: JSON gets a small limit, multipart uploads a larger one.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := int64(jsonBodyLimit)
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				limit = uploadBodyLimit
			}
			if r.ContentLength > limit {
				writeError(w, http.StatusRequestEntityTooLarge, "Ukuran permintaan melebihi batas")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func isBodyTooLarge(err error) bool {
	var tooLarge *http.MaxBytesError
	return errors.As(err, &tooLarge)
}

// parseProxyList reads TRUSTED_PROXIES: comma separated IPs or CIDR ranges.
func parseProxyList(raw string) []*net.IPNet {
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil && ip.To4() != nil {
				part += "/32"
			} else {
				part += "/128"
			}
		}
		if _, n, err := net.ParseCIDR(part); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func inNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIPMiddleware sets RemoteAddr to the bare client IP. Forwarding headers are honoured only
// when the TCP peer is a configured trusted proxy; by default they are ignored.
func clientIPMiddleware(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}
			ip := host
			if peer := net.ParseIP(host); peer != nil && inNets(peer, trusted) {
				ip = forwardedClient(r, peer, trusted)
			}
			r.RemoteAddr = ip
			next.ServeHTTP(w, r)
		})
	}
}

// forwardedClient walks X-Forwarded-For from the right and returns the first hop that is not a trusted proxy.
func forwardedClient(r *http.Request, peer net.IP, trusted []*net.IPNet) string {
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		ip := net.ParseIP(hop)
		if ip == nil {
			break
		}
		if !inNets(ip, trusted) {
			return ip.String()
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil && !inNets(ip, trusted) {
		return ip.String()
	}
	return peer.String()
}

var defaultDevOrigins = []string{"http://localhost:3000", "http://127.0.0.1:3000", "http://localhost:3001", "http://127.0.0.1:3001"}

// corsOriginsFromEnv reads CORS_ALLOWED_ORIGINS; the localhost defaults apply only outside production.
func corsOriginsFromEnv() []string {
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
		var out []string
		for _, o := range strings.Split(raw, ",") {
			if o = strings.TrimSpace(o); o != "" {
				out = append(out, o)
			}
		}
		return out
	}
	if os.Getenv("APP_ENV") == "production" {
		return nil
	}
	return defaultDevOrigins
}

const (
	loginMaxFailures   = 5
	loginIPMaxFailures = 50
	loginWindow        = 15 * time.Minute
)

// attemptLimiter counts failures per key inside a sliding window. State is in memory, so it resets
// on restart and is per instance.
type attemptLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	window   time.Duration
}

func newAttemptLimiter() *attemptLimiter { return newWindowLimiter(loginWindow) }

func newWindowLimiter(window time.Duration) *attemptLimiter {
	return &attemptLimiter{failures: map[string][]time.Time{}, window: window}
}

func (l *attemptLimiter) prune(key string, now time.Time) []time.Time {
	kept := l.failures[key][:0]
	for _, t := range l.failures[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = kept
	return kept
}

// retryAfter is zero while the key is under the limit, otherwise the time until the oldest failure expires.
func (l *attemptLimiter) retryAfter(key string, limit int, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	hits := l.prune(key, now)
	if len(hits) < limit {
		return 0
	}
	return l.window - now.Sub(hits[len(hits)-limit])
}

func (l *attemptLimiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.failures) > 10000 {
		for k := range l.failures {
			l.prune(k, now)
		}
	}
	l.failures[key] = append(l.prune(key, now), now)
}

func (l *attemptLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}
