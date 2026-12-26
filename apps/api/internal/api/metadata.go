package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const metadataLanguage = "es-ES"
const metadataCacheFreshDuration = 7 * 24 * time.Hour
const metadataCacheStaleLimit = 30 * 24 * time.Hour
const negativeResolutionTTL = 7 * 24 * time.Hour
const canonicalIdentityTTL = 365 * 24 * time.Hour
const tmdbMaxConcurrent = 20

type metadataDetails struct {
	record          metadataRecord
	imdbID          *string
	canonicalYear   *int
	externalChecked bool
}

type metadataCachedRecord struct {
	record            metadataRecord
	stale             bool
	found             bool
	imdbID            *string
	canonicalYear     *int
	externalCheckedAt *time.Time
	fetchedAt         time.Time
}

type metadataPerson struct {
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Job       string `json:"job,omitempty"`
}

type metadataGenre struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type metadataSimilar struct {
	TMDBID    int64  `json:"tmdbId"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Year      int    `json:"year,omitempty"`
	PosterURL string `json:"posterUrl,omitempty"`
}

type metadataNextEpisode struct {
	Season  int    `json:"season"`
	Episode int    `json:"episode"`
	Name    string `json:"name,omitempty"`
	AirDate string `json:"airDate,omitempty"`
}

type metadataRecord struct {
	ID           int64                `json:"id"`
	Kind         string               `json:"kind"`
	Title        string               `json:"title,omitempty"`
	Original     string               `json:"originalTitle,omitempty"`
	Overview     string               `json:"overview,omitempty"`
	ReleaseDate  string               `json:"releaseDate,omitempty"`
	Year         int                  `json:"year,omitempty"`
	Genres       []metadataGenre      `json:"genres,omitempty"`
	Runtime      int                  `json:"runtime,omitempty"`
	Rating       *float64             `json:"rating,omitempty"`
	RatingSource string               `json:"ratingSource,omitempty"`
	PosterURL    string               `json:"posterUrl,omitempty"`
	BackdropURL  string               `json:"backdropUrl,omitempty"`
	Credits      []metadataPerson     `json:"credits,omitempty"`
	TrailerKey   string               `json:"trailerKey,omitempty"`
	NextEpisode  *metadataNextEpisode `json:"nextEpisode,omitempty"`
	Similar      []metadataSimilar    `json:"similar,omitempty"`
}

type metadataResponse struct {
	Status   string          `json:"status"`
	Language string          `json:"language,omitempty"`
	Source   string          `json:"source,omitempty"`
	Metadata *metadataRecord `json:"metadata,omitempty"`
	Season   *metadataSeason `json:"season,omitempty"`
}

type metadataSeason struct {
	Number   int               `json:"number"`
	Name     string            `json:"name,omitempty"`
	Overview string            `json:"overview,omitempty"`
	Episodes []metadataEpisode `json:"episodes"`
}
type metadataEpisode struct {
	Number   int      `json:"number"`
	Name     string   `json:"name,omitempty"`
	Overview string   `json:"overview,omitempty"`
	StillURL string   `json:"stillUrl,omitempty"`
	AirDate  string   `json:"airDate,omitempty"`
	Runtime  int      `json:"runtime,omitempty"`
	Rating   *float64 `json:"rating,omitempty"`
}

type metadataService struct {
	cfg              Config
	client           *http.Client
	mu               sync.Mutex
	flights          map[string]chan struct{}
	coldCalls        map[string]*metadataCall
	canonicalCalls   map[string]*metadataCall
	active           chan struct{}
	queued           chan struct{}
	perUser          map[string][]time.Time
	tmdbSlots        chan struct{}
	tmdbRateMu       sync.Mutex
	tmdbNext         time.Time
	cooldownMu       sync.Mutex
	cooldownLoadMu   sync.Mutex
	cooldownScopes   map[string]time.Time
	cooldownLoadedAt time.Time
	externalCooldown map[string]time.Time
	identityResolved func(context.Context, metadataIdentity)
	externalVerify   func(context.Context, metadataIdentity, int64, string)
	lifecycleMu      sync.Mutex
	lifecycleCtx     context.Context
	lifecycleCancel  context.CancelFunc
	lifecycleWG      sync.WaitGroup
	closed           bool
}

type metadataCall struct {
	done    chan struct{}
	result  metadataResponse
	public  metadataPublicData
	waiters int
}

// metadataPublicData contains only provider/cache values. It must never carry
// an IPTV identity, request status, user ID, or per-caller authorization result.
type metadataPublicData struct {
	record          *metadataRecord
	season          *metadataSeason
	stale           bool
	imdbID          *string
	canonicalYear   *int
	externalChecked bool
	err             error
}

func newMetadataService(cfg Config) *metadataService {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	lifecycleCtx, lifecycleCancel := context.WithCancel(context.Background())
	return &metadataService{cfg: cfg, client: client, flights: map[string]chan struct{}{}, coldCalls: map[string]*metadataCall{}, canonicalCalls: map[string]*metadataCall{}, active: make(chan struct{}, 12), queued: make(chan struct{}, 64), perUser: map[string][]time.Time{}, tmdbSlots: make(chan struct{}, tmdbMaxConcurrent), cooldownScopes: map[string]time.Time{}, externalCooldown: map[string]time.Time{}, lifecycleCtx: lifecycleCtx, lifecycleCancel: lifecycleCancel}
}

// startWork tracks bounded metadata background work (canonical loads, cache
// refreshes and external-id verification) under the service lifecycle. Shutdown
// rejects new work, cancels in-flight contexts and waits boundedly.
func (m *metadataService) startWork(timeout time.Duration, fn func(context.Context)) bool {
	m.lifecycleMu.Lock()
	if m.closed {
		m.lifecycleMu.Unlock()
		return false
	}
	if m.lifecycleCtx == nil {
		m.lifecycleCtx, m.lifecycleCancel = context.WithCancel(context.Background())
	}
	m.lifecycleWG.Add(1)
	base := m.lifecycleCtx
	m.lifecycleMu.Unlock()
	go func() {
		defer m.lifecycleWG.Done()
		ctx, cancel := context.WithTimeout(base, timeout)
		defer cancel()
		fn(ctx)
	}()
	return true
}

func (m *metadataService) close() {
	m.lifecycleMu.Lock()
	m.closed = true
	cancel := m.lifecycleCancel
	m.lifecycleMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *metadataService) wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.lifecycleWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *metadataService) shutdown(ctx context.Context) error {
	m.close()
	return m.wait(ctx)
}

// acquireTMDBRequest is shared by every TMDB route in this API process. The
// one-request spacing caps aggregate traffic at 35 starts/second, while the
// semaphore bounds in-flight network calls at tmdbMaxConcurrent.
func (m *metadataService) acquireTMDBRequest(ctx context.Context) (func(), error) {
	select {
	case m.tmdbSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	m.tmdbRateMu.Lock()
	now := time.Now()
	wait := time.Until(m.tmdbNext)
	if wait < 0 {
		wait = 0
	}
	start := now.Add(wait)
	m.tmdbNext = start.Add(time.Second / 35)
	m.tmdbRateMu.Unlock()
	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			if !t.Stop() {
				<-t.C
			}
			<-m.tmdbSlots
			return nil, ctx.Err()
		case <-t.C:
		}
	}
	return func() { <-m.tmdbSlots }, nil
}

var yearTail = regexp.MustCompile(`\s*\(?((?:18|19|20|21)\d{2})\)?\s*$`)
var languagePrefix = regexp.MustCompile(`(?i)^\s*(?:ES|EN|LAT)\s*-\s*`)
var metadataProviderPrefix = regexp.MustCompile(`^\s*[A-Z0-9][A-Z0-9+./_-]{0,23}\s+-\s+`)
var metadataLeadingQuality = regexp.MustCompile(`(?i)^(?:4k|8k|2160p|1080p|720p|480p|fhd|uhd|hd|sd)[\s._-]+`)
var metadataRegionTail = regexp.MustCompile(`\s*\(([A-Z]{2,3})\)\s*$`)
var seasonSuffix = regexp.MustCompile(`(?i)(?:\s+|[-_])(?:T|S)\s*0*\d+\s*$`)
var episodeTagTail = regexp.MustCompile(`(?i)[\s._·-]+(?:S|T)\s*0*\d+\s*E\s*0*\d+.*$`)
var qualityTag = regexp.MustCompile(`(?i)\b(4k|2160p|1080p|720p|480p|hdtv|web[- ]?dl|blu[- ]?ray|brrip|dvdrip|hdrip|x264|x265|hevc|aac|latino|castellano|español|espanol|dual audio|subtitulado)\b`)
var mediaExtension = regexp.MustCompile(`(?i)\.(mkv|mp4|avi|mov|m4v|wmv|ts|mpeg|mpg)$`)
var leadingReleaseTag = regexp.MustCompile(`^\s*(?:\[[^\]]{1,40}\]\s*)+`)
var titleSeparators = regexp.MustCompile(`[._]+`)
var identityYearToken = regexp.MustCompile(`(?i)(?:18|19|20|21)\d{2}`)
var imdbPattern = regexp.MustCompile(`^tt[0-9]{7,10}$`)

// stripMetadataLeadingTags removes provider/platform markers such as
// "ES - ", "4K-FR-HDR - ", "AR-ANM-S - " and leading bracketed tags. The
// markers describe a concrete catalog version, not the work title.
func stripMetadataLeadingTags(v string) string {
	for i := 0; i < 4; i++ {
		before := v
		v = leadingReleaseTag.ReplaceAllString(v, " ")
		if loc := metadataProviderPrefix.FindStringIndex(v); len(loc) == 2 {
			v = v[loc[1]:]
		} else if loc := languagePrefix.FindStringIndex(v); len(loc) == 2 {
			v = v[loc[1]:]
		}
		v = strings.TrimSpace(v)
		if remainder := metadataLeadingQuality.ReplaceAllString(v, ""); remainder != "" && remainder != v {
			v = strings.TrimSpace(remainder)
		}
		if v == before {
			break
		}
	}
	return v
}

// metadataRegionCode accepts the uppercase country/region marker providers
// append after a title or year ("(US)", "(JP)", "(GB)"). Quality markers are
// not treated as regions.
func metadataRegionCode(code string) bool {
	switch code {
	case "SUB", "CAM", "HDR", "SDR", "DVD", "WEB", "UNC", "REM", "TVS", "ISO", "RAR", "ZIP", "MKV", "MP4", "AVI":
		return false
	default:
		return len(code) >= 2 && len(code) <= 3
	}
}

func stripMetadataRegionTail(v string) string {
	for i := 0; i < 3; i++ {
		match := metadataRegionTail.FindStringSubmatchIndex(v)
		if len(match) != 4 || !metadataRegionCode(v[match[2]:match[3]]) {
			break
		}
		trimmed := strings.TrimSpace(v[:match[0]])
		if trimmed == "" {
			break
		}
		v = trimmed
	}
	return v
}

func normalizeMetadataTitle(v string) string {
	v = mediaExtension.ReplaceAllString(v, " ")
	v = stripMetadataLeadingTags(v)
	v = episodeTagTail.ReplaceAllString(v, " ")
	v = seasonSuffix.ReplaceAllString(v, " ")
	v = qualityTag.ReplaceAllString(v, " ")
	v = stripMetadataRegionTail(v)
	if match := yearTail.FindStringSubmatchIndex(v); len(match) == 4 && strings.TrimSpace(v[:match[0]]) != "" {
		if year, err := strconv.Atoi(v[match[2]:match[3]]); err == nil && validMetadataYear(year) {
			v = v[:match[0]]
		}
	}
	v = stripMetadataRegionTail(v)
	v = titleSeparators.ReplaceAllString(v, " ")
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(v))), " ")
}

func extractMetadataYear(raw string) *int {
	clean := mediaExtension.ReplaceAllString(raw, " ")
	clean = stripMetadataLeadingTags(clean)
	clean = episodeTagTail.ReplaceAllString(clean, " ")
	clean = seasonSuffix.ReplaceAllString(clean, " ")
	clean = qualityTag.ReplaceAllString(clean, " ")
	clean = stripMetadataRegionTail(clean)
	loc := yearTail.FindStringSubmatchIndex(clean)
	if len(loc) != 4 || strings.TrimSpace(clean[:loc[0]]) == "" {
		return nil
	}
	year, err := strconv.Atoi(clean[loc[2]:loc[3]])
	if err != nil || !validMetadataYear(year) {
		return nil
	}
	return &year
}

func validMetadataYear(year int) bool { return year >= 1888 && year <= time.Now().Year()+2 }

func providerVODIdentity(row map[string]any, title string) (*int, *int64, *string) {
	info, _ := row["info"].(map[string]any)
	field := func(names ...string) string {
		for _, name := range names {
			if v := strings.TrimSpace(toString(row[name])); v != "" {
				return v
			}
			if info != nil {
				if v := strings.TrimSpace(toString(info[name])); v != "" {
					return v
				}
			}
		}
		return ""
	}
	yearText := field("year", "release_year", "release_date", "releaseDate", "releasedate", "first_air_date", "firstAirDate")
	if len(yearText) >= 4 {
		if _, err := strconv.Atoi(yearText[:4]); err == nil {
			yearText = yearText[:4]
		}
	}
	if yearText == "" {
		if parsed := extractMetadataYear(title); parsed != nil {
			yearText = strconv.Itoa(*parsed)
		}
	}
	var year *int
	if n, err := strconv.Atoi(yearText); err == nil && n >= 1888 && n <= time.Now().Year()+2 {
		year = &n
	}
	var tmdbID *int64
	if n, err := strconv.ParseInt(field("tmdb_id", "tmdb"), 10, 64); err == nil && n > 0 {
		tmdbID = &n
	}
	var imdbID *string
	if v := field("imdb_id", "imdb"); imdbPattern.MatchString(v) {
		imdbID = &v
	}
	return year, tmdbID, imdbID
}

type metadataIdentity struct {
	userID, sourceID, kind, itemID, title, fingerprint string
	language                                           string
	sessionHash                                        []byte
	searchKey                                          string
	queryComplete                                      *bool
	year                                               *int
	tmdbID                                             *int64
	imdbID                                             *string
}

func (a *API) getOnDemandMetadata(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	identity, ok, err := a.metadataIdentityFromRequest(w, r, kind)
	if err != nil || !ok {
		return
	}
	result := a.metadata.get(r.Context(), identity)
	writeJSON(w, http.StatusOK, result)
}

func (a *API) getOnDemandRecommendationMetadata(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	identity, ok, err := a.metadataIdentityFromRequest(w, r, kind)
	if err != nil || !ok {
		return
	}
	language, err := a.accountLanguage(r.Context(), identity.userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "ACCOUNT_PREFERENCES_UNAVAILABLE", "No se pudo cargar el idioma de la cuenta.")
		return
	}
	identity.language = language
	writeJSON(w, http.StatusOK, a.metadata.get(r.Context(), identity))
}

func metadataLanguageFor(language string) string {
	if supportedAccountLanguage(language) {
		return language
	}
	return metadataLanguage
}

func requestedMetadataLanguage(language []string) string {
	if len(language) > 0 {
		return metadataLanguageFor(language[0])
	}
	return metadataLanguage
}

func (a *API) metadataIdentityFromRequest(w http.ResponseWriter, r *http.Request, kind string) (metadataIdentity, bool, error) {
	src, ok := a.catalogSource(w, r)
	if !ok {
		return metadataIdentity{}, false, errors.New("not_found")
	}
	id := r.PathValue("itemId")
	if !numericID(id) || (kind != "movie" && kind != "series") {
		writeError(w, 404, "NOT_FOUND", "No se encontró el elemento.")
		return metadataIdentity{}, false, errors.New("not_found")
	}
	var v metadataIdentity
	var year *int
	var tmdbID *int64
	var imdbID *string
	err := a.cfg.DB.QueryRow(r.Context(), `SELECT e.title,e.release_year,e.tmdb_id,e.imdb_id FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$1 AND e.kind=$2 AND e.id=$3`, src.ID, kind, id).Scan(&v.title, &year, &tmdbID, &imdbID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "NOT_FOUND", "No se encontró el elemento.")
		return metadataIdentity{}, false, errors.New("not_found")
	}
	if err != nil {
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el elemento del catálogo.")
		return metadataIdentity{}, false, err
	}
	v.userID = requestSession(r).User.ID
	v.language = metadataLanguage
	v.sessionHash = hashToken(requestSession(r).Token)
	v.sourceID = src.ID
	v.kind = kind
	v.itemID = id
	v.year = year
	v.tmdbID = tmdbID
	v.imdbID = imdbID
	v.fingerprint = metadataFingerprint(v.title, year, tmdbID, imdbID)
	return v, true, nil
}

func metadataFingerprint(title string, year *int, tmdbID *int64, imdbID *string) string {
	// Hash values, never pointer formatting: pointer addresses vary across requests
	// and would prevent persisted decisions from matching the same catalog item.
	yearValue, tmdbValue, imdbValue := "", "", ""
	if year != nil {
		yearValue = strconv.Itoa(*year)
	}
	if tmdbID != nil {
		tmdbValue = strconv.FormatInt(*tmdbID, 10)
	}
	if imdbID != nil {
		imdbValue = *imdbID
	}
	// Fingerprints represent the raw catalog identity. Search normalization may
	// remove a trailing year or IPTV tags, but that must never collapse remakes.
	rawTitle := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(title))), " ")
	sum := sha256.Sum256([]byte(strings.Join([]string{rawTitle, yearValue, tmdbValue, imdbValue}, "\x00")))
	return hex.EncodeToString(sum[:])
}

func metadataSearchKey(title string, year *int) string {
	title = normalizeMetadataTitle(title)
	if title == "" {
		return ""
	}
	yearValue := ""
	if year != nil {
		yearValue = strconv.Itoa(*year)
	}
	key := strings.Join([]string{title, yearValue}, "\x00")
	sum := sha256.Sum256([]byte(key))
	return "v2:" + hex.EncodeToString(sum[:])
}

func metadataRecordMatches(record metadataRecord, identity metadataIdentity) bool {
	want := normalizeMetadataTitle(identity.title)
	if want == "" || (normalizeMetadataTitle(record.Title) != want && normalizeMetadataTitle(record.Original) != want) {
		return false
	}
	return identity.year == nil || record.Year == *identity.year
}

// metadataNormalizationKey identifies the catalog-title normalization result
// (normalized title plus effective search year). Persisted resolutions keep
// this value in search_key so a normalization improvement can invalidate old
// unresolved/ambiguous decisions without retrying valid cached results. Direct
// provider-ID rows use a separate prefix so their negative decisions cannot
// poison exact title-query reuse for catalog rows without provider IDs.
func metadataNormalizationKey(title string, year *int) string {
	return metadataNormalizationKeyFor(title, year, false)
}

func metadataNormalizationKeyFor(title string, year *int, directIDs bool) string {
	clean, searchYear, conflict := prepareIdentitySearch(title, year)
	if conflict || clean == "" {
		return ""
	}
	key := metadataSearchKey(clean, searchYear)
	if directIDs {
		return "v2d:" + strings.TrimPrefix(key, "v2:")
	}
	return key
}

func metadataResolutionKeyMatches(key string) bool {
	return strings.HasPrefix(key, "v2:") || strings.HasPrefix(key, "v2d:")
}

func (a *API) getOnDemandSeasonMetadata(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("itemId")
	season, err := strconv.Atoi(r.PathValue("season"))
	if !numericID(id) || err != nil || season < 0 || season > 99 {
		writeError(w, 404, "NOT_FOUND", "No se encontró la temporada.")
		return
	}
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	r.SetPathValue("kind", "series")
	identity, ok, e := a.metadataIdentityFromRequest(w, r, "series")
	if e != nil || !ok {
		return
	}
	// The season must exist in the active IPTV episode set before an external request is permitted.
	data, e := a.private.episodes(r.Context(), src, id)
	if e != nil {
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar los episodios.")
		return
	}
	found := false
	for _, ep := range data.episodes[id] {
		if ep.Season == season {
			found = true
			break
		}
	}
	if !found {
		writeError(w, 404, "NOT_FOUND", "No se encontró la temporada.")
		return
	}
	writeJSON(w, 200, a.metadata.getSeason(r.Context(), identity, season))
}

func (m *metadataService) get(ctx context.Context, v metadataIdentity) metadataResponse {
	language := metadataLanguageFor(v.language)
	key := fmt.Sprintf("%s/%s/%s/%s/%s/%s", v.userID, v.sourceID, v.kind, v.itemID, v.fingerprint, language)
	m.mu.Lock()
	if call := m.coldCalls[key]; call != nil {
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return metadataResponse{Status: "unavailable"}
		case <-call.done:
			return call.result
		}
	}
	call := &metadataCall{done: make(chan struct{})}
	m.coldCalls[key] = call
	m.mu.Unlock()
	call.result = m.loadMetadata(ctx, v)
	m.mu.Lock()
	delete(m.coldCalls, key)
	close(call.done)
	m.mu.Unlock()
	return call.result
}

// canonicalFlight joins provider/cache loads by public canonical key. The loader
// runs with its own bounded background context; callers can cancel independently.
func (m *metadataService) canonicalFlight(ctx context.Context, key string, load func(context.Context) metadataPublicData) metadataPublicData {
	m.mu.Lock()
	if call := m.canonicalCalls[key]; call != nil {
		call.waiters++
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return metadataPublicData{err: ctx.Err()}
		case <-call.done:
			return call.public
		}
	}
	call := &metadataCall{done: make(chan struct{})}
	m.canonicalCalls[key] = call
	m.mu.Unlock()

	if !m.startWork(5*time.Second, func(loadCtx context.Context) {
		call.public = load(loadCtx)
		m.mu.Lock()
		delete(m.canonicalCalls, key)
		close(call.done)
		m.mu.Unlock()
	}) {
		m.mu.Lock()
		delete(m.canonicalCalls, key)
		call.public = metadataPublicData{err: context.Canceled}
		close(call.done)
		m.mu.Unlock()
	}
	select {
	case <-ctx.Done():
		return metadataPublicData{err: ctx.Err()}
	case <-call.done:
		return call.public
	}
}

func (m *metadataService) loadMetadata(ctx context.Context, v metadataIdentity) metadataResponse {
	language := metadataLanguageFor(v.language)
	if m.cfg.DB == nil {
		return metadataResponse{Status: "disabled"}
	}
	if !m.currentItem(ctx, v) {
		return metadataResponse{Status: "unavailable"}
	}
	state, canonical, known, externalIDsChecked := m.readResolution(ctx, v)
	if known && state != "resolved" {
		return metadataResponse{Status: state}
	}
	if known && state == "resolved" {
		cached := m.readRecordFull(ctx, v.kind, canonical, language)
		if cached.found {
			if metadataRecordMatches(cached.record, v) && m.currentItem(ctx, v) {
				if !externalIDsChecked && cached.externalCheckedFresh(time.Now()) {
					m.saveResolutionDetails(ctx, v, "resolved", &canonical, cached.imdbID, cached.canonicalYear, true)
					externalIDsChecked = true
				}
				if !externalIDsChecked && strings.TrimSpace(m.cfg.TMDBToken) != "" {
					m.scheduleExternalIdentity(v, canonical, language)
				}
				if cached.stale {
					m.refreshAsync(v.kind, canonical, language)
				}
				status := "ready"
				if cached.stale {
					status = "stale"
				}
				return metadataResponse{Status: status, Language: language, Source: "TMDB", Metadata: &cached.record}
			}
		}
	}
	if strings.TrimSpace(m.cfg.TMDBToken) == "" {
		return metadataResponse{Status: "disabled"}
	}
	if !m.allowUser(v.userID) {
		return metadataResponse{Status: "unavailable"}
	}
	var shared *sharedIdentityResolution
	if !known && v.tmdbID == nil && v.imdbID == nil {
		searchKey := metadataNormalizationKeyFor(v.title, v.year, false)
		if strings.HasPrefix(searchKey, "v2:") {
			if decision, ok := m.readSourceResolutionBySearchKey(ctx, v, searchKey); ok {
				shared = &decision
			} else if decision, ok := m.readSharedIdentityDecision(ctx, v.kind, searchKey, v.year); ok {
				shared = &decision
			}
		}
	}
	var status string
	var err error
	if !known {
		if shared != nil {
			if shared.status != "resolved" || shared.canonicalID == nil {
				if shared.status != "resolved" && shared.status != "unresolved" && shared.status != "ambiguous" {
					return metadataResponse{Status: "unavailable"}
				}
				m.saveResolutionDetails(ctx, v, shared.status, nil, nil, nil, false)
				return metadataResponse{Status: shared.status}
			}
			canonical = *shared.canonicalID
			status = "resolved"
		} else {
			err = m.doJob(ctx, func(c context.Context) error { var e error; canonical, status, e = m.resolve(c, v); return e })
			if err != nil {
				return metadataResponse{Status: "unavailable"}
			}
			if status != "resolved" {
				m.saveResolution(ctx, v, status, nil)
				return metadataResponse{Status: status}
			}
		}
	}
	public := m.canonicalFlight(ctx, fmt.Sprintf("details/%s/%d/%s", v.kind, canonical, language), func(loadCtx context.Context) metadataPublicData {
		return m.loadCanonicalRecord(loadCtx, v.kind, canonical, language)
	})
	if public.err != nil || public.record == nil {
		if errors.Is(public.err, errProviderNotFound) && !known {
			m.saveResolution(ctx, v, "unresolved", nil)
			return metadataResponse{Status: "unresolved"}
		}
		return metadataResponse{Status: "unavailable"}
	}
	result := metadataRecordResponse(v, *public.record, public.stale, m.currentItem(ctx, v))
	if result.Status == "ready" || result.Status == "stale" {
		if public.externalChecked {
			m.saveResolutionDetails(ctx, v, "resolved", &canonical, public.imdbID, public.canonicalYear, true)
		} else if shared != nil && shared.canonicalYear != nil {
			m.saveResolutionDetails(ctx, v, "resolved", &canonical, shared.imdbID, shared.canonicalYear, true)
		} else if !externalIDsChecked {
			m.saveResolution(ctx, v, "resolved", &canonical)
			m.scheduleExternalIdentity(v, canonical, language)
		}
		if result.Status == "stale" {
			m.refreshAsync(v.kind, canonical, language)
		}
	} else if result.Status == "unresolved" && !known {
		// A localized title mismatch must not erase an already verified
		// canonical identity; keep it for subsequent requests and locales.
		m.saveResolution(ctx, v, "unresolved", nil)
	}
	return result
}

var errProviderIdentityInvalid = errors.New("provider identity invalid")
var errProviderYearMismatch = errors.New("provider year mismatch")
var errProviderResponseInvalid = errors.New("provider response invalid")
var errProviderNotFound = errors.New("provider resource not found")

const externalIdentityCooldown = 5 * time.Minute
const externalIdentityMaxKeys = 4096

// scheduleExternalIdentity schedules bounded, deduplicated external-ID
// verification without making the GET path wait for another TMDB request.
func (m *metadataService) scheduleExternalIdentity(v metadataIdentity, id int64, language string) {
	if m.cfg.DB == nil || strings.TrimSpace(m.cfg.TMDBToken) == "" || id <= 0 {
		return
	}
	language = metadataLanguageFor(language)
	key := fmt.Sprintf("external/%s/%s/%s/%s/%d/%s/%s", v.userID, v.sourceID, v.kind, v.itemID, id, v.fingerprint, language)
	now := time.Now()
	m.mu.Lock()
	if m.flights == nil {
		m.flights = make(map[string]chan struct{})
	}
	if m.externalCooldown == nil {
		m.externalCooldown = make(map[string]time.Time)
	}
	if m.flights[key] != nil {
		m.mu.Unlock()
		return
	}
	if last, ok := m.externalCooldown[key]; ok && now.Sub(last) < externalIdentityCooldown {
		m.mu.Unlock()
		return
	}
	if len(m.externalCooldown) >= externalIdentityMaxKeys {
		for k, last := range m.externalCooldown {
			if now.Sub(last) >= externalIdentityCooldown {
				delete(m.externalCooldown, k)
			}
		}
		if len(m.externalCooldown) >= externalIdentityMaxKeys {
			m.mu.Unlock()
			return
		}
	}
	m.flights[key] = make(chan struct{})
	m.mu.Unlock()
	select {
	case m.queued <- struct{}{}:
	default:
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
		return
	}
	m.mu.Lock()
	m.externalCooldown[key] = now
	m.mu.Unlock()
	started := m.startWork(10*time.Second, func(ctx context.Context) {
		defer func() {
			<-m.queued
			m.mu.Lock()
			delete(m.flights, key)
			m.mu.Unlock()
		}()
		if m.checkCooldown(ctx) {
			return
		}
		verify := m.externalVerify
		if verify == nil {
			verify = m.saveExternalIdentity
		}
		verify(ctx, v, id, language)
	})
	if !started {
		<-m.queued
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
	}
}

func (m *metadataService) externalIdentityCurrent(ctx context.Context, v metadataIdentity, id int64) error {
	if m.cfg.DB == nil {
		return errors.New("unavailable")
	}
	var current bool
	err := m.cfg.DB.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM sources src
 JOIN source_catalog_state s ON s.source_id=src.id AND s.active_generation>0
 JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation AND e.kind=$3 AND e.id=$4
 JOIN tmdb_item_resolutions r ON r.user_id=$1 AND r.source_id=$2 AND r.kind=$3 AND r.item_id=$4 AND r.fingerprint=$9 AND r.status='resolved' AND r.canonical_id=$10
 WHERE src.id=$2 AND src.user_id=$1
 AND e.title=$5 AND e.release_year IS NOT DISTINCT FROM $6 AND e.tmdb_id IS NOT DISTINCT FROM $7 AND e.imdb_id IS NOT DISTINCT FROM $8
 AND (COALESCE($11::bytea,''::bytea)=''::bytea OR EXISTS(SELECT 1 FROM sessions sess WHERE sess.user_id=$1 AND sess.token_hash=$11 AND sess.idle_expires_at>now() AND sess.absolute_expires_at>now()))
)`, v.userID, v.sourceID, v.kind, v.itemID, v.title, v.year, v.tmdbID, v.imdbID, v.fingerprint, id, v.sessionHash).Scan(&current)
	if err != nil || !current {
		return errors.New("stale identity")
	}
	return nil
}

