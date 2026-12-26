package api

import (
	"embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The legacy channel mapping and variant resources come from the previous
// walactv-scrapper project. They are embedded so event channel names from
// futbolenlatv can be matched against the live channels of each user's
// current IPTV source without coupling to the old provider database.
//
//go:embed eventsdata/mapeo_canales_futbol_en_tv.json eventsdata/canales.json
var eventMappingFiles embed.FS

type legacyEventVariant struct {
	Nombre         string `json:"nombre"`
	GrupoContains  string `json:"grupo_contains"`
	NombreContains string `json:"nombre_contains"`
	NombreRegex    string `json:"nombre_regex"`
	GrupoRegex     string `json:"grupo_regex"`
}

type eventAliasCandidate struct {
	group string
	score int
}

type eventPatternAlias struct {
	group         string
	catContains   string
	titleContains string
	titleRegex    *regexp.Regexp
	catRegex      *regexp.Regexp
}

type eventChannelCatalog struct {
	groupNames       map[string]string
	sourceAliases    map[string]string
	aliasLookup      map[string][]eventAliasCandidate
	patterns         []eventPatternAlias
	providerPatterns []string
}

var (
	eventCatalogOnce  sync.Once
	eventCatalogValue *eventChannelCatalog
)

var (
	eventBracketPattern        = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	eventProviderPipePattern   = regexp.MustCompile(`(?i)^\s*[a-z]{2,4}\s*[|:]\s*`)
	eventProviderDashPattern   = regexp.MustCompile(`(?i)^\s*(?:es|av|tv|go|m\+|mplus|tf|prime|player|atres|4k|8k)\s*-\s*`)
	eventQualityTokenSet       = map[string]struct{}{"8k": {}, "4k": {}, "uhd": {}, "fhd": {}, "hd": {}, "sd": {}, "raw": {}, "hevc": {}, "h264": {}, "h265": {}, "3840p": {}, "2160p": {}, "1080p": {}, "720p": {}, "576p": {}, "480p": {}, "360p": {}, "hdr": {}, "dv": {}, "liveevent": {}, "opcion": {}, "orange": {}}
	eventUFCChannelPreferences = map[string][]string{
		"default": {"TNT SPORTS", "PARAMOUNT PRELIMS ES", "PARAMOUNT PRELIMS EN", "PARAMOUNT MAIN ES", "PARAMOUNT MAIN EN"},
		"prelims": {"PARAMOUNT PRELIMS ES", "PARAMOUNT PRELIMS EN"},
		"main":    {"PARAMOUNT MAIN ES", "PARAMOUNT MAIN EN"},
	}
	eventCountryTokens = map[string]struct{}{
		"es": {}, "en": {}, "uk": {}, "fr": {}, "de": {}, "it": {}, "pt": {}, "us": {}, "mx": {}, "ar": {},
		"cl": {}, "co": {}, "pe": {}, "lat": {}, "av": {}, "tv": {}, "go": {}, "tf": {}, "wc": {},
	}
	eventChannelQualityMatchers = []struct {
		re   *regexp.Regexp
		rank int
	}{
		{regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:8k|4320p?)(?:[^a-z0-9]|$)`), 6},
		{regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:4k|uhd|2160p?)(?:[^a-z0-9]|$)`), 5},
		{regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:fhd|full[-\s]?hd|1080[pi]?)(?:[^a-z0-9]|$)`), 4},
		{regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:hd|720p?)(?:[^a-z0-9]|$)`), 3},
		{regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:sd|576[pi]?|480[pi]?|360[pi]?)(?:[^a-z0-9]|$)`), 2},
	}
)

func eventChannelCatalogInstance() *eventChannelCatalog {
	eventCatalogOnce.Do(func() {
		eventCatalogValue = buildEventChannelCatalog()
	})
	return eventCatalogValue
}

func sortedStringKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cleanEventText(raw string, maxRunes int) string {
	if !utf8.ValidString(raw) {
		raw = strings.ToValidUTF8(raw, "")
	}
	var out strings.Builder
	space := true
	count := 0
	for _, r := range raw {
		if unicode.IsControl(r) {
			if unicode.IsSpace(r) {
				r = ' '
			} else {
				continue
			}
		}
		if unicode.IsSpace(r) {
			if count > 0 && !space {
				out.WriteByte(' ')
				count++
				space = true
			}
			continue
		}
		if count >= maxRunes {
			break
		}
		out.WriteRune(r)
		count++
		space = false
	}
	return strings.TrimSpace(out.String())
}

func cleanEventChannelSource(raw string) string {
	name := cleanEventText(raw, 200)
	if idx := strings.IndexAny(name, "(["); idx >= 0 {
		name = strings.TrimSpace(name[:idx])
	}
	if idx := strings.Index(name, ":"); idx >= 0 {
		tail := strings.ToUpper(strings.TrimSpace(name[idx+1:]))
		if strings.Contains(tail, "VER PARTIDO") || strings.Contains(tail, "VER GRATIS") {
			name = strings.TrimSpace(name[:idx])
		}
	}
	return strings.TrimSpace(strings.TrimRight(name, ":-–—"))
}

// eventChannelKey folds punctuation, accents, M+/M., quality tags and common
// provider prefixes. It returns a space-separated key suitable for exact
// alias comparison against the embedded historical mappings.
func eventChannelKey(raw string) string {
	value := strings.TrimSpace(raw)
	for i := 0; i < 3; i++ {
		next := eventBracketPattern.ReplaceAllString(value, " ")
		if next == value {
			break
		}
		value = next
	}
	value = strings.TrimSpace(value)
	if eventProviderPipePattern.MatchString(value) {
		value = eventProviderPipePattern.ReplaceAllString(value, "")
	}
	if eventProviderDashPattern.MatchString(value) {
		value = eventProviderDashPattern.ReplaceAllString(value, "")
	}
	value = norm.NFD.String(strings.ToLower(value))
	tokens := make([]string, 0, 8)
	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		token := current.String()
		current.Reset()
		if _, quality := eventQualityTokenSet[token]; quality {
			return
		}
		tokens = append(tokens, token)
	}
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			current.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return strings.Join(tokens, " ")
}

func inferEventChannelQuality(title string) int {
	for _, matcher := range eventChannelQualityMatchers {
		if matcher.re.MatchString(title) {
			return matcher.rank
		}
	}
	return 1
}

func buildEventChannelCatalog() *eventChannelCatalog {
	mappingRaw, err := eventMappingFiles.ReadFile("eventsdata/mapeo_canales_futbol_en_tv.json")
	if err != nil {
		panic("events: embedded channel mapping is unavailable: " + err.Error())
	}
	variantsRaw, err := eventMappingFiles.ReadFile("eventsdata/canales.json")
	if err != nil {
		panic("events: embedded channel variants are unavailable: " + err.Error())
	}
	var sourceToDisplay map[string]string
	if err := json.Unmarshal(mappingRaw, &sourceToDisplay); err != nil {
		panic("events: invalid embedded channel mapping: " + err.Error())
	}
	var displayToVariants map[string][]legacyEventVariant
	if err := json.Unmarshal(variantsRaw, &displayToVariants); err != nil {
		panic("events: invalid embedded channel variants: " + err.Error())
	}

	groupNames := map[string]string{}
	addGroup := func(display string) string {
		key := eventChannelKey(display)
		if key == "" {
			return ""
		}
		if _, exists := groupNames[key]; !exists {
			groupNames[key] = display
		}
		return key
	}
	displayTargets := make([]string, 0, len(sourceToDisplay))
	seenTargets := map[string]struct{}{}
	for _, source := range sortedStringKeys(sourceToDisplay) {
		display := sourceToDisplay[source]
		if _, seen := seenTargets[display]; !seen {
			seenTargets[display] = struct{}{}
			displayTargets = append(displayTargets, display)
		}
	}
	sort.Strings(displayTargets)
	for _, display := range displayTargets {
		addGroup(display)
	}
	for _, display := range sortedStringKeys(displayToVariants) {
		addGroup(display)
	}

	aliasLookup := map[string][]eventAliasCandidate{}
	addAlias := func(group, alias string, score int) {
		if group == "" {
			return
		}
		key := eventChannelKey(alias)
		if key == "" {
			return
		}
		list := aliasLookup[key]
		for index := range list {
			if list[index].group == group {
				if score > list[index].score {
					list[index].score = score
				}
				return
			}
		}
		aliasLookup[key] = append(list, eventAliasCandidate{group: group, score: score})
	}

	groupKeys := sortedStringKeys(groupNames)
	for _, group := range groupKeys {
		display := groupNames[group]
		addAlias(group, display, 300)
		if strings.HasPrefix(display, "M+ ") {
			rest := strings.TrimSpace(strings.TrimPrefix(display, "M+ "))
			addAlias(group, "Movistar "+rest, 220)
			if rest != "" {
				last := rest[len(rest)-1]
				if last < '0' || last > '9' {
					addAlias(group, "Movistar "+rest+" 1", 215)
				}
			}
		}
	}
	for _, source := range sortedStringKeys(sourceToDisplay) {
		display := sourceToDisplay[source]
		addAlias(eventChannelKey(display), source, 285)
	}
	for _, display := range sortedStringKeys(displayToVariants) {
		group := eventChannelKey(display)
		for index, variant := range displayToVariants[display] {
			if strings.TrimSpace(variant.Nombre) == "" {
				continue
			}
			score := 250 - index
			if score < 80 {
				score = 80
			}
			addAlias(group, variant.Nombre, score)
		}
	}

	sourceAliases := map[string]string{}
	for _, source := range sortedStringKeys(sourceToDisplay) {
		sourceKey := eventChannelKey(source)
		group := eventChannelKey(sourceToDisplay[source])
		if sourceKey != "" && group != "" {
			sourceAliases[sourceKey] = group
		}
	}
	for _, display := range sortedStringKeys(displayToVariants) {
		group := eventChannelKey(display)
		if group == "" {
			continue
		}
		if _, exists := sourceAliases[group]; !exists {
			sourceAliases[group] = group
		}
	}
	for group := range groupNames {
		if _, exists := sourceAliases[group]; !exists {
			sourceAliases[group] = group
		}
	}

	patterns := make([]eventPatternAlias, 0, 8)
	for _, display := range sortedStringKeys(displayToVariants) {
		group := eventChannelKey(display)
		for _, variant := range displayToVariants[display] {
			if strings.TrimSpace(variant.Nombre) != "" {
				continue
			}
			if variant.GrupoContains == "" && variant.NombreContains == "" && variant.NombreRegex == "" && variant.GrupoRegex == "" {
				continue
			}
			entry := eventPatternAlias{
				group:         group,
				catContains:   strings.ToLower(variant.GrupoContains),
				titleContains: strings.ToLower(variant.NombreContains),
			}
			if variant.NombreRegex != "" {
				if re, compileErr := regexp.Compile("(?i)" + variant.NombreRegex); compileErr == nil {
					entry.titleRegex = re
				}
			}
			if variant.GrupoRegex != "" {
				if re, compileErr := regexp.Compile("(?i)" + variant.GrupoRegex); compileErr == nil {
					entry.catRegex = re
				}
			}
			if variant.NombreRegex != "" && entry.titleRegex == nil || variant.GrupoRegex != "" && entry.catRegex == nil {
				continue
			}
			patterns = append(patterns, entry)
		}
	}
	sort.SliceStable(patterns, func(i, j int) bool {
		if patterns[i].group != patterns[j].group {
			return patterns[i].group < patterns[j].group
		}
		if patterns[i].catContains != patterns[j].catContains {
			return patterns[i].catContains < patterns[j].catContains
		}
		return patterns[i].titleContains < patterns[j].titleContains
	})

	patternSet := map[string]struct{}{}
	for key := range aliasLookup {
		tokens := strings.Fields(key)
		added := false
		for _, token := range tokens {
			if len([]rune(token)) >= 3 {
				patternSet["%"+token+"%"] = struct{}{}
				added = true
			}
		}
		if !added && key != "" {
			patternSet["%"+key+"%"] = struct{}{}
		}
	}
	for key := range sourceAliases {
		tokens := strings.Fields(key)
		added := false
		for _, token := range tokens {
			if len([]rune(token)) >= 3 {
				patternSet["%"+token+"%"] = struct{}{}
				added = true
			}
		}
		if !added && key != "" {
			patternSet["%"+key+"%"] = struct{}{}
		}
	}
	providerPatterns := sortedStringKeys(patternSet)

	return &eventChannelCatalog{
		groupNames:       groupNames,
		sourceAliases:    sourceAliases,
		aliasLookup:      aliasLookup,
		patterns:         patterns,
		providerPatterns: providerPatterns,
	}
}

func (c *eventChannelCatalog) mapSourceChannel(raw string) (sportsEventChannel, bool) {
	if c == nil {
		return sportsEventChannel{}, false
	}
	cleaned := cleanEventChannelSource(raw)
	if cleaned == "" {
		return sportsEventChannel{}, false
	}
	group, ok := c.sourceAliases[eventChannelKey(cleaned)]
	if !ok || group == "" {
		return sportsEventChannel{}, false
	}
	name := c.groupNames[group]
	if name == "" {
		name = cleaned
	}
	return sportsEventChannel{Source: cleaned, Name: name, GroupKey: group}, true
}

func (c *eventChannelCatalog) classifyProviderChannel(title, category string) (string, int, bool) {
	if c == nil {
		return "", 0, false
	}
	key := eventChannelKey(title)
	bestGroup, bestScore := "", 0
	lookup := func(aliasKey string) {
		if aliasKey == "" {
			return
		}
		for _, candidate := range c.aliasLookup[aliasKey] {
			if candidate.score > bestScore || candidate.score == bestScore && (bestGroup == "" || candidate.group < bestGroup) {
				bestGroup, bestScore = candidate.group, candidate.score
			}
		}
	}
	lookup(key)
	if bestScore == 0 {
		// Some providers prefix channels with a country code separated by a
		// space instead of "|", ":" or "-". Try the key without that prefix.
		tokens := strings.Fields(key)
		for len(tokens) > 1 {
			if _, country := eventCountryTokens[tokens[0]]; !country {
				break
			}
			tokens = tokens[1:]
			lookup(strings.Join(tokens, " "))
			if bestScore > 0 {
				break
			}
		}
	}
	if bestScore == 0 && len(c.patterns) > 0 {
		lowerTitle, lowerCategory := strings.ToLower(title), strings.ToLower(category)
		for _, pattern := range c.patterns {
			if pattern.catContains != "" && !strings.Contains(lowerCategory, pattern.catContains) {
				continue
			}
			if pattern.titleContains != "" && !strings.Contains(lowerTitle, pattern.titleContains) {
				continue
			}
			if pattern.titleRegex != nil && !pattern.titleRegex.MatchString(title) {
				continue
			}
			if pattern.catRegex != nil && !pattern.catRegex.MatchString(category) {
				continue
			}
			if bestScore == 0 || 240 > bestScore || 240 == bestScore && pattern.group < bestGroup {
				bestGroup, bestScore = pattern.group, 240
			}
		}
	}
	if bestScore == 0 || bestGroup == "" {
		return "", 0, false
	}
	return bestGroup, bestScore, true
}

type eventProviderCandidate struct {
	item         CatalogItem
	categoryName string
}

type eventProviderBest struct {
	item    CatalogItem
	score   int
	quality int
}

func providerVariantBefore(left, right eventProviderBest) bool {
	if left.score != right.score {
		return left.score > right.score
	}
	if left.quality != right.quality {
		return left.quality > right.quality
	}
	if left.item.Title != right.item.Title {
		return left.item.Title < right.item.Title
	}
	return left.item.ID < right.item.ID
}

// resolveProviderChannelVariants groups every matching provider channel by
// canonical event channel so callers can offer all qualities/feeds (including
// repeated entries with different provider IDs). The best variant is first.
func (c *eventChannelCatalog) resolveProviderChannelVariants(candidates []eventProviderCandidate) map[string][]CatalogItem {
	grouped := map[string]map[string]eventProviderBest{}
	for _, candidate := range candidates {
		group, score, ok := c.classifyProviderChannel(candidate.item.Title, candidate.categoryName)
		if !ok {
			continue
		}
		entry := eventProviderBest{item: candidate.item, score: score, quality: inferEventChannelQuality(candidate.item.Title)}
		if grouped[group] == nil {
			grouped[group] = map[string]eventProviderBest{}
		}
		current, exists := grouped[group][candidate.item.ID]
		if !exists || providerVariantBefore(entry, current) {
			grouped[group][candidate.item.ID] = entry
		}
	}
	resolved := make(map[string][]CatalogItem, len(grouped))
	for group, byID := range grouped {
		entries := make([]eventProviderBest, 0, len(byID))
		for _, entry := range byID {
			entries = append(entries, entry)
		}
		sort.Slice(entries, func(i, j int) bool { return providerVariantBefore(entries[i], entries[j]) })
		if len(entries) > eventsMaxProviderVariants {
			entries = entries[:eventsMaxProviderVariants]
		}
		items := make([]CatalogItem, len(entries))
		for index, entry := range entries {
			items[index] = entry.item
		}
		resolved[group] = items
	}
	return resolved
}

func (c *eventChannelCatalog) resolveProviderChannels(candidates []eventProviderCandidate) map[string]CatalogItem {
	variants := c.resolveProviderChannelVariants(candidates)
	resolved := make(map[string]CatalogItem, len(variants))
	for group, items := range variants {
		if len(items) > 0 {
			resolved[group] = items[0]
		}
	}
	return resolved
}

func (c *eventChannelCatalog) ufcPreferredChannels(competition, sport, teams string) []string {
	upper := strings.ToUpper(strings.Join([]string{competition, sport, teams}, " "))
	if !strings.Contains(upper, "UFC") {
		return nil
	}
	phase := "default"
	if strings.Contains(upper, "PRELIMS") {
		phase = "prelims"
	} else if strings.Contains(upper, "MAIN") {
		phase = "main"
	}
	ordered := append([]string(nil), eventUFCChannelPreferences["default"]...)
	ordered = append(ordered, eventUFCChannelPreferences[phase]...)
	seen := map[string]struct{}{}
	out := make([]string, 0, len(ordered))
	for _, name := range ordered {
		key := eventChannelKey(name)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		if _, known := c.groupNames[key]; !known {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}
