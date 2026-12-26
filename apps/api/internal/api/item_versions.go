package api

import (
	"container/list"
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	iptvVersionsPageSize   = 40
	iptvVersionsWindow     = 81
	iptvVersionsTTL        = 10 * time.Minute
	iptvVersionsMaxCursors = 1024
)

var validVersionCursor = regexp.MustCompile(`^[a-f0-9]{48}$`)

type versionPage struct {
	Items      []CatalogItem `json:"items"`
	NextCursor string        `json:"nextCursor,omitempty"`
	HasMore    bool          `json:"hasMore"`
	Partial    bool          `json:"partial"`
	Status     string        `json:"status"`
}

type versionAnchor struct {
	item        CatalogItem
	fingerprint string
	imdbID      string
	tmdbID      int64
	baseKey     string
	year        *int
	generation  int64
}

type versionCursorState struct {
	mu sync.Mutex

	userID, sessionHash, sourceID, kind, itemID        string
	fingerprint, imdbID, baseKey, categoryID, language string
	tmdbID                                             int64
	generation                                         int64
	year                                               *int
	cutAt                                              time.Time
	afterID                                            string
	expiresAt                                          time.Time
	page                                               *versionPage
}

type versionCursorEntry struct {
	token   string
	state   *versionCursorState
	element *list.Element
}

type iptvVersionsService struct {
	mu      sync.Mutex
	entries map[string]*versionCursorEntry
	lru     *list.List
}

func newIPTVVersionsService() *iptvVersionsService {
	return &iptvVersionsService{entries: map[string]*versionCursorEntry{}, lru: list.New()}
}

func (s *iptvVersionsService) get(token string) *versionCursorState {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now())
	entry := s.entries[token]
	if entry == nil {
		return nil
	}
	s.lru.MoveToFront(entry.element)
	return entry.state
}

func (s *iptvVersionsService) put(token string, state *versionCursorState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now())
	if entry := s.entries[token]; entry != nil {
		entry.state = state
		s.lru.MoveToFront(entry.element)
		return
	}
	for len(s.entries) >= iptvVersionsMaxCursors {
		s.removeOldestLocked()
	}
	entry := &versionCursorEntry{token: token, state: state}
	entry.element = s.lru.PushFront(entry)
	s.entries[token] = entry
}

func (s *iptvVersionsService) pruneLocked(now time.Time) {
	for el := s.lru.Back(); el != nil; {
		prev := el.Prev()
		entry := el.Value.(*versionCursorEntry)
		if now.After(entry.state.expiresAt) {
			s.removeLocked(entry)
		}
		el = prev
	}
}

func (s *iptvVersionsService) removeOldestLocked() {
	if el := s.lru.Back(); el != nil {
		s.removeLocked(el.Value.(*versionCursorEntry))
	}
}

func (s *iptvVersionsService) removeLocked(entry *versionCursorEntry) {
	delete(s.entries, entry.token)
	s.lru.Remove(entry.element)
}

func (s *iptvVersionsService) invalidateUser(userID string) {
	s.invalidate(func(state *versionCursorState) bool { return state.userID == userID })
}

func (s *iptvVersionsService) invalidateSession(userID, sessionHash string) {
	s.invalidate(func(state *versionCursorState) bool {
		return state.userID == userID && state.sessionHash == sessionHash
	})
}

func (s *iptvVersionsService) invalidateSource(sourceID string) {
	s.invalidate(func(state *versionCursorState) bool { return state.sourceID == sourceID })
}

func (s *iptvVersionsService) invalidateAll() {
	s.mu.Lock()
	s.entries = map[string]*versionCursorEntry{}
	s.lru.Init()
	s.mu.Unlock()
}

func (s *iptvVersionsService) invalidate(matches func(*versionCursorState) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range s.entries {
		if matches(entry.state) {
			s.removeLocked(entry)
		}
	}
}

type versionCandidate struct {
	item                CatalogItem
	fingerprint         sql.NullString
	resolutionIMDb      *string
	canonicalYear       *int
	resolutionExpiresAt *time.Time
	resolved            bool
	releaseYear         *int
	tmdbID              *int64
	providerIMDb        *string
	hasImage            bool
}

