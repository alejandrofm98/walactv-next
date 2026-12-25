package api

import "testing"

func TestCatalogLanguageInferenceFromProviderPrefixes(t *testing.T) {
	for _, tc := range []struct{ title, category, want string }{
		{"EN - The Interview", "", "en"},
		{"EN  -  The Interview", "", "en"},
		{"DE  - Arlington Road (1999)", "", "de"},
		{"FR  - Lou (2022)", "", "fr"},
		{"4K-AR - Twisters (2024)", "", "ar"},
		{"4K-DE-DV - Film", "", "de"},
		{"4K-FR-HDR - Film", "", "fr"},
		{"4K-EN - Film", "", "en"},
		{"4K-IT - Film", "", "it"},
		{"4K-NL - Film", "", "nl"},
		{"4K-PL - Twisters", "", "pl"},
		{"4K-TR - Film", "", "tr"},
		{"4K-IN - 28 Years Later", "", "hi"},
		{"AF-EN - 13 Letters", "", "en"},
		{"PT/BR - Filme", "", "pt"},
		{"PT/BR - Filme", "CATEGORY", "pt"},
		{"AL  - Boxcutter (2025)", "", "sq"},
		{"GR - Donald Cried", "", "el"},
		{"IR  - A Samurai in Time (2024)", "", "fa"},
		{"RU - BoBoiBoy Movie 2", "", "ru"},
		{"RO  - 10 Things", "", "ro"},
		{"IL  - האיש", "", "he"},
		{"PH  - Wonderful Nightmare", "", "tl"},
		{"DK  - Paraplymordet", "", "da"},
		{"PK - Naats", "", "ur"},
		{"BG - Hawaii Five-0", "", "bg"},
		{"QC  - Bye Bye 2021", "", "fr"},
		{"LA  - La Tierra Errante", "", "es-419"},
		{"BR - 21 Bridges (2019)", "", "pt"},
		{"JP - 10 Days of a Curious Man", "", "ja"},
		{"NO  - Kjartan rydder opp", "", "no"},
		{"IS - Peter Rabbit", "", "is"},
		{"MT - Għax Jien...Inħobbok", "", "mt"},
		{"BN - (Tillu)²", "", "bn"},
		{"KU - Hitman's Wife's Bodyguard", "", "ku"},
		{"ES - 10.000 (2008)", "", "es-es"},
		{"LAT| Película", "", "es-419"},
		{"Película", "DE - FILME 1940/2024", "de"},
		{"Película", "IR - PERSIAN SUB/DUB", "fa"},
		{"Película", "EN - NEW RELEASE", "en"},
		{"Película", "SVENSKA 2020 & GAMMAL", "sv"},
		{"Película", "AL - FILMA SHQIPTAR", "sq"},
		{"Película", "KURDISH MOVIES", "ku"},
		// Quality/platform prefixes are not languages.
		{"4K-AMZ - Space Cadet (2024)", "", "und"},
		{"NF - Some Movie", "", "und"},
		{"TOP MOVIES BLURAY", "TOP MOVIES", "und"},
		// Ordinary title words before punctuation must not become languages.
		{"It: Chapter Two", "", "und"},
		{"In - The Middle", "", "und"},
		{"No sé de dónde", "Drama", "und"},
	} {
		if got := inferCatalogLanguage(tc.title, tc.category); got != tc.want {
			t.Errorf("inferCatalogLanguage(%q,%q)=%q want %q", tc.title, tc.category, got, tc.want)
		}
	}
}
