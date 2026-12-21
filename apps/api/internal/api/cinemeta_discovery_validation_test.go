package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscoveryOptionalCategoryValidation(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"type=movie", http.StatusNotFound},
		{"type=series", http.StatusNotFound},
		{"type=movie&categoryId=", http.StatusNotFound},
		{"type=movie&categoryId=123", http.StatusNotFound},
		{"type=movie&categoryId=not-a-number", http.StatusBadRequest},
		{"type=movie&categoryId=12%2F3", http.StatusBadRequest},
	} {
		t.Run(tc.query, func(t *testing.T) {
			a := testAPI(nil)
			r := sessionRequest(http.MethodGet, "/api/v1/sources/missing/discovery?"+tc.query, "owner", nil)
			r.SetPathValue("id", "missing")
			w := httptest.NewRecorder()
			a.getCinemetaDiscovery(w, r)
			if w.Code != tc.want {
				t.Fatalf("got HTTP %d, want %d", w.Code, tc.want)
			}
		})
	}
}