func (m *metadataService) saveExternalIdentity(ctx context.Context, v metadataIdentity, id int64, language string) {
	path := fmt.Sprintf("/movie/%d", id)
	if v.kind == "series" {
		path = fmt.Sprintf("/tv/%d", id)
	}
	guard := func(guardCtx context.Context) error {
		return m.externalIdentityCurrent(guardCtx, v, id)
	}
	payload, err := m.tmdbGETGuarded(ctx, path, url.Values{"language": {metadataLanguageFor(language)}, "append_to_response": {"external_ids"}}, guard)
	if err != nil {
		return
	}
	got, ok := numberID(payload["id"])
	if !ok || got != id {
		return
	}
	key, yearKey := "title", "release_date"
	if v.kind == "series" {
		key, yearKey = "name", "first_air_date"
	}
	title, _ := payload[key].(string)
	originalKey := "original_title"
	if v.kind == "series" {
		originalKey = "original_name"
	}
	originalTitle, _ := payload[originalKey].(string)
	want := normalizeMetadataTitle(v.title)
	if normalizeMetadataTitle(title) != want && normalizeMetadataTitle(originalTitle) != want {
		return
	}
	year := yearFromDate(toString(payload[yearKey]))
	var yearArg any
	if year > 0 {
		yearArg = year
	}
	ids, ok := payload["external_ids"].(map[string]any)
	if !ok {
		return
	}
	imdb, _ := ids["imdb_id"].(string)
	if !imdbPattern.MatchString(imdb) {
		imdb = ""
	}
	searchKey := metadataNormalizationKeyFor(v.title, v.year, v.tmdbID != nil || v.imdbID != nil)
	var imdbValue *string
	if imdb != "" {
		value := imdb
		imdbValue = &value
	}
	var yearValue *int
	if year > 0 {
		y := year
		yearValue = &y
		yearArg = y
	}
	m.saveCanonicalIdentity(ctx, v.kind, id, imdbValue, yearValue, true)
	tag, err := m.cfg.DB.Exec(ctx, `UPDATE tmdb_item_resolutions SET imdb_id=NULLIF($6,''),canonical_year=$7,search_key=$8,external_ids_checked=true,checked_at=now(),expires_at=now()+interval '365 days' WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND item_id=$4 AND fingerprint=$5 AND canonical_id=$9 AND EXISTS(SELECT 1 FROM sources src WHERE src.id=$2 AND src.user_id=$1) AND EXISTS(SELECT 1 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$2 AND s.active_generation>0 AND e.kind=$3 AND e.id=$4 AND e.title=$10 AND e.release_year IS NOT DISTINCT FROM $11 AND e.tmdb_id IS NOT DISTINCT FROM $12 AND e.imdb_id IS NOT DISTINCT FROM $13) AND (COALESCE($14::bytea,''::bytea)=''::bytea OR EXISTS(SELECT 1 FROM sessions sess WHERE sess.user_id=$1 AND sess.token_hash=$14 AND sess.idle_expires_at>now() AND sess.absolute_expires_at>now()))`, v.userID, v.sourceID, v.kind, v.itemID, v.fingerprint, imdb, yearArg, searchKey, id, v.title, v.year, v.tmdbID, v.imdbID, v.sessionHash)
	if err == nil && tag.RowsAffected() == 1 && m.identityResolved != nil {
		m.identityResolved(ctx, v)
	}
}

