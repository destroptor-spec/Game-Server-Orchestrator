package httpapi

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// secureHeaders sets conservative security headers on every response.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// maxBody limits the size of request bodies to guard against memory exhaustion.
func maxBody(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limit > 0 && r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// rateLimiter is a per-key fixed-window counter, used to throttle auth attempts.
type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string]*windowCount
	now    func() time.Time
}

type windowCount struct {
	start time.Time
	count int
}

// maxRateLimiterKeys bounds the tracked-key map; once exceeded, expired entries
// are swept before inserting a new one.
const maxRateLimiterKeys = 4096

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		limit:  limit,
		window: window,
		hits:   map[string]*windowCount{},
		now:    func() time.Time { return time.Now() },
	}
}

func (rl *rateLimiter) allow(key string) bool {
	if rl.limit <= 0 {
		return true
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	wc := rl.hits[key]
	if wc == nil || now.Sub(wc.start) >= rl.window {
		if len(rl.hits) > maxRateLimiterKeys {
			rl.sweep(now)
		}
		rl.hits[key] = &windowCount{start: now, count: 1}
		return true
	}
	if wc.count >= rl.limit {
		return false
	}
	wc.count++
	return true
}

// sweep removes entries whose window has fully elapsed. The caller holds rl.mu.
func (rl *rateLimiter) sweep(now time.Time) {
	for key, wc := range rl.hits {
		if now.Sub(wc.start) >= rl.window {
			delete(rl.hits, key)
		}
	}
}

func (rl *rateLimiter) limitHandler(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.allow(clientIP(r)) {
			errorJSON(w, http.StatusTooManyRequests, "too many attempts, please slow down")
			return
		}
		next(w, r)
	}
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
