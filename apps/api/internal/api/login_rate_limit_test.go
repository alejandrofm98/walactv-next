package api

import (
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginClientIDUsesPeerAndOnlyTrustedRealIP(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		headers map[string]string
		want    string
	}{
		{
			name:    "public peer ignores forwarded headers",
			remote:  "203.0.113.10:5000",
			headers: map[string]string{"X-Real-IP": "198.51.100.7", "X-Forwarded-For": "198.51.100.8"},
			want:    "203.0.113.10",
		},
		{
			name:    "trusted private proxy accepts real ip",
			remote:  "10.0.0.5:5000",
			headers: map[string]string{"X-Real-IP": "198.51.100.7"},
			want:    "198.51.100.7",
		},
		{
			name:    "trusted loopback proxy accepts real ip",
			remote:  "127.0.0.1:5000",
			headers: map[string]string{"X-Real-IP": "2001:db8::1"},
			want:    "2001:db8::1",
		},
		{
			name:    "invalid real ip falls back to trusted peer",
			remote:  "127.0.0.1:5000",
			headers: map[string]string{"X-Real-IP": "not-an-ip"},
			want:    "127.0.0.1",
		},
		{
			name:   "ipv4 mapped address is unmapped",
			remote: "[::ffff:192.0.2.5]:1234",
			want:   "192.0.2.5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.RemoteAddr = tc.remote
			for name, value := range tc.headers {
				r.Header.Set(name, value)
			}
			if got := loginClientID(r); got != tc.want {
				t.Fatalf("loginClientID() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoginLimiterKeyIsNormalizedPairAndHashed(t *testing.T) {
	var l loginAttemptLimiter
	secret := []byte(strings.Repeat("k", 32))
	a := l.key(secret, "203.0.113.10", "  Alice ")
	b := l.key(secret, "203.0.113.10", "alice")
	c := l.key(secret, "203.0.113.11", "alice")
	if a != b {
		t.Fatal("username normalization must not change the pair key")
	}
	if a == c {
		t.Fatal("different clients must not share a pair key")
	}
	if strings.Contains(a, "alice") || strings.Contains(a, "203.0.113.10") {
		t.Fatal("pair key must not retain raw username or client")
	}
}

func TestLoginAttemptLimiterCountsBeforeVerificationAndRecovers(t *testing.T) {
	var l loginAttemptLimiter
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	key := "pair"
	for i := 0; i < loginAttemptLimit; i++ {
		if retry, limited := l.begin(key, now.Add(time.Duration(i)*time.Second)); limited {
			t.Fatalf("attempt %d limited early with retry %s", i+1, retry)
		}
	}
	retry, limited := l.begin(key, now.Add(time.Minute))
	if !limited {
		t.Fatal("attempt over the limit must be limited")
	}
	if retry <= 0 || retry > loginAttemptWindow {
		t.Fatalf("retry = %s, want within (0, %s]", retry, loginAttemptWindow)
	}
	if _, limited := l.begin(key, now.Add(loginAttemptWindow)); limited {
		t.Fatal("window expiry must admit again")
	}
}

func TestLoginAttemptLimiterIsolatesPairsAndClear(t *testing.T) {
	var l loginAttemptLimiter
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	userOne := "one"
	userTwo := "two"
	for i := 0; i < loginAttemptLimit; i++ {
		l.begin(userOne, now)
		l.begin(userTwo, now)
	}
	if _, limited := l.begin(userOne, now); !limited {
		t.Fatal("user one must be limited")
	}
	l.clear(userOne)
	if _, limited := l.begin(userOne, now); limited {
		t.Fatal("clear must reset only the successful pair")
	}
	if _, limited := l.begin(userTwo, now); !limited {
		t.Fatal("clearing one pair must not reset another")
	}
}

func TestLoginAttemptLimiterConcurrentLimit(t *testing.T) {
	var l loginAttemptLimiter
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, limited := l.begin("pair", now); !limited {
				admitted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := admitted.Load(); got != loginAttemptLimit {
		t.Fatalf("admitted = %d, want %d", got, loginAttemptLimit)
	}
}