func (m *metadataService) loadCanonicalRecord(ctx context.Context, kind string, id int64, requested ...string) metadataPublicData {
	language := requestedMetadataLanguage(requested)
	cached := m.readRecordFull(ctx, kind, id, language)
	if cached.found {
		public := metadataPublicData{record: &cached.record, stale: cached.stale}
		if cached.externalCheckedFresh(time.Now()) {
			public.imdbID = cached.imdbID
			public.canonicalYear = cached.canonicalYear
			public.externalChecked = true
		}
		return public
	}
	return m.fetchCanonicalRecord(ctx, kind, id, language)
}

func (m *metadataService) fetchCanonicalRecord(ctx context.Context, kind string, id int64, requested ...string) metadataPublicData {
	language := requestedMetadataLanguage(requested)
	var details metadataDetails
	if err := m.doJob(ctx, func(c context.Context) error {
		var fetchErr error
		details, fetchErr = m.fetchDetailsForLanguage(c, kind, id, language)
		return fetchErr
	}); err != nil {
		return metadataPublicData{err: err}
	}
	rec := details.record
	if rec.ID != id || rec.Kind != kind {
		return metadataPublicData{err: errors.New("invalid provider data")}
	}
	m.saveRecord(ctx, "tmdb_metadata_cache", kind, id, 0, rec, language)
	m.saveCanonicalIdentity(ctx, kind, id, details.imdbID, details.canonicalYear, details.externalChecked)
	return metadataPublicData{record: &rec, imdbID: details.imdbID, canonicalYear: details.canonicalYear, externalChecked: details.externalChecked}
}

