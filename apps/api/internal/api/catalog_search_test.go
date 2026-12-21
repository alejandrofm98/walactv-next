package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNormalizeCatalogSearch(t *testing.T) {
	tests := map[string]string{
		"  LA-1  ":       "la 1",
		"Amélie & César": "amelie cesar",
		"東京 ２０２４":        "東京 ２０２４",
		"!!!":            "",
	}
	for input, want := range tests {
		if got := normalizeCatalogSearch(input); got != want {
			t.Errorf("normalizeCatalogSearch(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSafeTraktIntegrationErrorCode(t *testing.T) {
	for input, want := range map[string]string{
		"authorization_required": "authorization_required",
		"rate_limited":           "rate_limited",
		"arbitrary secret":       "remote_unavailable",
		"":                       "remote_unavailable",
	} {
		if got := safeTraktIntegrationErrorCode(input); got != want {
			t.Errorf("safeTraktIntegrationErrorCode(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLocalProgressFallbackPayloadKeepsLocalProgressAvailable(t *testing.T) {
	progress := []map[string]any{{"contentKey": "fixture", "positionSeconds": 42}}
	payload := localProgressFallbackPayload(progress, "authorization_required")
	if payload["source"] != "local" || payload["integrationStatus"] != "degraded" || payload["integrationErrorCode"] != "authorization_required" || payload["unmatchedCount"] != 0 {
		t.Fatalf("unexpected fallback contract fields: %#v", payload)
	}
	if got, ok := payload["progress"].([]map[string]any); !ok || len(got) != 1 || got[0]["positionSeconds"] != 42 {
		t.Fatalf("fallback lost local progress data: %#v", payload["progress"])
	}
}

func TestProgressFallbackGetsFreshContextAfterRemoteDeadline(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/progress", nil)
	remoteCtx, cancelRemote := context.WithDeadline(r.Context(), time.Now().Add(-time.Second))
	defer cancelRemote()
	if remoteCtx.Err() != context.DeadlineExceeded {
		t.Fatalf("fixture remote context should have expired, got %v", remoteCtx.Err())
	}
	fallbackCtx, cancelFallback := progressFallbackContext(r)
	defer cancelFallback()
	if err := fallbackCtx.Err(); err != nil {
		t.Fatalf("local fallback inherited expired Trakt context: %v", err)
	}
	if deadline, ok := fallbackCtx.Deadline(); !ok || !deadline.After(time.Now()) {
		t.Fatalf("local fallback has no fresh request budget: deadline=%v present=%t", deadline, ok)
	}
}
