package api

import (
	"regexp"
	"strings"
)

var catalogProviderPrefix = regexp.MustCompile(`(?i)^\s*(?:\[[^\]]{1,40}\]\s*|[A-Z0-9+]{1,12}(?:-[A-Z0-9+]{1,8})?\s+-\s+)`)
var catalogDisplayYear = regexp.MustCompile(`\s*\((?:18|19|20|21)\d{2}\)\s*$`)

// cleanCatalogDisplayTitle removes provider language/quality prefixes and a
// trailing parenthesized release year from an unidentified catalog title. It
// is presentation-only: stable library keys and playback identifiers are never
// derived from the display title.
func cleanCatalogDisplayTitle(raw string) string {
	original := strings.TrimSpace(raw)
	title := original
	for i := 0; i < 3; i++ {
		next := strings.TrimSpace(catalogProviderPrefix.ReplaceAllString(title, ""))
		if next == title || next == "" {
			break
		}
		title = next
	}
	title = strings.TrimSpace(mediaExtension.ReplaceAllString(title, ""))
	if catalogDisplayYear.MatchString(title) {
		trimmed := strings.TrimSpace(catalogDisplayYear.ReplaceAllString(title, ""))
		if trimmed != "" {
			title = trimmed
		}
	}
	if title == "" {
		return original
	}
	return title
}

// catalogGroupTitleSQL is a static SQL expression that normalizes an
// unidentified provider title for conservative fallback grouping. Rows with a
// verified IMDb or TMDB identity are grouped by that identity instead.
func catalogGroupTitleSQL(expr string) string {
	cleaned := "regexp_replace(" + expr + ", '^[[:space:]]*(\\[[^]]{1,40}\\][[:space:]]*)+', '', 'g')"
	cleaned = "regexp_replace(" + cleaned + ", '^[[:space:]]*[[:alnum:]+]{1,12}(-[[:alnum:]+]{1,8})?[[:space:]]+-[[:space:]]+', '', 'gi')"
	cleaned = "regexp_replace(" + cleaned + ", '\\.(mkv|mp4|avi|mov|m4v|wmv|ts|mpeg|mpg)[[:space:]]*$', '', 'gi')"
	cleaned = "regexp_replace(" + cleaned + ", '\\m(4k|2160p|1080p|720p|480p|hdtv|web[- ]?dl|blu[- ]?ray|brrip|dvdrip|hdrip|x264|x265|hevc|aac|latino|castellano|espanol|español|dual audio|subtitulado)\\M', ' ', 'gi')"
	cleaned = "regexp_replace(" + cleaned + ", '[[:space:]]*\\((18|19|20|21)[0-9]{2}\\)[[:space:]]*$', '', 'g')"
	cleaned = "regexp_replace(" + cleaned + ", '[._]+', ' ', 'g')"
	return normalizedCatalogSearchSQL(cleaned)
}
