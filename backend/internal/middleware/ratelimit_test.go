package middleware

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestClientIPKeyTrustedProxyBehavior(t *testing.T) {
	_, trustedNetwork, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatalf("ParseCIDR() error = %v", err)
	}
	trustedKey := NewClientIPKey([]*net.IPNet{trustedNetwork})

	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		realIP     string
		key        RateLimitKeyFunc
		want       string
	}{
		{
			name:       "untrusted peer ignores spoofed headers",
			remoteAddr: "203.0.113.10:12345",
			forwarded:  "198.51.100.9",
			realIP:     "198.51.100.10",
			key:        trustedKey,
			want:       "203.0.113.10",
		},
		{
			name:       "trusted peer prefers real ip",
			remoteAddr: "10.1.2.3:12345",
			realIP:     "198.51.100.10",
			forwarded:  "198.51.100.9, 198.51.100.10",
			key:        trustedKey,
			want:       "198.51.100.10",
		},
		{
			name:       "trusted peer uses rightmost forwarded entry",
			remoteAddr: "10.1.2.3:12345",
			forwarded:  "198.51.100.9, 198.51.100.10",
			key:        trustedKey,
			want:       "198.51.100.10",
		},
		{
			name:       "empty trusted list ignores headers",
			remoteAddr: "203.0.113.10:12345",
			forwarded:  "198.51.100.9, 198.51.100.10",
			realIP:     "198.51.100.10",
			key:        NewClientIPKey(nil),
			want:       "203.0.113.10",
		},
		{
			name:       "invalid trusted headers fall back to peer",
			remoteAddr: "10.1.2.3:12345",
			forwarded:  "spoof, also-not-an-ip",
			realIP:     "not-an-ip",
			key:        trustedKey,
			want:       "10.1.2.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			req.Header.Set("X-Forwarded-For", tt.forwarded)
			req.Header.Set("X-Real-IP", tt.realIP)
			if got := tt.key(req); got != tt.want {
				t.Fatalf("ClientIPKey() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRateLimiterLimitsByClientIP(t *testing.T) {
	limiter := NewRateLimiter(time.Minute, 2, ClientIPKey)
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		req.RemoteAddr = "203.0.113.10:12345"

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("request %d status = %d, want %d", i+1, rec.Code, http.StatusNoContent)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	req.RemoteAddr = "203.0.113.10:12345"

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("limited status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After header is empty")
	}
}

func TestRateLimiterSeparatesAuthenticatedUsers(t *testing.T) {
	limiter := NewRateLimiter(time.Minute, 1, AuthenticatedUserKey)
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	userA := uuid.New()
	userB := uuid.New()

	reqA := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	reqA = reqA.WithContext(auth.WithUserID(reqA.Context(), userA))
	recA := httptest.NewRecorder()
	handler.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusNoContent {
		t.Fatalf("user A first status = %d, want %d", recA.Code, http.StatusNoContent)
	}

	reqA2 := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	reqA2 = reqA2.WithContext(auth.WithUserID(reqA2.Context(), userA))
	recA2 := httptest.NewRecorder()
	handler.ServeHTTP(recA2, reqA2)
	if recA2.Code != http.StatusTooManyRequests {
		t.Fatalf("user A second status = %d, want %d", recA2.Code, http.StatusTooManyRequests)
	}

	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	reqB = reqB.WithContext(auth.WithUserID(reqB.Context(), userB))
	recB := httptest.NewRecorder()
	handler.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusNoContent {
		t.Fatalf("user B first status = %d, want %d", recB.Code, http.StatusNoContent)
	}
}