func metadataRecordResponse(v metadataIdentity, record metadataRecord, stale, current bool) metadataResponse {
	if !current {
		return metadataResponse{Status: "unavailable"}
	}
	if !metadataRecordMatches(record, v) {
		return metadataResponse{Status: "unresolved"}
	}
	status := "ready"
	if stale {
		status = "stale"
	}
	return metadataResponse{Status: status, Language: metadataLanguageFor(v.language), Source: "TMDB", Metadata: &record}
}

func (m *metadataService) getSeason(ctx context.Context, v metadataIdentity, season int) metadataResponse {
	return m.loadSeason(ctx, v, season)
}

func (m *metadataService) loadSeason(ctx context.Context, v metadataIdentity, season int) metadataResponse {
	language := metadataLanguageFor(v.language)
	base := m.get(ctx, v)
	if base.Metadata == nil {
		return base
	}
	if cached, found := m.readCanonicalSeason(ctx, base.Metadata.ID, season, language); found {
		if !metadataRecordMatches(*base.Metadata, v) || !m.currentItem(ctx, v) {
			return metadataResponse{Status: "unavailable"}
		}
		status := "ready"
		if cached.stale {
			status = "stale"
			m.refreshSeasonAsync(base.Metadata.ID, season, language)
		}
		return metadataResponse{Status: status, Language: language, Source: "TMDB", Metadata: base.Metadata, Season: cached.season}
	}
	public := m.coldSeasonFlight(ctx, v.userID, fmt.Sprintf("season/%d/%s/%d", base.Metadata.ID, language, season), func(loadCtx context.Context) metadataPublicData {
		return m.loadCanonicalSeason(loadCtx, base.Metadata.ID, season, language)
	})
	if public.err != nil || public.season == nil {
		return metadataResponse{Status: "unavailable", Metadata: base.Metadata}
	}
	if !metadataRecordMatches(*base.Metadata, v) || !m.currentItem(ctx, v) {
		return metadataResponse{Status: "unavailable"}
	}
	status := "ready"
	if public.stale {
		status = "stale"
		m.refreshSeasonAsync(base.Metadata.ID, season, language)
	}
	return metadataResponse{Status: status, Language: language, Source: "TMDB", Metadata: base.Metadata, Season: public.season}
}

// Each request is admitted independently after its cache miss and before it can
// create or join the public canonical season flight.
func (m *metadataService) coldSeasonFlight(ctx context.Context, userID, key string, load func(context.Context) metadataPublicData) metadataPublicData {
	if !m.allowUser(userID) {
		return metadataPublicData{err: errors.New("user metadata rate limit")}
	}
	return m.canonicalFlight(ctx, key, load)
}

func (m *metadataService) loadCanonicalSeason(ctx context.Context, id int64, season int, requested ...string) metadataPublicData {
	language := requestedMetadataLanguage(requested)
	if cached, found := m.readCanonicalSeason(ctx, id, season, language); found {
		return cached
	}
	if strings.TrimSpace(m.cfg.TMDBToken) == "" {
		return metadataPublicData{err: errors.New("provider disabled")}
	}
	return m.fetchCanonicalSeason(ctx, id, season, language)
}

func (m *metadataService) readCanonicalSeason(ctx context.Context, id int64, season int, requested ...string) (metadataPublicData, bool) {
	language := requestedMetadataLanguage(requested)
	var cached metadataSeason
	var fetched time.Time
	var expires time.Time
	err := m.cfg.DB.QueryRow(ctx, `SELECT payload,fetched_at,expires_at FROM tmdb_season_cache WHERE kind='series' AND canonical_id=$1 AND language=$2 AND season_number=$3`, id, language, season).Scan(newJSON(&cached), &fetched, &expires)
	if err == nil && time.Now().Before(expires) {
		return metadataPublicData{season: &cached}, true
	}
	if err == nil && time.Since(fetched) <= 30*24*time.Hour {
		return metadataPublicData{season: &cached, stale: true}, true
	}
	return metadataPublicData{}, false
}

