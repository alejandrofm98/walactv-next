package api

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	sourceKindXtream        = "xtream"
	sourceKindM3U           = "m3u"
	m3uValidationProbeBytes = 256 << 10
	m3uMaxLineBytes         = 64 << 10
	m3uMaxURLBytes          = 8192
	m3uMaxTitleRunes        = 300
	m3uMaxCategoryRunes     = 160
	m3uMaxSeriesRunes       = 260
)

var errM3UProbeDone = errors.New("m3u probe complete")

type m3uSourceURL struct {
	URL  string
	Base string
	Host string
}

type m3uEntry struct {
	Title  string
	Group  string
	Logo   string
	TvgID  string
	TMDBID *int64
	URL    string
}

func parseM3UTMDBID(values ...string) *int64 {
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id > 0 {
			return &id
		}
	}
	return nil
}

func m3uStructuredIDs(entry m3uEntry) (*int64, *string) {
	var imdbID *string
	if value := strings.TrimSpace(entry.TvgID); imdbPattern.MatchString(value) {
		v := value
		imdbID = &v
	}
	var tmdbID *int64
	if entry.TMDBID != nil && *entry.TMDBID > 0 {
		v := *entry.TMDBID
		tmdbID = &v
	}
	return tmdbID, imdbID
}

type m3uClassification struct {
	Kind         string
	Title        string
	SeriesTitle  string
	Season       int
	Episode      int
	CategoryName string
	Extension    string
	Year         *int
}

type m3uEpisodeMarker struct {
	Season, Episode int
	Start, End      int
}

func normalizeSourceKind(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return sourceKindXtream
	}
	if raw == sourceKindXtream || raw == sourceKindM3U {
		return raw
	}
	return ""
}

func (s *source) isM3U() bool { return s != nil && s.Kind == sourceKindM3U }

func parseM3USourceURL(raw string, extraPorts []string) (m3uSourceURL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > m3uMaxURLBytes {
		return m3uSourceURL{}, errInvalidSource
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Host == "" || u.Hostname() == "" || u.Fragment != "" || u.RawFragment != "" || strings.Contains(u.Hostname(), "%") {
		return m3uSourceURL{}, errInvalidSource
	}
	scheme := strings.ToLower(u.Scheme)
	if !providerControlPortAllowed(scheme, u.Port(), extraPorts) {
		return m3uSourceURL{}, errInvalidSource
	}
	hostname := strings.ToLower(u.Hostname())
	host := hostname
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if port != "" && !(scheme == "http" && port == "80" || scheme == "https" && port == "443") {
		host += ":" + port
	}
	u.Scheme = scheme
	u.Host = host
	canonical := u.String()
	if canonical == "" || len(canonical) > m3uMaxURLBytes {
		return m3uSourceURL{}, errInvalidSource
	}
	return m3uSourceURL{URL: canonical, Base: scheme + "://" + host, Host: hostname}, nil
}

func m3uIdentityToken(canonicalURL string) string {
	sum := sha256.Sum256([]byte(canonicalURL))
	return "m3u:" + hex.EncodeToString(sum[:])
}

func (s *privateState) sourceIdentity(kind, base, username, playlistURL string) (string, string) {
	if kind == sourceKindM3U {
		token := m3uIdentityToken(playlistURL)
		return s.identityKey(base, token), s.fingerprint(base, token)
	}
	return s.identityKey(base, username), s.fingerprint(base, username)
}

func m3uNumericID(parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write([]byte(part))
	}
	sum := h.Sum(nil)
	value := new(big.Int).SetBytes(sum[:12])
	if value.Sign() == 0 {
		return "1"
	}
	return value.String()
}

func m3uCategoryID(kind, name string) string {
	return m3uNumericID("m3u-category", kind, normalizeCatalogSearch(name))
}

func (s *privateState) validM3UStreamURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > m3uMaxURLBytes {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || !validMediaURLWithPorts(u, s.cfg.ProviderPorts) || !s.allowedHost(u.Hostname()) {
		return "", false
	}
	if ip, parseErr := netip.ParseAddr(u.Hostname()); parseErr == nil && !publicMediaIP(ip) {
		return "", false
	}
	return u.String(), true
}