func (a *API) getItemVersions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	kind, itemID := r.PathValue("kind"), r.PathValue("itemId")
	q := r.URL.Query()
	categoryID, language, cursor := q.Get("categoryId"), q.Get("language"), q.Get("cursor")
	for key, values := range q {
		if (key != "categoryId" && key != "language" && key != "cursor") || len(values) != 1 {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Consulta de versiones no válida.")
			return
		}
	}
	if (kind != "movie" && kind != "series") || !numericID(itemID) || categoryID != "" && !numericID(categoryID) || !validCatalogLanguage(language) || len(cursor) > 64 || cursor != "" && !validVersionCursor.MatchString(cursor) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Consulta de versiones no válida.")
		return
	}
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las versiones.")
		return
	}
	sess := requestSession(r)
	anchor, err := a.loadVersionAnchor(r.Context(), sess.User.ID, src.ID, kind, itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las versiones.")
		return
	}
	state := &versionCursorState{
		userID: sess.User.ID, sessionHash: fmt.Sprintf("%x", hashToken(sess.Token)), sourceID: src.ID,
		kind: kind, itemID: itemID, fingerprint: anchor.fingerprint, imdbID: anchor.imdbID,
		tmdbID: anchor.tmdbID, baseKey: anchor.baseKey,
		categoryID: categoryID, language: language, generation: anchor.generation,
		year: cloneYear(anchor.year), cutAt: time.Now().UTC(), expiresAt: time.Now().Add(iptvVersionsTTL),
	}
	if cursor != "" {
		state = a.versions.get(cursor)
		if state == nil || !a.matchesVersionCursor(state, sess, src.ID, kind, itemID, anchor, categoryID, language) {
			writeJSON(w, http.StatusOK, versionPage{Items: []CatalogItem{}, Status: "restart_required"})
			return
		}
		state.mu.Lock()
		defer state.mu.Unlock()
		if state.page != nil {
			if !a.revalidateVersionAnchor(r.Context(), sess, src.ID, kind, itemID, anchor) {
				writeJSON(w, http.StatusOK, versionPage{Items: []CatalogItem{}, Status: "restart_required"})
				return
			}
			writeJSON(w, http.StatusOK, state.page)
			return
		}
	}
	page, lastID, hasMore, err := a.queryVersionPage(r.Context(), sess.User.ID, src.ID, state, anchor)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las versiones.")
		return
	}
	if !a.revalidateVersionAnchor(r.Context(), sess, src.ID, kind, itemID, anchor) {
		writeJSON(w, http.StatusOK, versionPage{Items: []CatalogItem{}, Status: "restart_required"})
		return
	}
	if hasMore {
		nextCursor, tokenErr := randomToken(24)
		if tokenErr != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudieron continuar las versiones.")
			return
		}
		next := &versionCursorState{
			userID: state.userID, sessionHash: state.sessionHash, sourceID: state.sourceID,
			kind: state.kind, itemID: state.itemID, fingerprint: state.fingerprint,
			imdbID: state.imdbID, tmdbID: state.tmdbID, baseKey: state.baseKey,
			categoryID: state.categoryID, language: state.language,
			generation: state.generation, year: cloneYear(state.year), cutAt: state.cutAt,
			afterID: lastID, expiresAt: time.Now().Add(iptvVersionsTTL),
		}
		page.NextCursor = nextCursor
		a.versions.put(nextCursor, next)
	}
	if cursor != "" {
		state.page = &page
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) matchesVersionCursor(state *versionCursorState, sess session, sourceID, kind, itemID string, anchor versionAnchor, categoryID, language string) bool {
	return state.userID == sess.User.ID && subtle.ConstantTimeCompare([]byte(state.sessionHash), []byte(fmt.Sprintf("%x", hashToken(sess.Token)))) == 1 &&
		state.sourceID == sourceID && state.kind == kind && state.itemID == itemID && state.fingerprint == anchor.fingerprint &&
		state.imdbID == anchor.imdbID && state.tmdbID == anchor.tmdbID && state.baseKey == anchor.baseKey &&
		sameOptionalYear(state.year, anchor.year) && state.generation == anchor.generation && state.categoryID == categoryID && state.language == language && time.Now().Before(state.expiresAt)
}

