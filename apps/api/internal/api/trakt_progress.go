package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

var errTraktProgressNotSelected = errors.New("Trakt is not the selected progress source")
var errTraktLocalStore = errors.New("Trakt progress local store unavailable")

type traktProgressIDs struct {
	IMDb string `json:"imdb"`
	TMDB int64  `json:"tmdb"`
}

type traktProgressMovie struct {
	Title   string           `json:"title"`
	Year    *int             `json:"year"`
	Runtime int              `json:"runtime"`
	IDs     traktProgressIDs `json:"ids"`
}

type traktProgressShow struct {
	Title string           `json:"title"`
	Year  *int             `json:"year"`
	IDs   traktProgressIDs `json:"ids"`
}

type traktProgressEpisode struct {
	Title   string           `json:"title"`
	Season  int              `json:"season"`
	Number  int              `json:"number"`
	Runtime int              `json:"runtime"`
	IDs     traktProgressIDs `json:"ids"`
}

type traktPlaybackRecord struct {
	ID       int64                 `json:"id"`
	Progress float64               `json:"progress"`
	PausedAt string                `json:"paused_at"`
	Movie    *traktProgressMovie   `json:"movie"`
	Show     *traktProgressShow    `json:"show"`
	Episode  *traktProgressEpisode `json:"episode"`
}

type traktProgressMatch struct {
	contentKey  string
	title       string
	searchTitle string
	identity    *traktMediaIdentity
	duration    float64
	ambiguous   bool
}