func cleanM3UText(raw string, maxRunes int) string {
	raw = strings.ToValidUTF8(raw, "")
	raw = strings.Join(strings.Fields(raw), " ")
	if raw == "" || maxRunes <= 0 {
		return raw
	}
	if utf8.RuneCountInString(raw) <= maxRunes {
		return raw
	}
	runes := []rune(raw)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

func parseM3UExtInf(line string) (string, map[string]string, bool) {
	if !strings.HasPrefix(strings.ToUpper(line), "#EXTINF:") {
		return "", nil, false
	}
	rest := strings.TrimSpace(line[len("#EXTINF:"):])
	comma := -1
	inQuotes := false
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '"':
			inQuotes = !inQuotes
		case ',':
			if !inQuotes {
				comma = i
			}
		}
		if comma >= 0 {
			break
		}
	}
	head, title := rest, ""
	if comma >= 0 {
		head = rest[:comma]
		title = strings.TrimSpace(rest[comma+1:])
	}
	attrs := make(map[string]string)
	for _, match := range m3uAttributePattern.FindAllStringSubmatch(head, -1) {
		if len(match) == 3 {
			attrs[strings.ToLower(match[1])] = strings.TrimSpace(match[2])
		}
	}
	title = cleanM3UText(title, m3uMaxTitleRunes)
	if title == "" {
		title = cleanM3UText(attrs["tvg-name"], m3uMaxTitleRunes)
	}
	return title, attrs, true
}

var m3uAttributePattern = regexp.MustCompile(`(?i)([a-z0-9_-]+)="([^"]*)"`)

func readM3ULine(reader *bufio.Reader) (string, error) {
	var line strings.Builder
	for {
		fragment, isPrefix, err := reader.ReadLine()
		if len(fragment) > 0 {
			if line.Len()+len(fragment) > m3uMaxLineBytes {
				return "", errCatalogMalformed
			}
			line.Write(fragment)
		}
		if err != nil {
			if errors.Is(err, io.EOF) && line.Len() > 0 {
				return line.String(), nil
			}
			return "", err
		}
		if !isPrefix {
			return line.String(), nil
		}
	}
}

func parseM3UPlaylist(ctx context.Context, reader io.Reader, maxEntries int, visit func(m3uEntry) error) error {
	buffered := bufio.NewReaderSize(reader, 32<<10)
	headerSeen := false
	var pending *m3uEntry
	groupHint := ""
	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := readM3ULine(buffered)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !headerSeen {
			trimmed = strings.TrimPrefix(trimmed, "\ufeff")
			if !strings.HasPrefix(strings.ToUpper(trimmed), "#EXTM3U") {
				return errCatalogMalformed
			}
			headerSeen = true
			continue
		}
		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(upper, "#EXTINF:") {
			title, attrs, ok := parseM3UExtInf(trimmed)
			if !ok {
				continue
			}
			group := attrs["group-title"]
			if group == "" {
				group = groupHint
			}
			pending = &m3uEntry{Title: title, Group: cleanM3UText(group, m3uMaxCategoryRunes), Logo: attrs["tvg-logo"], TvgID: attrs["tvg-id"], TMDBID: parseM3UTMDBID(attrs["tmdb_id"], attrs["tmdb"])}
			continue
		}
		if strings.HasPrefix(upper, "#EXTGRP:") {
			group := cleanM3UText(strings.TrimSpace(trimmed[len("#EXTGRP:"):]), m3uMaxCategoryRunes)
			if pending != nil {
				pending.Group = group
			} else {
				groupHint = group
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if pending == nil || pending.Title == "" {
			continue
		}
		entry := *pending
		entry.URL = trimmed
		pending = nil
		groupHint = ""
		count++
		if count > maxEntries {
			return errTooLarge
		}
		if err := visit(entry); err != nil {
			return err
		}
	}
	if !headerSeen {
		return errCatalogMalformed
	}
	return nil
}

func (s *privateState) validateM3UPlaylist(ctx context.Context, parsed m3uSourceURL) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.URL, nil)
	if err != nil {
		return errCatalogMalformed
	}
	client := s.control
	if client == nil {
		client = s.newControlClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errCatalogNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errCatalogHTTP
	}
	limited := &io.LimitedReader{R: resp.Body, N: m3uValidationProbeBytes}
	found := false
	err = parseM3UPlaylist(ctx, limited, maxCatalogItems, func(entry m3uEntry) error {
		if _, ok := s.validM3UStreamURL(entry.URL); ok {
			found = true
			return errM3UProbeDone
		}
		return nil
	})
	if errors.Is(err, errM3UProbeDone) && found {
		return nil
	}
	if err != nil {
		return err
	}
	if !found {
		return errCatalogMalformed
	}
	return nil
}