func (m *metadataService) fetchCanonicalSeason(ctx context.Context, id int64, season int, requested ...string) metadataPublicData {
	language := requestedMetadataLanguage(requested)
	if strings.TrimSpace(m.cfg.TMDBToken) == "" {
		return metadataPublicData{err: errors.New("provider disabled")}
	}
	var value metadataSeason
	if err := m.doJob(ctx, func(c context.Context) error {
		var e error
		value, e = m.fetchSeasonForLanguage(c, id, season, language)
		return e
	}); err != nil {
		return metadataPublicData{err: err}
	}
	encoded, _ := json.Marshal(value)
	now := time.Now().UTC()
	_, _ = m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_season_cache(kind,canonical_id,language,season_number,payload,fetched_at,expires_at) VALUES('series',$1,$2,$3,$4::jsonb,$5,$6) ON CONFLICT(kind,canonical_id,language,season_number) DO UPDATE SET payload=EXCLUDED.payload,fetched_at=EXCLUDED.fetched_at,expires_at=EXCLUDED.expires_at`, id, language, season, string(encoded), now, now.Add(7*24*time.Hour))
	return metadataPublicData{season: &value}
}

func newJSON(v any) interface{ Scan(any) error } { return jsonScanner{v: v} }

type jsonScanner struct{ v any }

func (s jsonScanner) Scan(src any) error {
	var b []byte
	switch x := src.(type) {
	case []byte:
		b = x
	case string:
		b = []byte(x)
	default:
		return fmt.Errorf("invalid JSON cache")
	}
	return json.Unmarshal(b, s.v)
}

func (c metadataCachedRecord) externalCheckedFresh(now time.Time) bool {
	if !c.found || c.externalCheckedAt == nil || c.fetchedAt.IsZero() {
		return false
	}
	if now.Sub(c.fetchedAt) > metadataCacheStaleLimit {
		return false
	}
	return now.Sub(*c.externalCheckedAt) <= canonicalIdentityTTL
}

func (m *metadataService) readRecord(ctx context.Context, kind string, id int64, requested ...string) (metadataRecord, bool, bool) {
	cached := m.readRecordFull(ctx, kind, id, requested...)
	return cached.record, cached.stale, cached.found
}

func (m *metadataService) readRecordFull(ctx context.Context, kind string, id int64, requested ...string) metadataCachedRecord {
	if m.cfg.DB == nil {
		return metadataCachedRecord{}
	}
	language := requestedMetadataLanguage(requested)
	var rec metadataRecord
	var fetched, expires time.Time
	var imdbID *string
	var canonicalYear *int
	var checkedAt *time.Time
	err := m.cfg.DB.QueryRow(ctx, `SELECT mc.payload,mc.fetched_at,mc.expires_at,ci.imdb_id,ci.canonical_year,ci.external_ids_checked_at
		FROM tmdb_metadata_cache mc
		LEFT JOIN tmdb_canonical_identities ci ON ci.kind=mc.kind AND ci.canonical_id=mc.canonical_id
		WHERE mc.kind=$1 AND mc.canonical_id=$2 AND mc.language=$3`, kind, id, language).Scan(newJSON(&rec), &fetched, &expires, &imdbID, &canonicalYear, &checkedAt)
	if err != nil {
		// Older databases/tests without migration 021 still serve the metadata
		// cache; external identity verification is simply treated as unchecked.
		err = m.cfg.DB.QueryRow(ctx, `SELECT payload,fetched_at,expires_at FROM tmdb_metadata_cache WHERE kind=$1 AND canonical_id=$2 AND language=$3`, kind, id, language).Scan(newJSON(&rec), &fetched, &expires)
		if err != nil {
			return metadataCachedRecord{}
		}
		imdbID, canonicalYear, checkedAt = nil, nil, nil
	}
	now := time.Now()
	out := metadataCachedRecord{record: rec, fetchedAt: fetched, imdbID: imdbID, canonicalYear: canonicalYear, externalCheckedAt: checkedAt}
	if now.Before(expires) {
		out.found = true
		return out
	}
	if now.Sub(fetched) <= metadataCacheStaleLimit {
		out.found = true
		out.stale = true
		return out
	}
	return metadataCachedRecord{}
}

// cachedCanonicalIdentity reuses a shared, verified TMDB identity without a
// network request when the localized record still matches the catalog entry.
func (m *metadataService) cachedCanonicalIdentity(ctx context.Context, kind string, id int64, identity metadataIdentity) (*string, *int, bool) {
	if m.cfg.DB == nil || id <= 0 {
		return nil, nil, false
	}
	cached := m.readRecordFull(ctx, kind, id, metadataLanguage)
	if !cached.found || !cached.externalCheckedFresh(time.Now()) {
		return nil, nil, false
	}
	if !metadataRecordMatches(cached.record, identity) {
		return nil, nil, false
	}
	year := cached.canonicalYear
	if year == nil && cached.record.Year > 0 {
		v := cached.record.Year
		year = &v
	}
	return cached.imdbID, year, true
}

func (m *metadataService) saveCanonicalIdentity(ctx context.Context, kind string, id int64, imdbID *string, canonicalYear *int, externalChecked bool) {
	if m.cfg.DB == nil || id <= 0 {
		return
	}
	var imdbArg any
	if imdbID != nil && imdbPattern.MatchString(strings.TrimSpace(*imdbID)) {
		imdbArg = strings.TrimSpace(*imdbID)
	}
	var yearArg any
	if canonicalYear != nil && *canonicalYear >= 1888 && *canonicalYear <= 2200 {
		yearArg = *canonicalYear
	}
	_, _ = m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_canonical_identities(kind,canonical_id,imdb_id,canonical_year,external_ids_checked_at,updated_at)
		VALUES($1,$2,$3,$4,CASE WHEN $5 THEN now() ELSE NULL END,now())
		ON CONFLICT(kind,canonical_id) DO UPDATE SET
		  imdb_id=CASE WHEN $5 THEN EXCLUDED.imdb_id ELSE COALESCE(EXCLUDED.imdb_id,tmdb_canonical_identities.imdb_id) END,
		  canonical_year=COALESCE(EXCLUDED.canonical_year,tmdb_canonical_identities.canonical_year),
		  external_ids_checked_at=CASE WHEN $5 THEN now() ELSE tmdb_canonical_identities.external_ids_checked_at END,
		  updated_at=now()`, kind, id, imdbArg, yearArg, externalChecked)
}

func (m *metadataService) readIMDbLookup(ctx context.Context, kind, imdbID string) (int64, *int, bool) {
	if m.cfg.DB == nil || !imdbPattern.MatchString(imdbID) {
		return 0, nil, false
	}
	var id int64
	var year *int
	err := m.cfg.DB.QueryRow(ctx, `SELECT canonical_id,canonical_year FROM tmdb_imdb_lookup_cache
		WHERE kind=$1 AND imdb_id=$2 AND expires_at>now()`, kind, imdbID).Scan(&id, &year)
	if err != nil || id <= 0 {
		return 0, nil, false
	}
	return id, year, true
}