func (a *API) loadVersionAnchor(ctx context.Context, userID, sourceID, kind, itemID string) (versionAnchor, error) {
	var state versionAnchor
	var hasImage bool
	var tmdbID *int64
	var providerIMDb *string
	err := a.cfg.DB.QueryRow(ctx, `SELECT s.active_generation,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL),e.release_year,e.tmdb_id,e.imdb_id,`+catalogGroupTitleSQL("e.title")+` FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$1 AND e.kind=$2 AND e.id=$3 AND s.active_generation>0`, sourceID, kind, itemID).Scan(&state.generation, &state.item.Title, &state.item.CategoryID, &state.item.Language, &state.item.ContainerExtension, &state.item.ContentKey, &hasImage, &state.year, &tmdbID, &providerIMDb, &state.baseKey)
	if err != nil {
		return versionAnchor{}, err
	}
	state.item.ID, state.item.Kind = itemID, kind
	if hasImage {
		state.item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/%s/%s", sourceID, kind, itemID)
	}
	state.fingerprint = metadataFingerprint(state.item.Title, state.year, tmdbID, providerIMDb)
	state.imdbID = ""
	if providerIMDb != nil && imdbIDPattern.MatchString(*providerIMDb) {
		state.imdbID = *providerIMDb
	}
	if tmdbID != nil && *tmdbID > 0 {
		state.tmdbID = *tmdbID
	}
	var resolvedIMDb *string
	var canonicalYear *int
	var canonicalID *int64
	err = a.cfg.DB.QueryRow(ctx, `SELECT imdb_id,canonical_year,canonical_id FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND item_id=$4 AND fingerprint=$5 AND status='resolved' AND external_ids_checked=true AND expires_at>now() ORDER BY checked_at DESC LIMIT 1`, userID, sourceID, kind, itemID, state.fingerprint).Scan(&resolvedIMDb, &canonicalYear, &canonicalID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return versionAnchor{}, err
	}
	if err == nil {
		yearCompatible := state.year == nil || canonicalYear == nil || *state.year == *canonicalYear
		imdbCompatible := providerIMDb == nil || (resolvedIMDb != nil && *resolvedIMDb == *providerIMDb)
		if yearCompatible && imdbCompatible && canonicalID != nil && *canonicalID > 0 {
			state.tmdbID = *canonicalID
		}
		if state.imdbID == "" && resolvedIMDb != nil && imdbIDPattern.MatchString(*resolvedIMDb) && yearCompatible {
			state.imdbID = *resolvedIMDb
			if canonicalYear != nil {
				state.year = canonicalYear
			}
		}
	}
	return state, nil
}

func (a *API) revalidateVersionAnchor(ctx context.Context, sess session, sourceID, kind, itemID string, previous versionAnchor) bool {
	if _, ok, err := a.private.sourceFor(ctx, sess, sourceID); err != nil || !ok {
		return false
	}
	current, err := a.loadVersionAnchor(ctx, sess.User.ID, sourceID, kind, itemID)
	return err == nil && current.generation == previous.generation && current.fingerprint == previous.fingerprint &&
		current.imdbID == previous.imdbID && current.tmdbID == previous.tmdbID && current.baseKey == previous.baseKey && sameOptionalYear(current.year, previous.year)
}