func (s *privateState) fetchM3UPlaylist(ctx context.Context, src *source, visit func(m3uEntry) error) error {
	if src == nil || src.PlaylistURL == "" {
		return errSourceRemoved
	}
	requestCtx, cancel := bindSourceWorkContext(ctx, src.workContext)
	defer cancel()
	requestCtx, timeoutCancel := context.WithTimeout(requestCtx, catalogRequestTimeout)
	defer timeoutCancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, src.PlaylistURL, nil)
	if err != nil {
		return errCatalogMalformed
	}
	client := s.providerCatalog
	if client == nil {
		client = s.control
	}
	resp, err := client.Do(req)
	if err != nil {
		if requestCtx.Err() != nil {
			return requestCtx.Err()
		}
		return errCatalogNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errCatalogHTTP
	}
	limited := &io.LimitedReader{R: resp.Body, N: maxCatalogResponse + 1}
	err = parseM3UPlaylist(requestCtx, limited, maxCatalogItems, visit)
	if err != nil {
		if limited.N == 0 && errors.Is(err, errCatalogMalformed) {
			return errTooLarge
		}
		return err
	}
	if limited.N == 0 {
		return errTooLarge
	}
	return nil
}

var m3uEpisodePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bS\s*(\d{1,2})[\s._-]*E\s*(\d{1,4})\b`),
	regexp.MustCompile(`(?i)\b(?:temporada|temp|t)\s*(\d{1,2})\s*[\s._-]*(?:cap[ií]tulo|capitulo|cap|episodio|ep|e)\s*(\d{1,4})\b`),
	regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,4})\b`),
}

func findM3UEpisode(title string) (m3uEpisodeMarker, bool) {
	for _, pattern := range m3uEpisodePatterns {
		match := pattern.FindStringSubmatchIndex(title)
		if len(match) < 6 {
			continue
		}
		season, seasonErr := strconv.Atoi(title[match[2]:match[3]])
		episode, episodeErr := strconv.Atoi(title[match[4]:match[5]])
		if seasonErr != nil || episodeErr != nil || season < 0 || season > 99 || episode < 0 || episode > 9999 {
			continue
		}
		return m3uEpisodeMarker{Season: season, Episode: episode, Start: match[0], End: match[1]}, true
	}
	return m3uEpisodeMarker{}, false
}

func cleanM3USeriesTitle(raw string) string {
	title := strings.TrimSpace(raw)
	title = strings.Trim(title, " -_|:.,/\\")
	for i := 0; i < 2; i++ {
		next := strings.TrimSpace(catalogProviderPrefix.ReplaceAllString(title, ""))
		if next == title || next == "" {
			break
		}
		title = next
	}
	title = strings.TrimSpace(qualityTag.ReplaceAllString(title, " "))
	title = strings.TrimSpace(mediaExtension.ReplaceAllString(title, " "))
	title = cleanM3UText(title, m3uMaxSeriesRunes)
	return strings.Trim(title, " -_|:.,/\\")
}

func m3uURLPathExtension(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return validatedExtension(path.Ext(u.Path))
}

func extractM3UYear(title string) *int {
	loc := m3uYearPattern.FindAllStringSubmatch(title, -1)
	if len(loc) == 0 {
		return nil
	}
	value, err := strconv.Atoi(loc[len(loc)-1][1])
	if err != nil || value < 1888 || value > time.Now().Year()+2 {
		return nil
	}
	return &value
}