func (m *metadataService) saveIMDbLookup(ctx context.Context, kind, imdbID string, canonicalID int64, canonicalYear *int) {
	if m.cfg.DB == nil || !imdbPattern.MatchString(imdbID) || canonicalID <= 0 {
		return
	}
	var yearArg any
	if canonicalYear != nil && *canonicalYear >= 1888 && *canonicalYear <= 2200 {
		yearArg = *canonicalYear
	}
	_, _ = m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_imdb_lookup_cache(kind,imdb_id,canonical_id,canonical_year,checked_at,expires_at)
		VALUES($1,$2,$3,$4,now(),now()+$5::interval)
		ON CONFLICT(kind,imdb_id) DO UPDATE SET canonical_id=EXCLUDED.canonical_id,canonical_year=EXCLUDED.canonical_year,checked_at=EXCLUDED.checked_at,expires_at=EXCLUDED.expires_at`,
		kind, imdbID, canonicalID, yearArg, fmt.Sprintf("%f seconds", canonicalIdentityTTL.Seconds()))
}

func (m *metadataService) readResolution(ctx context.Context, v metadataIdentity) (string, int64, bool, bool) {
	var fingerprint, status string
	var expires time.Time
	var canonical *int64
	var externalChecked bool
	err := m.cfg.DB.QueryRow(ctx, `SELECT fingerprint,status,canonical_id,expires_at,external_ids_checked FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND item_id=$4`, v.userID, v.sourceID, v.kind, v.itemID).Scan(&fingerprint, &status, &canonical, &expires, &externalChecked)
	if err != nil || fingerprint != v.fingerprint || !time.Now().Before(expires) {
		return "", 0, false, false
	}
	if canonical != nil {
		return status, *canonical, true, externalChecked
	}
	return status, 0, true, externalChecked
}

type sharedIdentityResolution struct {
	status        string
	canonicalID   *int64
	imdbID        *string
	canonicalYear *int
}

func (m *metadataService) readSourceResolutionBySearchKey(ctx context.Context, v metadataIdentity, searchKey string) (sharedIdentityResolution, bool) {
	var out sharedIdentityResolution
	if m.cfg.DB == nil || searchKey == "" {
		return out, false
	}
	err := m.cfg.DB.QueryRow(ctx, `SELECT status,canonical_id,imdb_id,canonical_year FROM tmdb_item_resolutions
		WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND search_key<>'' AND search_key=$4 AND expires_at>now() AND item_id<>$5
		AND ((status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL AND canonical_year IS NOT NULL AND ($6::integer IS NULL OR canonical_year=$6))
		 OR status IN ('ambiguous','unresolved'))
		ORDER BY checked_at DESC LIMIT 1`, v.userID, v.sourceID, v.kind, searchKey, v.itemID, v.year).Scan(&out.status, &out.canonicalID, &out.imdbID, &out.canonicalYear)
	if err != nil {
		return sharedIdentityResolution{}, false
	}
	return out, true
}

func (m *metadataService) readSharedIdentityDecision(ctx context.Context, kind, searchKey string, year *int) (sharedIdentityResolution, bool) {
	var out sharedIdentityResolution
	if m.cfg.DB == nil || searchKey == "" {
		return out, false
	}
	err := m.cfg.DB.QueryRow(ctx, `SELECT status,canonical_id,imdb_id,canonical_year FROM automatic_identity_cache
		WHERE kind=$1 AND search_key=$2 AND expires_at>now()
		AND (status<>'resolved' OR (canonical_id IS NOT NULL AND canonical_year IS NOT NULL AND ($3::integer IS NULL OR canonical_year=$3)))`,
		kind, searchKey, year).Scan(&out.status, &out.canonicalID, &out.imdbID, &out.canonicalYear)
	if err != nil {
		return sharedIdentityResolution{}, false
	}
	return out, true
}

func (m *metadataService) saveResolution(ctx context.Context, v metadataIdentity, status string, id *int64) {
	m.saveResolutionDetails(ctx, v, status, id, nil, nil, false)
}

func (m *metadataService) saveResolutionDetails(ctx context.Context, v metadataIdentity, status string, id *int64, imdbID *string, canonicalYear *int, externalChecked bool) {
	if m.cfg.DB == nil {
		return
	}
	ttl := negativeResolutionTTL
	if status == "resolved" {
		ttl = canonicalIdentityTTL
	}
	checked := externalChecked && status == "resolved"
	var imdbArg, yearArg any
	if checked {
		if imdbID != nil && imdbPattern.MatchString(strings.TrimSpace(*imdbID)) {
			imdbArg = strings.TrimSpace(*imdbID)
		}
		if canonicalYear != nil && *canonicalYear >= 1888 && *canonicalYear <= 2200 {
			yearArg = *canonicalYear
		}
	}
	searchKey := metadataNormalizationKeyFor(v.title, v.year, v.tmdbID != nil || v.imdbID != nil)
	_, _ = m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,external_ids_checked,search_key,imdb_id,canonical_year) SELECT $1,$2,$3,$4,$5,$6,$7,now(),now()+$8::interval,$14,$13,$15,$16 WHERE EXISTS (SELECT 1 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$2 AND s.active_generation>0 AND e.kind=$3 AND e.id=$4 AND e.title=$9 AND e.release_year IS NOT DISTINCT FROM $10 AND e.tmdb_id IS NOT DISTINCT FROM $11 AND e.imdb_id IS NOT DISTINCT FROM $12) ON CONFLICT(user_id,source_id,kind,item_id) DO UPDATE SET fingerprint=EXCLUDED.fingerprint,status=EXCLUDED.status,canonical_id=EXCLUDED.canonical_id,checked_at=EXCLUDED.checked_at,expires_at=EXCLUDED.expires_at,external_ids_checked=EXCLUDED.external_ids_checked,search_key=EXCLUDED.search_key,imdb_id=EXCLUDED.imdb_id,canonical_year=EXCLUDED.canonical_year`, v.userID, v.sourceID, v.kind, v.itemID, v.fingerprint, status, id, fmt.Sprintf("%f seconds", ttl.Seconds()), v.title, v.year, v.tmdbID, v.imdbID, searchKey, checked, imdbArg, yearArg)
}

func (m *metadataService) currentItem(ctx context.Context, v metadataIdentity) bool {
	var exists bool
	err := m.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$1 AND e.kind=$2 AND e.id=$3 AND e.title=$4 AND e.release_year IS NOT DISTINCT FROM $5 AND e.tmdb_id IS NOT DISTINCT FROM $6 AND e.imdb_id IS NOT DISTINCT FROM $7)`, v.sourceID, v.kind, v.itemID, v.title, v.year, v.tmdbID, v.imdbID).Scan(&exists)
	return err == nil && exists
}

func (m *metadataService) saveRecord(ctx context.Context, table, kind string, id int64, season int, rec any, requested ...string) {
	if m.cfg.DB == nil {
		return
	}
	language := requestedMetadataLanguage(requested)
	payload, _ := json.Marshal(rec)
	now := time.Now().UTC()
	_, _ = m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_metadata_cache(kind,canonical_id,language,payload,fetched_at,expires_at) VALUES($1,$2,$3,$4::jsonb,$5,$6) ON CONFLICT(kind,canonical_id,language) DO UPDATE SET payload=EXCLUDED.payload,fetched_at=EXCLUDED.fetched_at,expires_at=EXCLUDED.expires_at`, kind, id, language, string(payload), now, now.Add(metadataCacheFreshDuration))
}

func (m *metadataService) doJob(ctx context.Context, job func(context.Context) error) error {
	select {
	case m.queued <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-m.queued }()
	select {
	case m.active <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-m.active }()
	jobCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return job(jobCtx)
}

func (m *metadataService) allowUser(userID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	times := m.perUser[userID][:0]
	for _, at := range m.perUser[userID] {
		if now.Sub(at) < time.Minute {
			times = append(times, at)
		}
	}
	if len(times) >= 10 {
		m.perUser[userID] = times
		return false
	}
	m.perUser[userID] = append(times, now)
	return true
}

func (m *metadataService) scheduleCanonicalArtwork(kind string, id int64) {
	if m == nil || m.cfg.DB == nil || strings.TrimSpace(m.cfg.TMDBToken) == "" || id <= 0 || (kind != "movie" && kind != "series") {
		return
	}
	key := fmt.Sprintf("artwork/%s/%d/%s", kind, id, metadataLanguage)
	m.mu.Lock()
	if m.flights == nil {
		m.flights = make(map[string]chan struct{})
	}
	if m.flights[key] != nil {
		m.mu.Unlock()
		return
	}
	m.flights[key] = make(chan struct{})
	m.mu.Unlock()
	select {
	case m.queued <- struct{}{}:
	default:
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
		return
	}
	started := m.startWork(5*time.Second, func(ctx context.Context) {
		defer func() {
			<-m.queued
			m.mu.Lock()
			delete(m.flights, key)
			m.mu.Unlock()
		}()
		if m.checkCooldown(ctx) {
			return
		}
		_ = m.canonicalFlight(ctx, fmt.Sprintf("details/%s/%d/%s", kind, id, metadataLanguage), func(loadCtx context.Context) metadataPublicData {
			return m.loadCanonicalRecord(loadCtx, kind, id, metadataLanguage)
		})
	})
	if !started {
		<-m.queued
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
	}
}

func (m *metadataService) refreshAsync(kind string, id int64, requested ...string) {
	language := requestedMetadataLanguage(requested)
	if strings.TrimSpace(m.cfg.TMDBToken) == "" {
		return
	}
	key := fmt.Sprintf("%s/%d/refresh/%s", kind, id, language)
	m.mu.Lock()
	if m.flights[key] != nil {
		m.mu.Unlock()
		return
	}
	m.flights[key] = make(chan struct{})
	m.mu.Unlock()
	select {
	case m.queued <- struct{}{}:
	default:
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
		return
	}
	started := m.startWork(5*time.Second, func(ctx context.Context) {
		defer func() { <-m.queued; m.mu.Lock(); delete(m.flights, key); m.mu.Unlock() }()
		if m.checkCooldown(ctx) {
			return
		}
		public := m.canonicalFlight(ctx, fmt.Sprintf("details/%s/%d/%s", kind, id, language), func(loadCtx context.Context) metadataPublicData {
			return m.fetchCanonicalRecord(loadCtx, kind, id, language)
		})
		if public.stale {
			_ = m.fetchCanonicalRecord(ctx, kind, id, language)
		}
	})
	if !started {
		<-m.queued
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
	}
}

func (m *metadataService) refreshSeasonAsync(id int64, season int, requested ...string) {
	language := requestedMetadataLanguage(requested)
	if strings.TrimSpace(m.cfg.TMDBToken) == "" {
		return
	}
	if m.checkCooldown(context.Background()) {
		return
	}
	key := fmt.Sprintf("season/%d/%d/%s", id, season, language)
	m.mu.Lock()
	if m.flights[key] != nil {
		m.mu.Unlock()
		return
	}
	m.flights[key] = make(chan struct{})
	m.mu.Unlock()
	select {
	case m.queued <- struct{}{}:
	default:
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
		return
	}
	started := m.startWork(5*time.Second, func(ctx context.Context) {
		defer func() { <-m.queued; m.mu.Lock(); delete(m.flights, key); m.mu.Unlock() }()
		if m.checkCooldown(ctx) {
			return
		}
		public := m.canonicalFlight(ctx, fmt.Sprintf("season/%d/%s/%d", id, language, season), func(loadCtx context.Context) metadataPublicData {
			return m.fetchCanonicalSeason(loadCtx, id, season, language)
		})
		if public.stale {
			_ = m.fetchCanonicalSeason(ctx, id, season, language)
		}
	})
	if !started {
		<-m.queued
		m.mu.Lock()
		delete(m.flights, key)
		m.mu.Unlock()
	}
}

func (m *metadataService) resolve(ctx context.Context, v metadataIdentity) (int64, string, error) {
	return m.resolveGuarded(ctx, v, nil)
}

