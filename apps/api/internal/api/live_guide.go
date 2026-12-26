package api

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	guideMaxResponseBytes     = 512 << 10
	guideMaxEntries           = 128
	guideFallbackMaxEntries   = 256
	guideParseHardLimit       = 512
	guidePastKeep             = 24 * time.Hour
	guideTitleRuneLimit       = 240
	guideDescriptionRuneLimit = 600
	guideMaxBatchIds          = 24
	guideMaxBatchUncached     = 8
	guideBatchDeadline        = 8 * time.Second
	guideCacheLifetime        = 60 * time.Second
	guideErrorCacheTime       = 10 * time.Second
	guideQueryTimeout         = 5 * time.Second
)

type guideProgram struct {
	Title       string    `json:"title"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Description string    `json:"description,omitempty"`
}

type liveGuide struct {
	Status   string         `json:"status"`
	Current  *guideProgram  `json:"current,omitempty"`
	Next     *guideProgram  `json:"next,omitempty"`
	Programs []guideProgram `json:"programs,omitempty"`
}

type liveGuideBatch struct {
	Guides map[string]liveGuide `json:"guides"`
}

func parseGuideBatchIDs(raw string) ([]string, bool) {
	if raw == "" || len(raw) > guideMaxBatchIds*33 {
		return nil, false
	}
	parts := strings.Split(raw, ",")
	if len(parts) > guideMaxBatchIds {
		return nil, false
	}
	seen := make(map[string]struct{}, len(parts))
	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		if !numericID(part) {
			return nil, false
		}
		if _, exists := seen[part]; exists {
			continue
		}
		seen[part] = struct{}{}
		ids = append(ids, part)
	}
	return ids, len(ids) > 0
}

type guideCacheEntry struct {
	userID     string
	sessionKey string
	sourceID   string
	channelID  string
	generation int64
	response   liveGuide
	expiresAt  time.Time
}

type activeGuideRequest struct {
	userID     string
	sessionKey string
	sourceID   string
	cancel     context.CancelFunc
}

type programGuideService struct {
	mu          sync.Mutex
	cache       map[string]guideCacheEntry
	userQueries map[string][]time.Time
	accounts    map[string]bool
	active      map[uint64]activeGuideRequest
	nextID      uint64
}

func newProgramGuideService() *programGuideService {
	return &programGuideService{
		cache:       map[string]guideCacheEntry{},
		userQueries: map[string][]time.Time{},
		accounts:    map[string]bool{},
		active:      map[uint64]activeGuideRequest{},
	}
}

func guideCacheKey(sessionKey, sourceID, channelID string, generation int64) string {
	return sessionKey + ":" + sourceID + ":" + channelID + ":" + strconv.FormatInt(generation, 10)
}

func (g *programGuideService) allowUserQuery(userID string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	previous := g.userQueries[userID]
	kept := previous[:0]
	for _, at := range previous {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(g.userQueries, userID)
	}
	if len(kept) >= 10 {
		g.userQueries[userID] = kept
		return false
	}
	if _, exists := g.userQueries[userID]; !exists && len(g.userQueries) >= 1024 {
		var oldestUser string
		var oldestAt time.Time
		for candidate, queries := range g.userQueries {
			if len(queries) > 0 && (oldestAt.IsZero() || queries[len(queries)-1].Before(oldestAt)) {
				oldestUser, oldestAt = candidate, queries[len(queries)-1]
			}
		}
		delete(g.userQueries, oldestUser)
	}
	g.userQueries[userID] = append(kept, now)
	return true
}

func (g *programGuideService) cached(sessionKey, sourceID, channelID string, generation int64, now time.Time) (liveGuide, bool) {
	key := guideCacheKey(sessionKey, sourceID, channelID, generation)
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.cache[key]
	if !ok {
		return liveGuide{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(g.cache, key)
		return liveGuide{}, false
	}
	return entry.response, true
}

func (g *programGuideService) acquireAccount(accountKey string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.accounts[accountKey] || len(g.accounts) >= 32 {
		return false
	}
	g.accounts[accountKey] = true
	return true
}

func (g *programGuideService) releaseAccount(accountKey string) {
	g.mu.Lock()
	delete(g.accounts, accountKey)
	g.mu.Unlock()
}

func (g *programGuideService) addActive(userID, sessionKey, sourceID string, cancel context.CancelFunc) uint64 {
	g.mu.Lock()
	g.nextID++
	id := g.nextID
	g.active[id] = activeGuideRequest{userID: userID, sessionKey: sessionKey, sourceID: sourceID, cancel: cancel}
	g.mu.Unlock()
	return id
}

func (g *programGuideService) removeActive(id uint64) {
	g.mu.Lock()
	delete(g.active, id)
	g.mu.Unlock()
}

func (g *programGuideService) put(userID, sessionKey, sourceID, channelID string, generation int64, response liveGuide, ttl time.Duration) {
	g.mu.Lock()
	now := time.Now()
	key := guideCacheKey(sessionKey, sourceID, channelID, generation)
	for cachedKey, entry := range g.cache {
		if !now.Before(entry.expiresAt) {
			delete(g.cache, cachedKey)
		}
	}
	if _, exists := g.cache[key]; !exists && len(g.cache) >= 512 {
		var oldestKey string
		var oldestExpiry time.Time
		for cachedKey, entry := range g.cache {
			if oldestExpiry.IsZero() || entry.expiresAt.Before(oldestExpiry) {
				oldestKey, oldestExpiry = cachedKey, entry.expiresAt
			}
		}
		delete(g.cache, oldestKey)
	}
	g.cache[key] = guideCacheEntry{
		userID:     userID,
		sessionKey: sessionKey,
		sourceID:   sourceID,
		channelID:  channelID,
		generation: generation,
		response:   response,
		expiresAt:  now.Add(ttl),
	}
	g.mu.Unlock()
}

func (g *programGuideService) purgeUser(userID string) {
	g.mu.Lock()
	var cancels []context.CancelFunc
	for key, entry := range g.cache {
		if entry.userID == userID {
			delete(g.cache, key)
		}
	}
	for id, request := range g.active {
		if request.userID == userID {
			cancels = append(cancels, request.cancel)
			delete(g.active, id)
		}
	}
	g.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (g *programGuideService) purgeSession(sessionKey string) {
	g.mu.Lock()
	var cancels []context.CancelFunc
	for key, entry := range g.cache {
		if entry.sessionKey == sessionKey {
			delete(g.cache, key)
		}
	}
	for id, request := range g.active {
		if request.sessionKey == sessionKey {
			cancels = append(cancels, request.cancel)
			delete(g.active, id)
		}
	}
	g.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (g *programGuideService) invalidateSource(sourceID string) {
	g.mu.Lock()
	var cancels []context.CancelFunc
	for key, entry := range g.cache {
		if entry.sourceID == sourceID {
			delete(g.cache, key)
		}
	}
	for id, request := range g.active {
		if request.sourceID == sourceID {
			cancels = append(cancels, request.cancel)
			delete(g.active, id)
		}
	}
	g.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (a *API) getLiveGuide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	channelID := r.PathValue("itemId")
	if !numericID(channelID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "ID de canal no válido.")
		return
	}
	generation, found, err := a.activeLiveChannel(r.Context(), src, channelID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el canal.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el canal.")
		return
	}

	sess := requestSession(r)
	sessionKey := hex.EncodeToString(hashToken(sess.Token))
	a.private.mu.Lock()
	sourceCurrent := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
	a.private.mu.Unlock()
	if !sourceCurrent {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "La fuente ya no está disponible.")
		return
	}
	if src.isM3U() {
		writeJSON(w, http.StatusOK, liveGuide{Status: "unsupported"})
		return
	}
	now := time.Now()
	if cached, ok := a.private.guide.cached(sessionKey, src.ID, channelID, generation, now); ok {
		writeJSON(w, http.StatusOK, cached)
		return
	}
	if guide, ok := a.externalChannelGuide(r.Context(), src, channelID, generation, now); ok {
		checkCtx, checkCancel := requestContext(r, time.Second)
		current := a.liveGuideSourceStillCurrent(checkCtx, src, channelID, generation)
		checkCancel()
		if !current {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "El canal ya no está disponible.")
			return
		}
		a.private.mu.Lock()
		currentSource := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
		if currentSource {
			a.private.guide.put(sess.User.ID, sessionKey, src.ID, channelID, generation, guide, guideCacheLifetime)
		}
		a.private.mu.Unlock()
		if !currentSource {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "El canal ya no está disponible.")
			return
		}
		writeJSON(w, http.StatusOK, guide)
		return
	}
	if !a.private.guide.allowUserQuery(sess.User.ID, time.Now()) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "GUIDE_RATE_LIMITED", "Inténtalo de nuevo en unos momentos.")
		return
	}
	if !a.private.guide.acquireAccount(src.AccountKey) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "GUIDE_BUSY", "La búsqueda de programación ya está en curso.")
		return
	}
	defer a.private.guide.releaseAccount(src.AccountKey)

	ctx, cancel := requestContext(r, guideQueryTimeout)
	requestID := a.private.guide.addActive(sess.User.ID, sessionKey, src.ID, cancel)
	defer func() {
		a.private.guide.removeActive(requestID)
		cancel()
	}()

	response := a.fetchChannelGuide(ctx, src, channelID)
	ttl := guideErrorCacheTime
	if response.Status != "unavailable" {
		ttl = guideCacheLifetime
	}
	if r.Context().Err() != nil {
		return
	}
	checkCtx, checkCancel := requestContext(r, time.Second)
	defer checkCancel()
	if !a.liveGuideSourceStillCurrent(checkCtx, src, channelID, generation) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "El canal ya no está disponible.")
		return
	}
	a.private.mu.Lock()
	currentSource := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
	if currentSource {
		a.private.guide.put(sess.User.ID, sessionKey, src.ID, channelID, generation, response, ttl)
	}
	a.private.mu.Unlock()
	if !currentSource {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "El canal ya no está disponible.")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

type guideTarget struct {
	id         string
	generation int64
}

// getLiveGuidesBatch resolves the current guide for the channels visible in
// the live grid. Cached guides are always returned; uncached provider lookups
// are bounded per request, share the per-user/provider limits of the single
// guide endpoint and degrade to a partial response instead of failing.
func (a *API) getLiveGuidesBatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	ids, valid := parseGuideBatchIDs(r.URL.Query().Get("ids"))
	if !valid {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Lista de canales no válida.")
		return
	}
	lookupCtx, lookupCancel := requestContext(r, guideQueryTimeout)
	targets := make([]guideTarget, 0, len(ids))
	for _, id := range ids {
		generation, found, err := a.activeLiveChannel(lookupCtx, src, id)
		if err != nil {
			lookupCancel()
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el canal.")
			return
		}
		if found {
			targets = append(targets, guideTarget{id: id, generation: generation})
		}
	}
	lookupCancel()
	if len(targets) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontraron los canales.")
		return
	}

	sess := requestSession(r)
	sessionKey := hex.EncodeToString(hashToken(sess.Token))
	a.private.mu.Lock()
	sourceCurrent := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
	a.private.mu.Unlock()
	if !sourceCurrent {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "La fuente ya no está disponible.")
		return
	}
	if src.isM3U() {
		response := liveGuideBatch{Guides: map[string]liveGuide{}}
		for _, target := range targets {
			response.Guides[target.id] = liveGuide{Status: "unsupported"}
		}
		writeJSON(w, http.StatusOK, response)
		return
	}

	response := liveGuideBatch{Guides: map[string]liveGuide{}}
	misses := make([]guideTarget, 0, len(targets))
	now := time.Now()
	for _, target := range targets {
		if cached, ok := a.private.guide.cached(sessionKey, src.ID, target.id, target.generation, now); ok {
			response.Guides[target.id] = cached
			continue
		}
		misses = append(misses, target)
	}
	if len(misses) > 0 {
		if external := a.externalGuidesBatch(r.Context(), src, misses, now); len(external) > 0 {
			remaining := make([]guideTarget, 0, len(misses))
			type externalReady struct {
				target guideTarget
				guide  liveGuide
			}
			ready := make([]externalReady, 0, len(external))
			for _, target := range misses {
				if guide, ok := external[target.id]; ok {
					response.Guides[target.id] = guide
					ready = append(ready, externalReady{target: target, guide: guide})
				} else {
					remaining = append(remaining, target)
				}
			}
			misses = remaining
			if len(ready) > 0 {
				a.private.mu.Lock()
				currentSource := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
				if currentSource {
					for _, item := range ready {
						a.private.guide.put(sess.User.ID, sessionKey, src.ID, item.target.id, item.target.generation, item.guide, guideCacheLifetime)
					}
				}
				a.private.mu.Unlock()
			}
		}
	}
	if len(misses) > guideMaxBatchUncached {
		misses = misses[:guideMaxBatchUncached]
	}
	if len(misses) > 0 && a.private.guide.acquireAccount(src.AccountKey) {
		defer a.private.guide.releaseAccount(src.AccountKey)
		batchCtx, batchCancel := context.WithTimeout(r.Context(), guideBatchDeadline)
		requestID := a.private.guide.addActive(sess.User.ID, sessionKey, src.ID, batchCancel)
		defer func() {
			a.private.guide.removeActive(requestID)
			batchCancel()
		}()
		for _, target := range misses {
			if batchCtx.Err() != nil {
				break
			}
			if !a.private.guide.allowUserQuery(sess.User.ID, time.Now()) {
				break
			}
			callCtx, callCancel := context.WithTimeout(batchCtx, guideQueryTimeout)
			guide := a.fetchChannelGuide(callCtx, src, target.id)
			callCancel()
			if r.Context().Err() != nil {
				return
			}
			ttl := guideErrorCacheTime
			if guide.Status != "unavailable" {
				ttl = guideCacheLifetime
			}
			checkCtx, checkCancel := requestContext(r, time.Second)
			current := a.liveGuideSourceStillCurrent(checkCtx, src, target.id, target.generation)
			checkCancel()
			if !current {
				continue
			}
			a.private.mu.Lock()
			currentSource := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
			if currentSource {
				a.private.guide.put(sess.User.ID, sessionKey, src.ID, target.id, target.generation, guide, ttl)
			}
			a.private.mu.Unlock()
			if currentSource {
				response.Guides[target.id] = guide
			}
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) activeLiveChannel(ctx context.Context, src *source, channelID string) (int64, bool, error) {
	if a.cfg.DB != nil {
		var generation int64
		err := a.cfg.DB.QueryRow(ctx, `SELECT s.active_generation FROM source_catalog_state s
			JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
			WHERE s.source_id=$1 AND e.kind='live' AND e.id=$2 AND s.active_generation>0`, src.ID, channelID).Scan(&generation)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, errSourceStore
		}
		return generation, true, nil
	}
	if _, ok := a.private.authorizedItem(src.ID, "live", channelID); !ok {
		return 0, false, nil
	}
	return 0, true, nil
}

func (a *API) liveGuideSourceStillCurrent(ctx context.Context, src *source, channelID string, generation int64) bool {
	a.private.mu.Lock()
	current := a.private.sources[src.ID] == src && time.Now().Before(src.ExpiresAt)
	a.private.mu.Unlock()
	if !current || ctx.Err() != nil {
		return false
	}
	if a.cfg.DB == nil {
		_, found, err := a.activeLiveChannel(ctx, src, channelID)
		return err == nil && found
	}
	var currentGeneration int64
	err := a.cfg.DB.QueryRow(ctx, `SELECT s.active_generation FROM source_catalog_state s
		JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation
		WHERE s.source_id=$1 AND e.kind='live' AND e.id=$2 AND s.active_generation>0`, src.ID, channelID).Scan(&currentGeneration)
	return err == nil && currentGeneration == generation
}

func (s *privateState) sourceProviderCallLimited(ctx context.Context, src *source, action string, extra url.Values, maxBody int64) (map[string]any, error) {
	if src == nil {
		return nil, errSourceRemoved
	}
	requestCtx, cancel := bindSourceWorkContext(ctx, src.workContext)
	defer cancel()
	return s.providerCallLimited(requestCtx, src.Base, src.Username, src.Password, action, extra, maxBody)
}

// fetchChannelGuide asks the provider for the short guide first and falls back
// to the channel's simple data table when the short response has no usable
// programmes. Some Xtream panels only populate the latter. Both calls share
// the same bounded context and provider rate limits.
func (a *API) fetchChannelGuide(ctx context.Context, src *source, channelID string) liveGuide {
	raw, providerErr := a.private.sourceProviderCallLimited(ctx, src, "get_short_epg", url.Values{
		"stream_id": {channelID},
		"limit":     {strconv.Itoa(guideMaxEntries)},
	}, guideMaxResponseBytes)
	if providerErr != nil {
		return liveGuide{Status: "unavailable"}
	}
	guide := parseLiveGuide(raw, time.Now())
	if guide.Status != "empty" && guide.Status != "unsupported" {
		return guide
	}
	if ctx.Err() != nil {
		return guide
	}
	fallbackRaw, fallbackErr := a.private.sourceProviderCallLimited(ctx, src, "get_simple_data_table", url.Values{
		"stream_id": {channelID},
	}, guideMaxResponseBytes)
	if fallbackErr != nil {
		return guide
	}
	fallback := parseLiveGuideLimit(fallbackRaw, time.Now(), guideFallbackMaxEntries)
	if fallback.Status == "ready" {
		return fallback
	}
	return guide
}

func parseLiveGuide(raw map[string]any, now time.Time) liveGuide {
	return parseLiveGuideLimit(raw, now, guideMaxEntries)
}

func parseLiveGuideLimit(raw map[string]any, now time.Time, maxEntries int) liveGuide {
	rows, exists := raw["epg_listings"]
	if !exists {
		return liveGuide{Status: "unsupported"}
	}
	list, ok := rows.([]any)
	if !ok {
		if typed, typedOK := rows.([]map[string]any); typedOK {
			list = make([]any, len(typed))
			for i := range typed {
				list[i] = typed[i]
			}
		} else {
			return liveGuide{Status: "unavailable"}
		}
	}
	hardLimit := maxEntries * 2
	if hardLimit < guideParseHardLimit {
		hardLimit = guideParseHardLimit
	}
	if len(list) > hardLimit {
		// Some panels ignore the requested limit. Accept a bounded oversized
		// list and let resolveLiveGuide trim the output window; only clearly
		// abusive payloads are rejected.
		return liveGuide{Status: "unavailable"}
	}
	programs := make([]guideProgram, 0, len(list))
	validEntries := 0
	for _, value := range list {
		row, ok := value.(map[string]any)
		if !ok {
			continue
		}
		title := safeGuideTitle(row["title"])
		start, startOK := guideTime(row["start_timestamp"], row["start"])
		end, endOK := guideTime(row["stop_timestamp"], row["end"])
		if !startOK || !endOK || !end.After(start) || end.Sub(start) > 24*time.Hour || title == "" {
			continue
		}
		description := safeGuideDescription(row["description"])
		if description == "" {
			description = safeGuideDescription(row["desc"])
		}
		validEntries++
		programs = append(programs, guideProgram{Title: title, StartsAt: start.UTC(), EndsAt: end.UTC(), Description: description})
	}
	if len(list) > 0 && validEntries == 0 {
		return liveGuide{Status: "unavailable"}
	}
	return resolveLiveGuide(programs, now)
}

func resolveLiveGuide(programs []guideProgram, now time.Time) liveGuide {
	sort.Slice(programs, func(i, j int) bool {
		if programs[i].StartsAt.Equal(programs[j].StartsAt) {
			return programs[i].EndsAt.Before(programs[j].EndsAt)
		}
		return programs[i].StartsAt.Before(programs[j].StartsAt)
	})
	var current, next *guideProgram
	for i := range programs {
		program := programs[i]
		if !now.Before(program.StartsAt) && now.Before(program.EndsAt) {
			if current == nil || program.StartsAt.After(current.StartsAt) {
				copy := program
				current = &copy
			}
		}
	}
	for i := range programs {
		program := programs[i]
		if !program.StartsAt.After(now) {
			continue
		}
		if current != nil && program.StartsAt.Before(current.EndsAt) {
			continue
		}
		copy := program
		next = &copy
		break
	}
	if current == nil && next == nil {
		return liveGuide{Status: "empty"}
	}
	if len(programs) > guideMaxEntries {
		startIndex := 0
		for index, program := range programs {
			if program.EndsAt.After(now.Add(-guidePastKeep)) {
				startIndex = index
				break
			}
		}
		endIndex := startIndex + guideMaxEntries
		if endIndex > len(programs) {
			endIndex = len(programs)
		}
		programs = programs[startIndex:endIndex]
	}
	return liveGuide{Status: "ready", Current: current, Next: next, Programs: programs}
}

func guideTime(primary, fallback any) (time.Time, bool) {
	if timestamp, ok := guideEpoch(primary); ok {
		return timestamp, true
	}
	if timestamp, ok := guideEpoch(fallback); ok {
		return timestamp, true
	}
	for _, value := range []any{primary, fallback} {
		text, ok := value.(string)
		if !ok || len(text) > 64 {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(text))
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func guideEpoch(value any) (time.Time, bool) {
	var number int64
	switch value := value.(type) {
	case string:
		text := strings.TrimSpace(value)
		if text == "" || len(text) > 16 {
			return time.Time{}, false
		}
		for _, digit := range text {
			if digit < '0' || digit > '9' {
				return time.Time{}, false
			}
		}
		parsed, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return time.Time{}, false
		}
		number = parsed
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < -62135596800 || value > 253402300799999 {
			return time.Time{}, false
		}
		number = int64(value)
	default:
		return time.Time{}, false
	}
	if number < 0 {
		return time.Time{}, false
	}
	if number >= 100_000_000_000 {
		return time.UnixMilli(number).UTC(), true
	}
	if number >= 100_000_000 {
		return time.Unix(number, 0).UTC(), true
	}
	return time.Time{}, false
}

func safeGuideTitle(value any) string {
	return safeGuideText(value, guideTitleRuneLimit, false)
}

func safeGuideDescription(value any) string {
	return safeGuideText(value, guideDescriptionRuneLimit, true)
}

func safeGuideText(value any, maxRunes int, collapseSpaces bool) string {
	text, ok := value.(string)
	if !ok || len(text) > 8192 {
		return ""
	}
	decoded := decodeGuideBase64(text)
	if utf8.ValidString(decoded) {
		text = decoded
	}
	var cleaned strings.Builder
	count := 0
	space := false
	for _, r := range text {
		if count >= maxRunes {
			break
		}
		if collapseSpaces {
			if unicode.IsSpace(r) {
				if count > 0 && !space {
					cleaned.WriteByte(' ')
					count++
					space = true
				}
				continue
			}
			if unicode.IsControl(r) {
				continue
			}
			space = false
			cleaned.WriteRune(r)
			count++
			continue
		}
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				cleaned.WriteByte(' ')
				count++
			}
			continue
		}
		cleaned.WriteRune(r)
		count++
	}
	return strings.TrimSpace(cleaned.String())
}

func decodeGuideBase64(text string) string {
	if text == "" || len(text) > 4096 {
		return text
	}
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := encoding.DecodeString(text)
		if err != nil || len(decoded) == 0 || len(decoded) > 3072 || !utf8.Valid(decoded) {
			continue
		}
		valid := true
		for _, r := range string(decoded) {
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
				valid = false
				break
			}
		}
		if valid {
			return string(decoded)
		}
	}
	return text
}
