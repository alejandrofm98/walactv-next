package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	loginAttemptWindow  = 10 * time.Minute
	loginAttemptLimit   = 5
	loginAttemptMaxKeys = 8192
)

var dummyLoginPasswordHash = func() []byte {
	hash, _ := bcrypt.GenerateFromPassword([]byte("walactv-invalid-account-dummy-password"), bcrypt.DefaultCost)
	return hash
}()

type loginAttempt struct {
	startedAt time.Time
	lastSeen  time.Time
	count     int
}

// loginAttemptLimiter is intentionally process-local. Deployments currently
// require a single API replica; Nginx also limits requests by its peer IP.
// Keys are HMACs so raw usernames are not retained in memory.
type loginAttemptLimiter struct {
	mu     sync.Mutex
	byUser map[string]loginAttempt
}

func (l *loginAttemptLimiter) key(secret []byte, client, username string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("walactv-login-pair-v2\x00"))
	_, _ = mac.Write([]byte(client))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(strings.ToLower(strings.TrimSpace(username))))
	return string(mac.Sum(nil))
}

// loginClientID derives the rate-limit client from the connection. Forwarded
// headers are only accepted when the immediate peer is a trusted loopback or
// private-network proxy (Nginx in the supported deployment overwrites
// X-Real-IP with $remote_addr).
func loginClientID(r *http.Request) string {
	host := strings.TrimSpace(r.RemoteAddr)
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	host = strings.Trim(host, "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		if host == "" {
			return "unknown"
		}
		return host
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() {
		if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
			if parsed, parseErr := netip.ParseAddr(real); parseErr == nil {
				return parsed.Unmap().String()
			}
		}
	}
	return addr.String()
}

// begin admits at most five requests per client/username pair in a rolling
// fixed window.
// It counts attempts before password verification so concurrent requests
// cannot all pass the check before any one of them records a failure.
func (l *loginAttemptLimiter) begin(key string, now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byUser == nil {
		l.byUser = make(map[string]loginAttempt)
	}
	entry, exists := l.byUser[key]
	if exists && now.Sub(entry.startedAt) >= loginAttemptWindow {
		delete(l.byUser, key)
		exists = false
	}
	if exists && entry.count >= loginAttemptLimit {
		entry.lastSeen = now
		l.byUser[key] = entry
		return max(time.Second, loginAttemptWindow-now.Sub(entry.startedAt)), true
	}
	if !exists {
		if len(l.byUser) >= loginAttemptMaxKeys {
			var oldestKey string
			var oldest time.Time
			for candidate, item := range l.byUser {
				if now.Sub(item.startedAt) >= loginAttemptWindow {
					delete(l.byUser, candidate)
					continue
				}
				if oldestKey == "" || item.lastSeen.Before(oldest) {
					oldestKey, oldest = candidate, item.lastSeen
				}
			}
			if len(l.byUser) >= loginAttemptMaxKeys && oldestKey != "" {
				delete(l.byUser, oldestKey)
			}
		}
		entry = loginAttempt{startedAt: now, count: 0}
	}
	entry.count++
	entry.lastSeen = now
	l.byUser[key] = entry
	return 0, false
}

func (l *loginAttemptLimiter) clear(key string) {
	l.mu.Lock()
	delete(l.byUser, key)
	l.mu.Unlock()
}
