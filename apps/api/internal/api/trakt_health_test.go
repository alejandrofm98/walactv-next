package api

import (
	"errors"
	"net/http"
	"testing"
)

func TestClassifyTraktHealthDistinguishesForbiddenFromInvalidToken(t *testing.T) {
	if state, cause := classifyTraktHealth(http.StatusForbidden, nil, errors.New("forbidden")); state != "degraded" || cause != "remote_rejected" {
		t.Fatalf("generic forbidden response classified as %q/%q", state, cause)
	}
	if state, cause := classifyTraktHealth(http.StatusUnauthorized, nil, errors.New("unauthorized")); state != "reauthorization_required" || cause != "authorization_required" {
		t.Fatalf("unauthorized response classified as %q/%q", state, cause)
	}
	if state, cause := classifyTraktHealth(http.StatusForbidden, []byte(`{"error":"invalid_grant"}`), errors.New("forbidden")); state != "reauthorization_required" || cause != "authorization_required" {
		t.Fatalf("explicit invalid grant classified as %q/%q", state, cause)
	}
}

func TestRetryTraktCallOnceAfterUnauthorized(t *testing.T) {
	refreshes, retries := 0, 0
	status, _, _, err := retryTraktUnauthorized(http.StatusUnauthorized, nil, nil, errors.New("unauthorized"),
		func() (string, error) { refreshes++; return "fresh-token", nil },
		func(token string) (int, []byte, http.Header, error) {
			retries++
			if token != "fresh-token" {
				t.Fatalf("retry used token %q", token)
			}
			return http.StatusOK, []byte(`{}`), nil, nil
		})
	if err != nil || status != http.StatusOK || refreshes != 1 || retries != 1 {
		t.Fatalf("refresh/retry result: status=%d refreshes=%d retries=%d err=%v", status, refreshes, retries, err)
	}
}

func TestRetryTraktCallDoesNotRefreshForbidden(t *testing.T) {
	refreshes := 0
	status, _, _, err := retryTraktUnauthorized(http.StatusForbidden, nil, nil, errors.New("forbidden"),
		func() (string, error) { refreshes++; return "fresh-token", nil },
		func(string) (int, []byte, http.Header, error) { t.Fatal("unexpected retry"); return 0, nil, nil, nil })
	if err == nil || status != http.StatusForbidden || refreshes != 0 {
		t.Fatalf("forbidden response triggered refresh: status=%d refreshes=%d err=%v", status, refreshes, err)
	}
}

func TestRetryTraktCallRefreshFailureIsMarked(t *testing.T) {
	status, _, _, err := retryTraktUnauthorized(http.StatusUnauthorized, nil, nil, errors.New("unauthorized"),
		func() (string, error) { return "", errors.New("invalid_grant") },
		func(string) (int, []byte, http.Header, error) { t.Fatal("unexpected retry"); return 0, nil, nil, nil })
	if status != http.StatusUnauthorized || !isTraktAuthRefreshError(err) {
		t.Fatalf("refresh failure not preserved: status=%d err=%v", status, err)
	}
}
