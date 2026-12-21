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
	guideMaxResponseBytes = 512 << 10
	guideMaxEntries       = 32
	guideCacheLifetime    = 60 * time.Second
	guideErrorCacheTime   = 10 * time.Second
	guideQueryTimeout     = 5 * time.Second
)

type guideProgram struct {
	Title    string    `json:"title"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
}

type liveGuide struct {
	Status  string        `json:"status"`
	Current *guideProgram `json:"current,omitempty"`
	Next    *guideProgram `json:"next,omitempty"`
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
	if cached, ok := a.private.guide.cached(sessionKey, src.ID, channelID, generation, time.Now()); ok {
		writeJSON(w, http.StatusOK, cached)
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

	raw, providerErr := a.private.sourceProviderCallLimited(ctx, src, "get_short_epg", url.Values{
		"stream_id": {channelID},
		"limit":     {strconv.Itoa(guideMaxEntries)},
	}, guideMaxResponseBytes)
	response := liveGuide{Status: "unavailable"}
	ttl := guideErrorCacheTime
	if providerErr == nil {
		response = parseLiveGuide(raw, time.Now())
		if response.Status != "unavailable" {
			ttl = guideCacheLifetime
		}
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

func parseLiveGuide(raw map[string]any, now time.Time) liveGuide {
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
	if len(list) > guideMaxEntries {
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
		validEntries++
		programs = append(programs, guideProgram{Title: title, StartsAt: start.UTC(), EndsAt: end.UTC()})
	}
	if len(list) > 0 && validEntries == 0 {
		return liveGuide{Status: "unavailable"}
	}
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
	return liveGuide{Status: "ready", Current: current, Next: next}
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
	for _, r := range text {
		if unicode.IsControl(r) {
			if r == '\n' || r == '\r' || r == '\t' {
				cleaned.WriteByte(' ')
			}
			continue
		}
		cleaned.WriteRune(r)
		count++
		if count >= 240 {
			break
		}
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
