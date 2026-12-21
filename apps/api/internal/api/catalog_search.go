package api

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// normalizeCatalogSearch folds accents and punctuation for consistent catalog
// matching. It is deliberately a normalization step, not a fuzzy identity rule.
func normalizeCatalogSearch(value string) string {
	value = norm.NFD.String(strings.ToLower(strings.TrimSpace(value)))
	var out strings.Builder
	space := true
	for _, r := range value {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			out.WriteRune(r)
			space = false
			continue
		}
		if !space {
			out.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(out.String())
}

// PostgreSQL equivalent for already stored text. Keep this expression static
// so query parameters remain values and catalog identifiers cannot be injected.
func normalizedCatalogSearchSQL(expression string) string {
	return "btrim(regexp_replace(translate(lower(" + expression + "), 'áàâäãåāăąéèêëēĕėęěíìîïĩīĭįóòôöõøōŏőúùûüũūŭůűųýÿñçšžæœ', 'aaaaaaaaaeeeeeeeeeiiiiiiiiooooooooouuuuuuuuuuyyncszao'), '[^[:alnum:]]+', ' ', 'g'))"
}
