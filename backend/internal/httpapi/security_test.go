package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/app"
	"github.com/lgsm-gui/control-plane/backend/internal/config"
)

func TestRateLimiterAllowsThenBlocks(t *testing.T) {
	rl := newRateLimiter(2, time.Minute)
	if !rl.allow("ip1") || !rl.allow("ip1") {
		t.Fatal("first two attempts should be allowed")
	}
	if rl.allow("ip1") {
		t.Fatal("third attempt should be blocked")
	}
	if !rl.allow("ip2") {
		t.Fatal("a different key should have its own budget")
	}
}

func TestRateLimiterWindowResets(t *testing.T) {
	rl := newRateLimiter(1, time.Minute)
	cur := time.Unix(1000, 0)
	rl.now = func() time.Time { return cur }
	if !rl.allow("ip1") {
		t.Fatal("first attempt should be allowed")
	}
	if rl.allow("ip1") {
		t.Fatal("second attempt within window should be blocked")
	}
	cur = cur.Add(2 * time.Minute)
	if !rl.allow("ip1") {
		t.Fatal("attempt after window should be allowed")
	}
}

func TestRateLimiterSweepEvictsExpired(t *testing.T) {
	rl := newRateLimiter(5, time.Minute)
	cur := time.Unix(1000, 0)
	rl.now = func() time.Time { return cur }
	for i := 0; i < 10; i++ {
		rl.allow("ip-" + string(rune('a'+i)))
	}
	if len(rl.hits) != 10 {
		t.Fatalf("expected 10 tracked keys, got %d", len(rl.hits))
	}
	cur = cur.Add(2 * time.Minute) // all windows now elapsed
	rl.sweep(cur)
	if len(rl.hits) != 0 {
		t.Fatalf("expected sweep to evict all expired keys, got %d", len(rl.hits))
	}
}

func TestRateLimiterZeroMeansUnlimited(t *testing.T) {
	rl := newRateLimiter(0, time.Minute)
	for i := 0; i < 50; i++ {
		if !rl.allow("ip") {
			t.Fatal("zero limit should never block")
		}
	}
}

func TestAuthEndpointRateLimited(t *testing.T) {
	cfg := config.Config{
		Storage: "memory", Executor: "dry-run", SessionCookieName: "s", SessionTTL: time.Hour,
		AppMasterKey: "unit-test-master-key-0123456789", AllowedOrigin: "*", AuthRateLimit: 2,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	application, err := app.New(context.Background(), cfg, logger)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	srv := httptest.NewServer(NewServer(application).Routes())
	defer srv.Close()

	var lastStatus int
	for i := 0; i < 4; i++ {
		resp, err := http.Post(srv.URL+"/api/auth/login", "application/json", strings.NewReader(`{"email":"x@y.z","password":"nope"}`))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		lastStatus = resp.StatusCode
		_ = resp.Body.Close()
	}
	if lastStatus != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after exceeding the auth rate limit, got %d", lastStatus)
	}
}

func TestSecureHeadersSet(t *testing.T) {
	rec := httptest.NewRecorder()
	handler := secureHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing X-Content-Type-Options")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing X-Frame-Options")
	}
}