func (a *API) traktProgress(ctx context.Context, userID string) ([]map[string]any, int, error) {
	lock := a.traktUserLock(userID)
	lock.Lock()
	var selected bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT progress_source='trakt' AND EXISTS(SELECT 1 FROM trakt_accounts WHERE user_id=$1) FROM users WHERE id=$1`, userID).Scan(&selected); err != nil {
		lock.Unlock()
		return nil, 0, fmt.Errorf("%w: %v", errTraktLocalStore, err)
	}
	if !selected {
		lock.Unlock()
		return nil, 0, errTraktProgressNotSelected
	}
	token, err := a.traktAccessToken(ctx, userID)
	var remote []traktPlaybackRecord
	if err == nil && token != "" {
		status, response, callErr := a.traktCallWithAuthRetry(ctx, userID, http.MethodGet, "/sync/playback", nil, token, &remote)
		if callErr != nil {
			if !isTraktAuthRefreshError(callErr) {
				healthState, cause := classifyTraktHealth(status, response, callErr)
				a.observeTraktHealth(userID, healthState, cause)
			}
			err = callErr
		} else {
			a.observeTraktHealth(userID, "healthy", "none")
		}
	}
	lock.Unlock()
	if err != nil || token == "" {
		return nil, 0, fmt.Errorf("Trakt playback request failed")
	}

	items := make([]map[string]any, 0, len(remote))
	seen := map[string]bool{}
	seenProgress := map[string]bool{}
	unmatched := 0
	for _, record := range remote {
		if math.IsNaN(record.Progress) || math.IsInf(record.Progress, 0) || record.Progress <= 0 || record.Progress >= 100 {
			unmatched++
			continue
		}
		var match traktProgressMatch
		var keys []string
		var progressTitle, searchTitle, identityTitle, kind string
		var duration float64
		var identityYear *int
		season, episode := 0, 0
		matched := false
		resolutionStatus := "unavailable"
		if record.Movie != nil {
			kind = "movie"
			match, err = a.matchTraktMovieProgress(ctx, userID, record.Movie.IDs)
			if err != nil {
				return nil, unmatched, fmt.Errorf("%w: %v", errTraktLocalStore, err)
			}
			keys = traktPlaybackIdentityKeys(kind, record.Movie.IDs, 0, 0)
			progressTitle = strings.TrimSpace(record.Movie.Title)
			if progressTitle == "" {
				progressTitle = match.title
			}
			searchTitle = match.searchTitle
			identityTitle = record.Movie.Title
			identityYear = record.Movie.Year
			duration = match.duration
			if duration <= 0 && record.Movie.Runtime > 0 {
				duration = float64(record.Movie.Runtime * 60)
			}
			if match.identity != nil && match.contentKey != "" {
				keys = mergeTraktProgressKeys(keys, traktIdentityKeys(match.identity))
				matched = true
				resolutionStatus = "exact"
			} else if match.ambiguous {
				resolutionStatus = "ambiguous"
			}
			if searchTitle == "" {
				searchTitle = progressTitle
			}
		} else if record.Episode != nil && record.Show != nil && record.Episode.Season >= 0 && record.Episode.Number > 0 {
			kind = "episode"
			season, episode = record.Episode.Season, record.Episode.Number
			match, err = a.matchTraktEpisodeProgress(ctx, userID, record.Show.IDs, record.Episode.Season, record.Episode.Number)
			if err != nil {
				return nil, unmatched, fmt.Errorf("%w: %v", errTraktLocalStore, err)
			}
			keys = traktPlaybackIdentityKeys(kind, record.Show.IDs, season, episode)
			showTitle := strings.TrimSpace(record.Show.Title)
			if showTitle == "" {
				showTitle = match.searchTitle
			}
			episodeTitle := strings.TrimSpace(record.Episode.Title)
			progressTitle = fmt.Sprintf("%s · T%02dE%02d", showTitle, record.Episode.Season, record.Episode.Number)
			if episodeTitle != "" {
				progressTitle += " · " + episodeTitle
			}
			searchTitle = match.searchTitle
			if searchTitle == "" {
				searchTitle = showTitle
			}
			identityTitle = record.Show.Title
			identityYear = record.Show.Year
			duration = match.duration
			if duration <= 0 && record.Episode.Runtime > 0 {
				duration = float64(record.Episode.Runtime * 60)
			}
			if match.identity != nil && match.contentKey != "" {
				keys = mergeTraktProgressKeys(keys, traktIdentityKeys(match.identity))
				matched = true
				resolutionStatus = "exact"
			} else if match.ambiguous {
				resolutionStatus = "ambiguous"
			}
		} else {
			unmatched++
			continue
		}
		if strings.TrimSpace(identityTitle) == "" {
			identityTitle = progressTitle
		}
		progressID := traktProgressID(kind, keys, identityTitle, identityYear, season, episode)
		duplicate := false
		for _, key := range keys {
			if seen[key] {
				duplicate = true
				break
			}
		}
		if duplicate || seenProgress[progressID] {
			continue
		}
		for _, key := range keys {
			seen[key] = true
		}
		seenProgress[progressID] = true
		if !matched {
			unmatched++
		}
		position := duration * record.Progress / 100
		if position > duration && duration > 0 {
			position = duration
		}
		updatedAt := time.Now().UTC()
		updatedAtKnown := false
		if parsed, parseErr := time.Parse(time.RFC3339Nano, record.PausedAt); parseErr == nil {
			updatedAt = parsed.UTC()
			updatedAtKnown = true
		}
		progressItem := map[string]any{
			"progressId":       progressID,
			"contentKey":       match.contentKey,
			"title":            progressTitle,
			"catalogTitle":     searchTitle,
			"kind":             kind,
			"positionSeconds":  position,
			"durationSeconds":  duration,
			"progressPercent":  record.Progress,
			"identityKeys":     keys,
			"resolutionStatus": resolutionStatus,
			"updatedAt":        updatedAt,
			"_updatedAtKnown":  updatedAtKnown,
		}
		if identityYear != nil {
			progressItem["_presentationYear"] = *identityYear
		}
		items = append(items, progressItem)
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, _ := items[i]["updatedAt"].(time.Time)
		right, _ := items[j]["updatedAt"].(time.Time)
		return left.After(right)
	})
	return items, unmatched, nil
}

func traktPlaybackIdentityKeys(kind string, ids traktProgressIDs, season, episode int) []string {
	suffix := ""
	if kind == "episode" {
		suffix = fmt.Sprintf(":s%02de%02d", season, episode)
	}
	keys := make([]string, 0, 2)
	if imdbPattern.MatchString(ids.IMDb) {
		keys = append(keys, "imdb:"+ids.IMDb+suffix)
	}
	if ids.TMDB > 0 {
		keys = append(keys, "tmdb:"+strconv.FormatInt(ids.TMDB, 10)+suffix)
	}
	return keys
}

func mergeTraktProgressKeys(groups ...[]string) []string {
	merged := make([]string, 0, 4)
	seen := make(map[string]bool, 4)
	for _, group := range groups {
		for _, key := range group {
			if key != "" && !seen[key] {
				merged = append(merged, key)
				seen[key] = true
			}
		}
	}
	return merged
}

func traktProgressID(kind string, keys []string, title string, year *int, season, episode int) string {
	if len(keys) > 0 {
		return kind + ":" + keys[0]
	}
	identity := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(title)), " "))
	if year != nil {
		identity += ":" + strconv.Itoa(*year)
	}
	if kind == "episode" {
		identity += fmt.Sprintf(":s%02de%02d", season, episode)
	}
	return kind + ":title:" + identity
}

func (a *API) matchTraktMovieProgress(ctx context.Context, userID string, ids traktProgressIDs) (traktProgressMatch, error) {
	var out traktProgressMatch
	if !imdbPattern.MatchString(ids.IMDb) {
		ids.IMDb = ""
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH matching_resolutions AS MATERIALIZED (
	SELECT r.source_id,r.item_id,r.fingerprint,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,
		cs.active_generation AS generation
	FROM tmdb_item_resolutions r
	JOIN sources s ON s.id=r.source_id AND s.user_id=$1
	JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
	WHERE r.user_id=$1 AND r.kind='movie' AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
		AND (($2<>'' AND r.imdb_id=$2) OR ($3::bigint>0 AND r.canonical_id=$3))
),
provider_matches AS MATERIALIZED (
	SELECT e.source_id,cs.active_generation AS generation,e.id AS item_id
	FROM sources s
	JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
	JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='movie' AND e.imdb_id=$2
	WHERE s.user_id=$1 AND $2<>''
),
candidates AS (
	SELECT e.content_key,e.title,e.language,e.release_year,e.tmdb_id,e.imdb_id,
		mr.fingerprint,mr.canonical_id,mr.imdb_id AS resolved_imdb_id,mr.canonical_year,mr.expires_at,
		COALESCE(p.duration_seconds,0) AS local_duration,COALESCE((mc.payload->>'runtime')::integer,0) AS cached_runtime,
		e.title_search,e.id AS entry_id
	FROM matching_resolutions mr
	JOIN source_catalog_entries e ON e.source_id=mr.source_id AND e.generation=mr.generation AND e.kind='movie' AND e.id=mr.item_id
	LEFT JOIN progress p ON p.user_id=$1 AND p.content_key=e.content_key
	LEFT JOIN tmdb_metadata_cache mc ON mc.kind='movie' AND mc.canonical_id=mr.canonical_id AND mc.language='es-ES'
	UNION ALL
	SELECT e.content_key,e.title,e.language,e.release_year,e.tmdb_id,e.imdb_id,
		NULL::text,NULL::bigint,NULL::text,NULL::integer,NULL::timestamptz,
		COALESCE(p.duration_seconds,0),0,e.title_search,e.id
	FROM provider_matches pm
	JOIN source_catalog_entries e ON e.source_id=pm.source_id AND e.generation=pm.generation AND e.kind='movie' AND e.id=pm.item_id
	LEFT JOIN progress p ON p.user_id=$1 AND p.content_key=e.content_key
	WHERE NOT EXISTS (SELECT 1 FROM matching_resolutions mr WHERE mr.source_id=pm.source_id AND mr.item_id=pm.item_id)
)
SELECT content_key,title,language,release_year,tmdb_id,imdb_id,fingerprint,canonical_id,resolved_imdb_id,canonical_year,expires_at,local_duration,cached_runtime
FROM candidates
ORDER BY CASE language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 WHEN 'und' THEN 3 ELSE 4 END,title_search,entry_id
LIMIT 100`, userID, ids.IMDb, ids.TMDB)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	now := time.Now()
	var candidate *traktProgressMatch
	for rows.Next() {
		var contentKey, title, language string
		var year *int
		var providerTMDB *int64
		var providerIMDb *string
		var fingerprint sql.NullString
		var canonicalID *int64
		var resolvedIMDb *string
		var canonicalYear *int
		var expiresAt *time.Time
		var localDuration float64
		var cachedRuntime int
		if err := rows.Scan(&contentKey, &title, &language, &year, &providerTMDB, &providerIMDb, &fingerprint, &canonicalID, &resolvedIMDb, &canonicalYear, &expiresAt, &localDuration, &cachedRuntime); err != nil {
			return out, err
		}
		resolutionOK := currentTraktResolution(fingerprint, canonicalID, canonicalYear, expiresAt, title, year, providerTMDB, providerIMDb, now)
		providerMatch := ids.IMDb != "" && providerIMDb != nil && *providerIMDb == ids.IMDb
		resolutionMatch := resolutionOK && (ids.IMDb != "" && resolvedIMDb != nil && *resolvedIMDb == ids.IMDb || ids.TMDB > 0 && canonicalID != nil && *canonicalID == ids.TMDB)
		if !providerMatch && !resolutionMatch {
			continue
		}
		identityIMDb := ""
		if resolutionOK && resolvedIMDb != nil && imdbPattern.MatchString(*resolvedIMDb) {
			identityIMDb = *resolvedIMDb
		} else if providerIMDb != nil && imdbPattern.MatchString(*providerIMDb) {
			identityIMDb = *providerIMDb
		}
		var identityTMDB *int64
		if resolutionOK {
			identityTMDB = canonicalID
		}
		if identityIMDb == "" && identityTMDB == nil {
			continue
		}
		duration := localDuration
		if duration <= 0 && resolutionOK && cachedRuntime > 0 {
			duration = float64(cachedRuntime * 60)
		}
		matched := traktProgressMatch{contentKey: contentKey, title: title, searchTitle: title, identity: &traktMediaIdentity{Kind: "movie", Title: title, Year: year, IMDbID: identityIMDb, TMDBID: identityTMDB}, duration: duration}
		if candidate == nil {
			candidate = &matched
			continue
		}
		if candidate.contentKey != contentKey && !sameTraktWork(candidate.identity, matched.identity) {
			return traktProgressMatch{ambiguous: true}, nil
		}
		// Multiple IPTV versions of the same verified work are not ambiguous:
		// rows are ordered by preferred language and the first one is used.
	}
	if rows.Err() != nil {
		return out, rows.Err()
	}
	if candidate != nil {
		return *candidate, nil
	}
	return out, nil
}

