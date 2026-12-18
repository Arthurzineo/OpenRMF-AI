package middleware

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"golang.org/x/time/rate"
)

type RateLimitKeyFunc func(*http.Request) string

type rateLimitEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type RateLimiter struct {
	burst    int
	interval time.Duration
	keyFunc  RateLimitKeyFunc
	mu       sync.Mutex
	entries  map[string]*rateLimitEntry
	now      func() time.Time
}

func NewRateLimiter(interval time.Duration, burst int, keyFunc RateLimitKeyFunc) *RateLimiter {
	if interval <= 0 {
		interval = time.Second
	}
	if burst <= 0 {
		burst = 1
	}
	if keyFunc == nil {
		keyFunc = ClientIPKey
	}

	return &RateLimiter{
		burst:    burst,
		interval: interval,
		keyFunc:  keyFunc,
		entries:  make(map[string]*rateLimitEntry),
		now:      time.Now,
	}
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(r) {
			w.Header().Set("Retry-After", retryAfterSeconds(l.interval))
			server.WriteError(w, http.StatusTooManyRequests, server.CodeRateLimited, "rate limit exceeded", nil)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (l *RateLimiter) allow(r *http.Request) bool {
	key := strings.TrimSpace(l.keyFunc(r))
	if key == "" {
		key = ClientIPKey(r)
	}

	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := l.entries[key]
	if entry == nil {
		entry = &rateLimitEntry{limiter: rate.NewLimiter(rate.Every(l.interval), l.burst)}
		l.entries[key] = entry
	}
	entry.lastSeen = now
	l.cleanupLocked(now)
	return entry.limiter.AllowN(now, 1)
}

func (l *RateLimiter) cleanupLocked(now time.Time) {
	ttl := l.interval * time.Duration(l.burst*2)
	if ttl < time.Minute {
		ttl = time.Minute
	}

	for key, entry := range l.entries {
		if now.Sub(entry.lastSeen) > ttl {
			delete(l.entries, key)
		}
	}
}

func NewClientIPKey(trustedProxies []*net.IPNet) RateLimitKeyFunc {
	return func(r *http.Request) string {
		peer, peerIP := requestPeer(r.RemoteAddr)
		if peerIP == nil || !isTrustedProxy(peerIP, trustedProxies) {
			return peer
		}

		if realIP := parseIPHeader(r.Header.Get("X-Real-IP")); realIP != nil {
			return realIP.String()
		}
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(forwarded) - 1; i >= 0; i-- {
			if forwardedIP := parseIPHeader(forwarded[i]); forwardedIP != nil {
				return forwardedIP.String()
			}
		}
		return peer
	}
}

func ClientIPKey(r *http.Request) string {
	return NewClientIPKey(nil)(r)
}

func requestPeer(remoteAddr string) (string, net.IP) {
	remoteAddr = strings.TrimSpace(remoteAddr)
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String(), ip
		}
		return strings.TrimSpace(host), nil
	}
	if ip := net.ParseIP(remoteAddr); ip != nil {
		return ip.String(), ip
	}
	return remoteAddr, nil
}

func parseIPHeader(value string) net.IP {
	return net.ParseIP(strings.TrimSpace(value))
}

func isTrustedProxy(peer net.IP, trustedProxies []*net.IPNet) bool {
	for _, network := range trustedProxies {
		if network != nil && network.Contains(peer) {
			return true
		}
	}
	return false
}

func AuthenticatedUserKey(r *http.Request) string {
	if userID, ok := auth.UserIDFrom(r.Context()); ok {
		return userID.String()
	}
	return ClientIPKey(r)
}

func retryAfterSeconds(interval time.Duration) string {
	seconds := int(interval.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}
