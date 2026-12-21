package api

import "testing"

func TestCleanCatalogDisplayTitle(t *testing.T) {
	cases := map[string]string{
		"FR - Loki (US)":          "Loki (US)",
		"SE-4K - Absolution":      "Absolution",
		"EN - Absolution (2024)":  "Absolution",
		"[SE] Loki":               "Loki",
		"Absolution (2024)":       "Absolution",
		"1984":                    "1984",
		"Blade Runner 2049":       "Blade Runner 2049",
		"Spider-Man: No Way Home": "Spider-Man: No Way Home",
		"  ":                      "",
	}
	for input, want := range cases {
		if got := cleanCatalogDisplayTitle(input); got != want {
			t.Errorf("cleanCatalogDisplayTitle(%q) = %q, want %q", input, got, want)
		}
	}
}