func (a *API) matchTraktEpisodeProgress(ctx context.Context, userID string, ids traktProgressIDs, season, episode int) (traktProgressMatch, error) {
	var out traktProgressMatch
	if !imdbPattern.MatchString(ids.IMDb) {
		ids.IMDb = ""
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH matching_series AS MATERIALIZED (
	SELECT r.source_id,r.item_id,r.fingerprint,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,
		cs.active_generation AS generation,s.account_key
	FROM tmdb_item_resolutions r
	JOIN sources s ON s.id=r.source_id AND s.user_id=$1
	JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
	WHERE r.user_id=$1 AND r.kind='series' AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
		AND (($3::bigint>0 AND r.canonical_id=$3) OR ($2<>'' AND r.imdb_id=$2))
)
SELECT r.account_key,e.title,e.release_year,e.tmdb_id,e.imdb_id,
	r.fingerprint,r.canonical_id,r.imdb_id,r.canonical_year,r.expires_at,
	ep.episode_item_id,ep.season_number,ep.episode_number
FROM matching_series r
JOIN source_catalog_entries e ON e.source_id=r.source_id AND e.generation=r.generation AND e.kind='series' AND e.id=r.item_id
JOIN tmdb_episode_resolutions ep ON ep.user_id=$1 AND ep.source_id=r.source_id AND ep.series_item_id=r.item_id
	AND ep.parent_fingerprint=r.fingerprint AND ep.tmdb_series_id=r.canonical_id
	AND ep.season_number=$4 AND ep.episode_number=$5 AND ep.state<>'paused'
	AND `+activeEpisodeResolutionCondition("ep", "r.source_id", "r.item_id", "ep.episode_item_id", "r.generation")+`
ORDER BY CASE e.language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 WHEN 'und' THEN 3 ELSE 4 END,e.title_search,e.id
LIMIT 100`, userID, ids.IMDb, ids.TMDB, season, episode)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	now := time.Now()
	var candidate *traktProgressMatch
	for rows.Next() {
		var accountKey, title string
		var year *int
		var providerTMDB *int64
		var providerIMDb *string
		var fingerprint sql.NullString
		var canonicalID *int64
		var resolvedIMDb *string
		var canonicalYear *int
		var expiresAt *time.Time
		var episodeID string
		var mappedSeason, mappedEpisode int
		if err := rows.Scan(&accountKey, &title, &year, &providerTMDB, &providerIMDb, &fingerprint, &canonicalID, &resolvedIMDb, &canonicalYear, &expiresAt, &episodeID, &mappedSeason, &mappedEpisode); err != nil {
			return out, err
		}
		if !numericID(episodeID) || mappedSeason != season || mappedEpisode != episode {
			continue
		}
		if !currentTraktResolution(fingerprint, canonicalID, canonicalYear, expiresAt, title, year, providerTMDB, providerIMDb, now) {
			continue
		}
		identityIMDb := ""
		if resolvedIMDb != nil && imdbPattern.MatchString(*resolvedIMDb) {
			identityIMDb = *resolvedIMDb
		} else if providerIMDb != nil && imdbPattern.MatchString(*providerIMDb) {
			identityIMDb = *providerIMDb
		}
		if identityIMDb == "" && canonicalID == nil {
			continue
		}
		key := stableContentKey(a.cfg.IdentityKey, accountKey, "episode", episodeID)
		identity := &traktMediaIdentity{Kind: "episode", Title: title, Year: year, IMDbID: identityIMDb, TMDBID: canonicalID, Season: season, Episode: episode}
		matched := traktProgressMatch{contentKey: key, title: title, searchTitle: title, identity: identity}
		if candidate == nil {
			candidate = &matched
			continue
		}
		if candidate.contentKey != key && !sameTraktWork(candidate.identity, matched.identity) {
			return traktProgressMatch{ambiguous: true}, nil
		}
		// Alternate series/episode versions with the same verified identity are
		// preferred deterministically by the query order, not treated as ambiguous.
	}
	if rows.Err() != nil {
		return out, rows.Err()
	}
	if candidate != nil {
		return *candidate, nil
	}
	return out, nil
}

// sameTraktWork reports whether two matched identities describe the same
// external work. Missing IDs are treated as unknown; only contradictory
// non-empty IDs make the match ambiguous.
func sameTraktWork(a, b *traktMediaIdentity) bool {
	if a == nil || b == nil {
		return true
	}
	if a.IMDbID != "" && b.IMDbID != "" && a.IMDbID != b.IMDbID {
		return false
	}
	if a.TMDBID != nil && b.TMDBID != nil && *a.TMDBID != *b.TMDBID {
		return false
	}
	return true
}

func currentTraktResolution(fingerprint sql.NullString, canonicalID *int64, canonicalYear *int, expiresAt *time.Time, title string, year *int, providerTMDB *int64, providerIMDb *string, now time.Time) bool {
	if !fingerprint.Valid || canonicalID == nil || *canonicalID < 1 || expiresAt == nil || !expiresAt.After(now) {
		return false
	}
	if fingerprint.String != metadataFingerprint(title, year, providerTMDB, providerIMDb) {
		return false
	}
	return year == nil || canonicalYear == nil || *year == *canonicalYear
}

func traktIdentityKeys(identity *traktMediaIdentity) []string {
	if identity == nil {
		return nil
	}
	suffix := ""
	if identity.Kind == "episode" {
		suffix = fmt.Sprintf(":s%02de%02d", identity.Season, identity.Episode)
	}
	keys := make([]string, 0, 2)
	if imdbPattern.MatchString(identity.IMDbID) {
		keys = append(keys, "imdb:"+identity.IMDbID+suffix)
	}
	if identity.TMDBID != nil && *identity.TMDBID > 0 {
		keys = append(keys, "tmdb:"+strconv.FormatInt(*identity.TMDBID, 10)+suffix)
	}
	return keys
}