func (m *metadataService) resolveGuarded(ctx context.Context, v metadataIdentity, beforeRequest func(context.Context) error) (int64, string, error) {
	if m.checkCooldown(ctx) {
		return 0, "", errors.New("cooldown")
	}
	if v.tmdbID == nil && v.imdbID == nil && normalizeMetadataTitle(v.title) == "" {
		return 0, "unresolved", nil
	}
	var candidates []map[string]any
	if v.tmdbID != nil {
		return *v.tmdbID, "resolved", nil
	} else if v.imdbID != nil {
		if cachedID, cachedYear, ok := m.readIMDbLookup(ctx, v.kind, *v.imdbID); ok {
			if v.year == nil || cachedYear == nil || *v.year == *cachedYear {
				return cachedID, "resolved", nil
			}
		}
		language := metadataLanguageFor(v.language)
		payload, err := m.tmdbGETGuarded(ctx, "/find/"+url.PathEscape(*v.imdbID), url.Values{"external_source": {"imdb_id"}, "language": {language}}, beforeRequest)
		if err != nil {
			return 0, "", err
		}
		key := "movie_results"
		if v.kind == "series" {
			key = "tv_results"
		}
		results, ok := payload[key].([]any)
		if !ok {
			return 0, "", errors.New("invalid provider search response")
		}
		for _, item := range results {
			obj, ok := item.(map[string]any)
			if !ok || !validSearchCandidate(obj, v.kind) {
				return 0, "", errors.New("invalid provider search response")
			}
			candidates = append(candidates, obj)
		}
	} else {
		path := "/search/movie"
		if v.kind == "series" {
			path = "/search/tv"
		}
		params := url.Values{"query": {normalizeMetadataTitle(v.title)}, "language": {metadataLanguageFor(v.language)}, "page": {"1"}}
		if v.year != nil {
			key := "year"
			if v.kind == "series" {
				key = "first_air_date_year"
			}
			params.Set(key, strconv.Itoa(*v.year))
		}
		payload, err := m.tmdbGETGuarded(ctx, path, params, beforeRequest)
		if err != nil {
			return 0, "", err
		}
		results, total, exhaustive, err := validateSearchPayload(payload, v.kind)
		if err != nil {
			return 0, "", err
		}
		// A valid but truncated first page cannot prove that there is no exact
		// title/year match on a later page. Treat it as ambiguous, never negative.
		if !exhaustive {
			return 0, "ambiguous", nil
		}
		if v.queryComplete != nil {
			*v.queryComplete = true
		}
		if len(results) == 0 {
			return 0, "unresolved", nil
		}
		_ = total // validated here so malformed count fields cannot become negative cache entries
		candidates = results
	}
	matches := []int64{}
	matchedYear := 0
	want := normalizeMetadataTitle(v.title)
	for _, c := range candidates {
		var gotTitle, originalTitle, date string
		if v.kind == "movie" {
			gotTitle, _ = c["title"].(string)
			originalTitle, _ = c["original_title"].(string)
			date, _ = c["release_date"].(string)
		} else {
			gotTitle, _ = c["name"].(string)
			originalTitle, _ = c["original_name"].(string)
			date, _ = c["first_air_date"].(string)
		}
		year := yearFromDate(date)
		if want == "" || (normalizeMetadataTitle(gotTitle) != want && normalizeMetadataTitle(originalTitle) != want) || (v.year != nil && year != *v.year) {
			continue
		}
		id, ok := numberID(c["id"])
		if ok {
			matches = append(matches, id)
			matchedYear = year
		}
	}
	if len(matches) == 0 {
		return 0, "unresolved", nil
	}
	if len(matches) != 1 {
		return 0, "ambiguous", nil
	}
	if v.imdbID != nil {
		var yearPtr *int
		if matchedYear > 0 {
			y := matchedYear
			yearPtr = &y
		}
		m.saveIMDbLookup(ctx, v.kind, *v.imdbID, matches[0], yearPtr)
	}
	return matches[0], "resolved", nil
}

func validateSearchPayload(payload map[string]any, kind string) ([]map[string]any, int, bool, error) {
	items, ok := payload["results"].([]any)
	if !ok || len(items) > 20 {
		return nil, 0, false, errors.New("invalid provider search response")
	}
	totalValue, ok := payload["total_results"].(float64)
	if !ok || totalValue < 0 || totalValue != float64(int64(totalValue)) || totalValue > float64(int(^uint(0)>>1)) {
		return nil, 0, false, errors.New("invalid provider search response")
	}
	total := int(totalValue)
	if total < len(items) {
		return nil, 0, false, errors.New("invalid provider search response")
	}
	results := make([]map[string]any, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, 0, false, errors.New("invalid provider search response")
		}
		if !validSearchCandidate(obj, kind) {
			return nil, 0, false, errors.New("invalid provider search response")
		}
		results = append(results, obj)
	}
	return results, total, total == len(results), nil
}

func validSearchCandidate(obj map[string]any, kind string) bool {
	if _, ok := numberID(obj["id"]); !ok {
		return false
	}
	titleField, dateField := "title", "release_date"
	if kind == "series" {
		titleField, dateField = "name", "first_air_date"
	}
	if _, ok := obj[titleField].(string); !ok {
		return false
	}
	if _, ok := obj[dateField].(string); !ok {
		return false
	}
	return true
}
func numberID(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		if x > 0 && x == float64(int64(x)) {
			return int64(x), true
		}
	case int64:
		if x > 0 {
			return x, true
		}
	}
	return 0, false
}
func yearFromDate(v string) int {
	if len(v) < 4 {
		return 0
	}
	n, _ := strconv.Atoi(v[:4])
	return n
}

func (m *metadataService) tmdbGET(ctx context.Context, path string, params url.Values) (map[string]any, error) {
	return m.tmdbGETGuarded(ctx, path, params, nil)
}