func isM3ULiveGroup(group string) bool {
	normalized := " " + normalizeCatalogSearch(group) + " "
	for _, marker := range []string{" live ", " directo ", " en vivo ", " canales ", " channel ", " channels ", " iptv ", " deportes ", " sports ", " noticias ", " news ", " 24 7 "} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func isM3UMovieGroup(group string) bool {
	normalized := " " + normalizeCatalogSearch(group) + " "
	for _, marker := range []string{" movie ", " movies ", " pelicula ", " peliculas ", " film ", " films ", " vod ", " cinema ", " cine "} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func titleHasM3UMovieMarker(title string) bool {
	return m3uYearPattern.MatchString(title) || qualityTag.MatchString(title)
}

var m3uYearPattern = regexp.MustCompile(`(?i)[\(\[]\s*((?:18|19|20|21)\d{2})\s*[\)\]]`)

func classifyM3UEntry(entry m3uEntry) (m3uClassification, bool) {
	title := cleanM3UText(entry.Title, m3uMaxTitleRunes)
	if title == "" {
		return m3uClassification{}, false
	}
	group := cleanM3UText(entry.Group, m3uMaxCategoryRunes)
	if group == "" {
		group = "General"
	}
	ext := m3uURLPathExtension(entry.URL)
	year := extractM3UYear(title)
	if marker, ok := findM3UEpisode(title); ok {
		seriesRaw := title[:marker.Start] + " " + title[marker.End:]
		seriesTitle := cleanM3USeriesTitle(seriesRaw)
		if seriesTitle == "" {
			seriesTitle = cleanM3USeriesTitle(title)
		}
		if seriesTitle == "" {
			return m3uClassification{}, false
		}
		if ext == "" {
			ext = "mp4"
		}
		return m3uClassification{
			Kind:         "series",
			Title:        title,
			SeriesTitle:  seriesTitle,
			Season:       marker.Season,
			Episode:      marker.Episode,
			CategoryName: group,
			Extension:    ext,
			Year:         year,
		}, true
	}
	kind := "live"
	switch {
	case isM3ULiveGroup(group) && !isM3UMovieGroup(group):
		kind = "live"
	case isM3UMovieGroup(group):
		kind = "movie"
	case ext == "mp4" || ext == "mkv" || ext == "avi":
		kind = "movie"
	case titleHasM3UMovieMarker(title):
		kind = "movie"
	}
	if kind == "movie" {
		if ext == "" {
			ext = "mp4"
		}
	} else if ext == "" {
		ext = "m3u8"
	}
	return m3uClassification{Kind: kind, Title: title, CategoryName: group, Extension: ext, Year: year}, true
}

func encryptCatalogStream(key []byte, userID, sourceID, kind, itemID, raw string) ([]byte, error) {
	if len(key) != 32 || len(raw) == 0 || len(raw) > m3uMaxURLBytes || userID == "" || sourceID == "" || itemID == "" {
		return nil, errSourceStore
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errSourceStore
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errSourceStore
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, errSourceStore
	}
	aad := []byte("walactv:stream:v1\x00" + userID + "\x00" + sourceID + "\x00" + kind + "\x00" + itemID)
	return append(nonce, aead.Seal(nil, nonce, []byte(raw), aad)...), nil
}

func decryptCatalogStream(key []byte, userID, sourceID, kind, itemID string, sealed []byte) (string, error) {
	if len(key) != 32 || userID == "" || sourceID == "" || itemID == "" {
		return "", errSourceStore
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", errSourceStore
	}
	aead, err := cipher.NewGCM(block)
	if err != nil || len(sealed) < aead.NonceSize()+aead.Overhead() {
		return "", errSourceStore
	}
	aad := []byte("walactv:stream:v1\x00" + userID + "\x00" + sourceID + "\x00" + kind + "\x00" + itemID)
	plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], aad)
	if err != nil || len(plain) == 0 || len(plain) > m3uMaxURLBytes {
		return "", errSourceStore
	}
	return string(plain), nil
}