func (a *API) queryVersionPage(ctx context.Context, userID, sourceID string, state *versionCursorState, anchor versionAnchor) (versionPage, string, bool, error) {
	page := versionPage{Items: []CatalogItem{}, Status: "ready"}
	if anchor.tmdbID == 0 && anchor.imdbID == "" && anchor.baseKey == "" {
		if matchesVersionFilters(anchor.item, state.categoryID, state.language) {
			page.Items = append(page.Items, anchor.item)
		}
		page.Partial = true
		return page, "", false, nil
	}
	var yearArg any
	if anchor.year != nil {
		yearArg = *anchor.year
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH raw AS (
SELECT e.id,e.title,e.category_id,e.language,e.extension,e.content_key,(e.image_ciphertext IS NOT NULL) AS has_image,
       e.release_year,e.tmdb_id,e.imdb_id AS provider_imdb,r.fingerprint AS resolution_fingerprint,
       r.imdb_id AS resolution_imdb,r.canonical_year,r.canonical_id AS resolution_canonical,
       r.expires_at AS resolution_expires,(r.item_id IS NOT NULL) AS resolved
FROM source_catalog_entries e
LEFT JOIN tmdb_item_resolutions r ON r.user_id=$10 AND r.source_id=e.source_id AND r.kind=e.kind AND r.item_id=e.id
  AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now() AND r.checked_at<=$7
  AND r.fingerprint=`+unifiedFingerprintSQL+`
  AND (e.imdb_id IS NULL OR r.imdb_id IS NULL OR e.imdb_id=r.imdb_id)
  AND (e.release_year IS NULL OR r.canonical_year IS NULL OR e.release_year=r.canonical_year)
WHERE e.source_id=$1 AND e.generation=$2 AND e.kind=$3 AND e.id>$5
  AND ($8='' OR e.category_id=$8) AND ($9='' OR e.language=$9)
), candidates AS (
SELECT id,title,category_id,language,extension,content_key,has_image,release_year,tmdb_id,provider_imdb,
       resolution_fingerprint,resolution_imdb,canonical_year,resolution_expires,resolved
FROM raw
WHERE CASE
  WHEN $4::bigint > 0 THEN COALESCE(resolution_canonical,tmdb_id) = $4
  WHEN $11 <> '' THEN COALESCE(NULLIF(provider_imdb,''),resolution_imdb) = $11
  ELSE COALESCE(resolution_canonical,tmdb_id) IS NULL
   AND COALESCE(NULLIF(provider_imdb,''),resolution_imdb) IS NULL
   AND `+catalogGroupTitleSQL("raw.title")+` = $12
   AND COALESCE(release_year,-1) = COALESCE($13::integer,-1)
END
)
SELECT id,title,category_id,language,extension,content_key,has_image,release_year,tmdb_id,provider_imdb,
       resolution_fingerprint,resolution_imdb,canonical_year,resolution_expires,resolved
FROM candidates ORDER BY id LIMIT $6`, sourceID, state.generation, state.kind, anchor.tmdbID, state.afterID, iptvVersionsWindow, state.cutAt, state.categoryID, state.language, userID, anchor.imdbID, anchor.baseKey, yearArg)
	if err != nil {
		return page, "", false, err
	}
	defer rows.Close()
	candidates := make([]versionCandidate, 0, iptvVersionsWindow)
	for rows.Next() {
		var c versionCandidate
		if err := rows.Scan(&c.item.ID, &c.item.Title, &c.item.CategoryID, &c.item.Language, &c.item.ContainerExtension, &c.item.ContentKey, &c.hasImage, &c.releaseYear, &c.tmdbID, &c.providerIMDb, &c.fingerprint, &c.resolutionIMDb, &c.canonicalYear, &c.resolutionExpiresAt, &c.resolved); err != nil {
			return page, "", false, err
		}
		c.item.Kind = state.kind
		if c.hasImage {
			c.item.ImageURL = fmt.Sprintf("/api/v1/sources/%s/images/%s/%s", sourceID, state.kind, c.item.ID)
		}
		candidates = append(candidates, c)
	}
	if rows.Err() != nil {
		return page, "", false, rows.Err()
	}
	lastScanned := state.afterID
	// Version discovery is deliberately limited to identified or grouped IPTV
	// records; never imply full provider coverage while unidentified rows are omitted.
	partial := true
	lastReturnedIndex := -1
	for index, candidate := range candidates {
		lastScanned = candidate.item.ID
		if candidate.resolved {
			if !candidate.fingerprint.Valid || candidate.resolutionExpiresAt == nil || !time.Now().Before(*candidate.resolutionExpiresAt) || candidate.fingerprint.String != metadataFingerprint(candidate.item.Title, candidate.releaseYear, candidate.tmdbID, candidate.providerIMDb) {
				partial = true
				continue
			}
		}
		candidateYear := candidate.releaseYear
		if candidate.canonicalYear != nil {
			if candidateYear != nil && *candidateYear != *candidate.canonicalYear {
				partial = true
				continue
			}
			candidateYear = candidate.canonicalYear
		}
		if anchor.tmdbID == 0 && anchor.year != nil && candidateYear != nil && *anchor.year != *candidateYear {
			partial = true
			continue
		}
		page.Items = append(page.Items, candidate.item)
		lastReturnedIndex = index
		if len(page.Items) == iptvVersionsPageSize {
			lastScanned = candidate.item.ID
			break
		}
	}
	if len(candidates) == iptvVersionsWindow && len(page.Items) < iptvVersionsPageSize {
		partial = true
	}
	page.Partial = partial
	more := false
	if len(page.Items) == iptvVersionsPageSize {
		more = lastReturnedIndex < len(candidates)-1 || len(candidates) == iptvVersionsWindow
	} else {
		more = len(candidates) == iptvVersionsWindow
	}
	if more && lastScanned == state.afterID {
		return page, "", false, errors.New("version cursor failed to advance")
	}
	return page, lastScanned, more, nil
}

func matchesVersionFilters(item CatalogItem, categoryID, language string) bool {
	return (categoryID == "" || item.CategoryID == categoryID) && (language == "" || item.Language == language)
}

func cloneYear(year *int) *int {
	if year == nil {
		return nil
	}
	copy := *year
	return &copy
}

func sameOptionalYear(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