func (m *metadataService) tmdbGETGuarded(ctx context.Context, path string, params url.Values, beforeRequest func(context.Context) error) (map[string]any, error) {
	requestScope := requestCooldownScope(path, params)
	if m.checkCooldown(ctx) || m.checkCooldownScope(ctx, requestScope) {
		return nil, errors.New("provider cooling down")
	}
	u := url.URL{Scheme: "https", Host: "api.themoviedb.org", Path: "/3" + path, RawQuery: params.Encode()}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(m.cfg.TMDBToken))
	req.Header.Set("Accept", "application/json")
	release, err := m.acquireTMDBRequest(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	// A concurrent request may have received 429 while this request was
	// waiting for its token. Recheck persisted cooldown before the network call.
	if m.checkCooldown(ctx) || m.checkCooldownScope(ctx, requestScope) {
		return nil, errors.New("provider cooling down")
	}
	if beforeRequest != nil {
		if err := beforeRequest(ctx); err != nil {
			return nil, err
		}
	}
	res, err := m.client.Do(req)
	if err != nil {
		_ = m.persistCooldown(requestScope, time.Now().Add(30*time.Second))
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		_ = m.persistCooldown("global", retryAfter(res.Header.Get("Retry-After"), time.Now()))
		return nil, errors.New("rate limited")
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		_ = m.persistCooldown("global", time.Now().Add(5*time.Minute))
		return nil, errors.New("token invalid")
	}
	if res.StatusCode == http.StatusNotFound {
		_ = m.persistCooldown(requestScope, time.Now().Add(30*time.Second))
		return nil, errProviderNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_ = m.persistCooldown(requestScope, time.Now().Add(30*time.Second))
		return nil, errors.New("provider unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(body) > 2<<20 {
		_ = m.persistCooldown(requestScope, time.Now().Add(30*time.Second))
		return nil, errors.New("provider response invalid")
	}
	var out map[string]any
	if json.Unmarshal(body, &out) != nil {
		_ = m.persistCooldown(requestScope, time.Now().Add(30*time.Second))
		return nil, errors.New("provider response invalid")
	}
	return out, nil
}

func (m *metadataService) fetchDetails(ctx context.Context, kind string, id int64) (metadataRecord, error) {
	details, err := m.fetchDetailsForLanguage(ctx, kind, id, metadataLanguage)
	return details.record, err
}

func (m *metadataService) fetchDetailsForLanguage(ctx context.Context, kind string, id int64, language string) (metadataDetails, error) {
	path := fmt.Sprintf("/movie/%d", id)
	if kind == "series" {
		path = fmt.Sprintf("/tv/%d", id)
	}
	payload, err := m.tmdbGET(ctx, path, url.Values{"language": {metadataLanguageFor(language)}, "append_to_response": {"credits,external_ids,videos,recommendations,next_episode_to_air"}})
	if err != nil {
		return metadataDetails{}, err
	}
	rec := normalizeTMDBRecord(kind, payload)
	if rec.ID == 0 || rec.ID != id {
		return metadataDetails{}, errors.New("invalid provider data")
	}
	details := metadataDetails{record: rec}
	if rec.Year > 0 {
		year := rec.Year
		details.canonicalYear = &year
	}
	if ids, ok := payload["external_ids"].(map[string]any); ok {
		details.externalChecked = true
		if value, ok := ids["imdb_id"].(string); ok {
			value = strings.TrimSpace(value)
			if imdbPattern.MatchString(value) {
				details.imdbID = &value
			}
		}
	}
	return details, nil
}
func (m *metadataService) fetchSeason(ctx context.Context, id int64, season int) (metadataSeason, error) {
	return m.fetchSeasonForLanguage(ctx, id, season, metadataLanguage)
}

func (m *metadataService) fetchSeasonForLanguage(ctx context.Context, id int64, season int, language string) (metadataSeason, error) {
	payload, err := m.tmdbGET(ctx, fmt.Sprintf("/tv/%d/season/%d", id, season), url.Values{"language": {metadataLanguageFor(language)}})
	if err != nil {
		return metadataSeason{}, err
	}
	out := metadataSeason{Number: season, Episodes: []metadataEpisode{}}
	seasonNumber, ok := payload["season_number"].(float64)
	if !ok || seasonNumber < 0 || seasonNumber > 99 || seasonNumber != float64(int(seasonNumber)) || int(seasonNumber) != season {
		return metadataSeason{}, errors.New("invalid season response")
	}
	items, ok := payload["episodes"].([]any)
	if !ok {
		return metadataSeason{}, errors.New("invalid season response")
	}
	out.Name, _ = payload["name"].(string)
	out.Overview, _ = payload["overview"].(string)
	for _, v := range items {
		e, ok := v.(map[string]any)
		if !ok {
			return metadataSeason{}, errors.New("invalid episode response")
		}
		num, ok := e["episode_number"].(float64)
		if !ok || num < 1 || num > 999 || num != float64(int(num)) {
			return metadataSeason{}, errors.New("invalid episode response")
		}
		title, _ := e["name"].(string)
		overview, _ := e["overview"].(string)
		air, _ := e["air_date"].(string)
		still, _ := e["still_path"].(string)
		runtime := 0
		if n, ok := e["runtime"].(float64); ok && n > 0 && n <= 1440 {
			runtime = int(n)
		}
		var rating *float64
		if n, ok := e["vote_average"].(float64); ok && n > 0 && n <= 10 {
			rating = &n
		}
		out.Episodes = append(out.Episodes, metadataEpisode{Number: int(num), Name: title, Overview: overview, AirDate: air, StillURL: tmdbStillImage(still), Runtime: runtime, Rating: rating})
	}
	return out, nil
}

func normalizeTMDBRecord(kind string, p map[string]any) metadataRecord {
	r := metadataRecord{Kind: kind, RatingSource: "TMDB"}
	r.ID, _ = numberID(p["id"])
	if kind == "movie" {
		r.Title, _ = p["title"].(string)
		r.Original, _ = p["original_title"].(string)
		r.ReleaseDate, _ = p["release_date"].(string)
		if n, ok := p["runtime"].(float64); ok {
			r.Runtime = int(n)
		}
	} else {
		r.Title, _ = p["name"].(string)
		r.Original, _ = p["original_name"].(string)
		r.ReleaseDate, _ = p["first_air_date"].(string)
	}
	r.Year = yearFromDate(r.ReleaseDate)
	r.Overview, _ = p["overview"].(string)
	r.Overview = strings.TrimSpace(r.Overview)
	poster, _ := p["poster_path"].(string)
	backdrop, _ := p["backdrop_path"].(string)
	r.PosterURL = tmdbImage(poster)
	r.BackdropURL = tmdbBackdropImage(backdrop)
	if n, ok := p["vote_average"].(float64); ok && n >= 0 && n <= 10 {
		r.Rating = &n
	}
	if genres, ok := p["genres"].([]any); ok {
		for _, item := range genres {
			if g, ok := item.(map[string]any); ok {
				id, _ := numberID(g["id"])
				name, _ := g["name"].(string)
				if name != "" {
					r.Genres = append(r.Genres, metadataGenre{ID: id, Name: name})
				}
			}
		}
	}
	if credits, ok := p["credits"].(map[string]any); ok {
		if cast, ok := credits["cast"].([]any); ok {
			for _, item := range cast {
				if len(r.Credits) >= 20 {
					break
				}
				if c, ok := item.(map[string]any); ok {
					name, _ := c["name"].(string)
					char, _ := c["character"].(string)
					if name != "" {
						r.Credits = append(r.Credits, metadataPerson{Name: name, Character: char})
					}
				}
			}
		}
		if crew, ok := credits["crew"].([]any); ok {
			for _, item := range crew {
				if len(r.Credits) >= 20 {
					break
				}
				if c, ok := item.(map[string]any); ok {
					name, _ := c["name"].(string)
					job, _ := c["job"].(string)
					if name != "" && (job == "Director" || job == "Writer") {
						r.Credits = append(r.Credits, metadataPerson{Name: name, Job: job})
					}
				}
			}
		}
	}
	if videos, ok := p["videos"].(map[string]any); ok {
		if results, ok := videos["results"].([]any); ok {
			for _, item := range results {
				if v, ok := item.(map[string]any); ok {
					key, _ := v["key"].(string)
					site, _ := v["site"].(string)
					videoType, _ := v["type"].(string)
					if key == "" || len(key) > 64 || !strings.EqualFold(site, "YouTube") || !strings.EqualFold(videoType, "Trailer") {
						continue
					}
					if !regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`).MatchString(key) {
						continue
					}
					r.TrailerKey = key
					break
				}
			}
		}
	}
	if kind == "series" {
		if next, ok := p["next_episode_to_air"].(map[string]any); ok {
			season, _ := numberID(next["season_number"])
			episode, _ := numberID(next["episode_number"])
			name, _ := next["name"].(string)
			airDate, _ := next["air_date"].(string)
			if season > 0 && episode > 0 {
				r.NextEpisode = &metadataNextEpisode{Season: int(season), Episode: int(episode), Name: strings.TrimSpace(name), AirDate: strings.TrimSpace(airDate)}
			}
		}
	}
	if recommendations, ok := p["recommendations"].(map[string]any); ok {
		if results, ok := recommendations["results"].([]any); ok {
			for _, item := range results {
				if len(r.Similar) >= 8 {
					break
				}
				entry, ok := item.(map[string]any)
				if !ok {
					continue
				}
				id, _ := numberID(entry["id"])
				if id <= 0 {
					continue
				}
				suggestionKind := kind
				if mediaType, _ := entry["media_type"].(string); mediaType == "movie" || mediaType == "tv" {
					suggestionKind = "movie"
					if mediaType == "tv" {
						suggestionKind = "series"
					}
				}
				title, _ := entry["title"].(string)
				if title == "" {
					title, _ = entry["name"].(string)
				}
				if strings.TrimSpace(title) == "" {
					continue
				}
				date, _ := entry["release_date"].(string)
				if date == "" {
					date, _ = entry["first_air_date"].(string)
				}
				poster, _ := entry["poster_path"].(string)
				r.Similar = append(r.Similar, metadataSimilar{TMDBID: id, Kind: suggestionKind, Title: strings.TrimSpace(title), Year: yearFromDate(date), PosterURL: tmdbImage(poster)})
			}
		}
	}
	return r
}
func tmdbImage(path string) string         { return tmdbImageSized(path, "w500") }
func tmdbBackdropImage(path string) string { return tmdbImageSized(path, "original") }
func tmdbStillImage(path string) string    { return tmdbImageSized(path, "w780") }
func tmdbImageSized(path, size string) string {
	if path == "" || !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.ContainsAny(path, "?#") {
		return ""
	}
	return "https://image.tmdb.org/t/p/" + size + path
}

func retryAfter(value string, now time.Time) time.Time {
	if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n >= 0 {
		return now.Add(time.Duration(n) * time.Second)
	}
	if parsed, err := http.ParseTime(value); err == nil && parsed.After(now) {
		return parsed
	}
	return now.Add(time.Minute)
}
func requestCooldownScope(path string, params url.Values) string {
	// Search terms can identify private IPTV titles. Store only a one-way digest
	// as the per-request cooldown key, never the raw query.
	sum := sha256.Sum256([]byte(path + "\x00" + params.Encode()))
	return "request:" + hex.EncodeToString(sum[:])
}

const cooldownMemoryTTL = 30 * time.Second

func (m *metadataService) persistCooldown(scope string, until time.Time) error {
	m.cooldownMu.Lock()
	if m.cooldownScopes == nil {
		m.cooldownScopes = map[string]time.Time{}
	}
	if current := m.cooldownScopes[scope]; until.After(current) {
		m.cooldownScopes[scope] = until
	}
	m.cooldownMu.Unlock()
	if m.cfg.DB == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := m.cfg.DB.Exec(ctx, `INSERT INTO tmdb_provider_cooldowns(scope,retry_after) VALUES($1,$2) ON CONFLICT(scope) DO UPDATE SET retry_after=GREATEST(tmdb_provider_cooldowns.retry_after,EXCLUDED.retry_after)`, scope, until)
	return err
}

// refreshCooldownScopes keeps active cooldowns in memory so every TMDB request
// does not issue two or four SQL queries. PostgreSQL remains the durable source
// across restarts; in-process writes update the memory map immediately.
func (m *metadataService) refreshCooldownScopes(ctx context.Context) {
	if m.cfg.DB == nil {
		return
	}
	m.cooldownMu.Lock()
	fresh := !m.cooldownLoadedAt.IsZero() && time.Since(m.cooldownLoadedAt) < cooldownMemoryTTL
	m.cooldownMu.Unlock()
	if fresh {
		return
	}
	m.cooldownLoadMu.Lock()
	defer m.cooldownLoadMu.Unlock()
	m.cooldownMu.Lock()
	if !m.cooldownLoadedAt.IsZero() && time.Since(m.cooldownLoadedAt) < cooldownMemoryTTL {
		m.cooldownMu.Unlock()
		return
	}
	m.cooldownMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	queryCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	rows, err := m.cfg.DB.Query(queryCtx, `SELECT scope,retry_after FROM tmdb_provider_cooldowns WHERE retry_after>now()`)
	loaded := map[string]time.Time{}
	loadedOK := err == nil
	if err == nil {
		for rows.Next() {
			var scope string
			var until time.Time
			if rows.Scan(&scope, &until) != nil || !time.Now().Before(until) {
				continue
			}
			loaded[scope] = until
		}
		if rows.Err() != nil {
			loadedOK = false
		}
		rows.Close()
	}
	now := time.Now()
	m.cooldownMu.Lock()
	if loadedOK {
		for scope, until := range m.cooldownScopes {
			if now.Before(until) && until.After(loaded[scope]) {
				loaded[scope] = until
			}
		}
		m.cooldownScopes = loaded
	}
	m.cooldownLoadedAt = now
	m.cooldownMu.Unlock()
}

func (m *metadataService) checkCooldownScope(ctx context.Context, scope string) bool {
	m.refreshCooldownScopes(ctx)
	m.cooldownMu.Lock()
	until := m.cooldownScopes[scope]
	m.cooldownMu.Unlock()
	return time.Now().Before(until)
}

func (m *metadataService) checkCooldown(ctx context.Context) bool {
	return m.checkCooldownScope(ctx, "global")
}

func (m *metadataService) pruneCooldowns(ctx context.Context) {
	if m.cfg.DB == nil {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = m.cfg.DB.Exec(cleanupCtx, `DELETE FROM tmdb_provider_cooldowns WHERE retry_after < now() - interval '1 hour'`)
	m.cooldownMu.Lock()
	m.cooldownLoadedAt = time.Time{}
	now := time.Now()
	for scope, until := range m.cooldownScopes {
		if !now.Before(until) {
			delete(m.cooldownScopes, scope)
		}
	}
	m.cooldownMu.Unlock()
}
