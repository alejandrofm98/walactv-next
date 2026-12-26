package api

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func automaticPriorityKey(sourceID, kind, itemID string) string {
	return sourceID + "\x00" + kind + "\x00" + itemID
}

func (a *API) rememberAutomaticPriority(sourceID, kind, itemID string) {
	if sourceID == "" || kind == "" || itemID == "" {
		return
	}
	key := automaticPriorityKey(sourceID, kind, itemID)
	now := time.Now()
	a.autoPriorityMu.Lock()
	defer a.autoPriorityMu.Unlock()
	if a.autoPriority == nil {
		a.autoPriority = map[string]time.Time{}
	}
	if len(a.autoPriority) >= 2048 {
		for k, expires := range a.autoPriority {
			if !expires.After(now) {
				delete(a.autoPriority, k)
			}
		}
		if len(a.autoPriority) >= 4096 {
			return
		}
	}
	a.autoPriority[key] = now.Add(15 * time.Minute)
}

func (a *API) forgetAutomaticPriority(key string) {
	a.autoPriorityMu.Lock()
	delete(a.autoPriority, key)
	a.autoPriorityMu.Unlock()
}

func (a *API) prioritizedAutomaticIdentityKeys() [][3]string {
	a.autoPriorityMu.Lock()
	defer a.autoPriorityMu.Unlock()
	now := time.Now()
	keys := make([][3]string, 0, len(a.autoPriority))
	for key, expires := range a.autoPriority {
		if !expires.After(now) {
			delete(a.autoPriority, key)
			continue
		}
		parts := strings.SplitN(key, "\x00", 3)
		if len(parts) != 3 {
			delete(a.autoPriority, key)
			continue
		}
		keys = append(keys, [3]string{parts[0], parts[1], parts[2]})
		if len(keys) >= 512 {
			break
		}
	}
	return keys
}

// claimPrioritizedAutomaticIdentity claims a queued catalog identity referenced
// by viewing progress before the large generic backlog. The set is bounded and
// ephemeral; persisted queue rows remain the source of truth.
func (a *API) claimPrioritizedAutomaticIdentity(ctx context.Context, token string) (automaticIdentityClaim, error) {
	var claim automaticIdentityClaim
	keys := a.prioritizedAutomaticIdentityKeys()
	if len(keys) == 0 || a.cfg.DB == nil {
		return claim, pgx.ErrNoRows
	}
	sourceIDs := make([]string, len(keys))
	kinds := make([]string, len(keys))
	itemIDs := make([]string, len(keys))
	for i, key := range keys {
		sourceIDs[i], kinds[i], itemIDs[i] = key[0], key[1], key[2]
	}
	query := `WITH requested AS (
 SELECT * FROM unnest($2::text[],$3::text[],$4::text[]) AS r(source_id,kind,item_id)
), candidate AS (
 SELECT q.source_id,q.kind,q.item_id
 FROM requested r
 JOIN source_automatic_identity_queue q ON q.source_id=r.source_id AND q.kind=r.kind AND q.item_id=r.item_id
 JOIN source_catalog_state c ON c.source_id=q.source_id AND c.active_generation=q.generation
 WHERE (q.state='running' AND q.lease_expires_at<=now())
    OR (q.state='pending' AND q.next_attempt_at<=now())
    OR (q.state='complete' AND q.next_attempt_at<=now())
 ORDER BY CASE q.state WHEN 'running' THEN 0 WHEN 'pending' THEN 1 ELSE 2 END,q.next_attempt_at,q.source_id,q.kind,q.item_id
 FOR UPDATE OF q SKIP LOCKED LIMIT 1
)
UPDATE source_automatic_identity_queue q SET state='running',lease_token=$1,
 lease_expires_at=now()+interval '5 minutes',updated_at=now()
FROM candidate c,sources s WHERE q.source_id=c.source_id AND q.kind=c.kind AND q.item_id=c.item_id AND s.id=q.source_id
RETURNING s.user_id,q.source_id,q.kind,q.generation,q.item_id,q.title,q.release_year,q.tmdb_id,q.imdb_id`
	err := a.cfg.DB.QueryRow(ctx, query, token, sourceIDs, kinds, itemIDs).Scan(&claim.userID, &claim.sourceID, &claim.kind, &claim.generation, &claim.item.id, &claim.item.title, &claim.item.year, &claim.item.tmdb, &claim.item.imdb)
	if err != nil {
		return claim, err
	}
	claim.token = token
	claim.item.searchTitle, claim.item.searchYear, claim.item.yearConflict = prepareIdentitySearch(claim.item.title, claim.item.year)
	a.forgetAutomaticPriority(automaticPriorityKey(claim.sourceID, claim.kind, claim.item.id))
	return claim, nil
}

func identityResolutionStale(hasResolution bool, fingerprint, status, searchKey *string, expires *time.Time, external *bool, x identityCatalogRow, now time.Time) bool {
	if !hasResolution || fingerprint == nil || status == nil || expires == nil {
		return true
	}
	if *fingerprint != metadataFingerprint(x.title, x.year, x.tmdb, x.imdb) {
		return true
	}
	if !expires.After(now) {
		return true
	}
	desired := identityNormalizationKey(x)
	if searchKey == nil || *searchKey != desired {
		return true
	}
	if *status == "resolved" && (external == nil || !*external) {
		return true
	}
	return false
}

type automaticIdentityReset struct {
	sourceID, kind, itemID string
	generation             int64
}

func (a *API) resetAutomaticIdentityQueueRows(ctx context.Context, rows []automaticIdentityReset) {
	if len(rows) == 0 || a.cfg.DB == nil {
		return
	}
	sourceIDs := make([]string, len(rows))
	kinds := make([]string, len(rows))
	itemIDs := make([]string, len(rows))
	generations := make([]int64, len(rows))
	for i, row := range rows {
		sourceIDs[i], kinds[i], itemIDs[i], generations[i] = row.sourceID, row.kind, row.itemID, row.generation
	}
	_, _ = a.cfg.DB.Exec(ctx, `WITH req AS (
 SELECT * FROM unnest($1::text[],$2::text[],$3::text[],$4::bigint[]) AS r(source_id,kind,item_id,generation)
)
UPDATE source_automatic_identity_queue q
SET state='pending',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=now(),episode_scan_next_at=now(),episode_scan_token=NULL,episode_scan_expires_at=NULL,updated_at=now()
FROM req
WHERE q.source_id=req.source_id AND q.kind=req.kind AND q.item_id=req.item_id
 AND q.generation=req.generation AND q.state='complete'`, sourceIDs, kinds, itemIDs, generations)
}

// reconcileProgressIdentityQueue reconsiders completed decisions for titles
// referenced by Seguir viendo when the normalization signature changed, and
// queues those targets for priority claiming. Matching decisions are never
// reset, so deterministic negative results cannot loop.
func (a *API) reconcileProgressIdentityQueue(ctx context.Context) {
	if a.cfg.DB == nil {
		return
	}
	rows, err := a.cfg.DB.Query(ctx, `WITH refs AS (
 SELECT DISTINCT ON (uid,source_id,kind,item_id) uid,source_id,kind,item_id,generation,state,title,release_year,tmdb_id,imdb_id,
   fingerprint,status,search_key,expires_at,external_ids_checked,has_res,lease_expires_at
 FROM (
   SELECT p.user_id AS uid,q.source_id,q.kind,q.item_id,q.generation,q.state,
     e.title,e.release_year,e.tmdb_id,e.imdb_id,
     r.fingerprint,r.status,r.search_key,r.expires_at,r.external_ids_checked,(r.item_id IS NOT NULL) AS has_res,q.lease_expires_at
   FROM progress p
   JOIN sources s ON s.user_id=p.user_id
   JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
   JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='movie' AND e.content_key=p.content_key
   JOIN source_automatic_identity_queue q ON q.source_id=s.id AND q.kind='movie' AND q.item_id=e.id AND q.generation=cs.active_generation
   LEFT JOIN tmdb_item_resolutions r ON r.user_id=p.user_id AND r.source_id=s.id AND r.kind='movie' AND r.item_id=e.id
   WHERE p.kind='movie'
   UNION ALL
   SELECT p.user_id AS uid,q.source_id,q.kind,q.item_id,q.generation,q.state,
     e.title,e.release_year,e.tmdb_id,e.imdb_id,
     r.fingerprint,r.status,r.search_key,r.expires_at,r.external_ids_checked,(r.item_id IS NOT NULL) AS has_res,q.lease_expires_at
   FROM progress p
   JOIN sources s ON s.user_id=p.user_id
   JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
   JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation AND e.kind='series'
   JOIN source_automatic_identity_queue q ON q.source_id=s.id AND q.kind='series' AND q.item_id=e.id AND q.generation=cs.active_generation
   LEFT JOIN tmdb_item_resolutions r ON r.user_id=p.user_id AND r.source_id=s.id AND r.kind='series' AND r.item_id=e.id
   WHERE p.kind='episode' AND (
     EXISTS(SELECT 1 FROM source_catalogs c WHERE c.source_id=s.id AND c.catalog_key='episode-key:'||p.content_key AND c.payload->>'seriesId'=e.id)
     OR EXISTS(SELECT 1 FROM source_catalog_episodes se WHERE se.source_id=s.id AND se.generation=cs.active_generation AND se.content_key=p.content_key AND se.series_id=e.id)
   )
 ) all_refs
 ORDER BY uid,source_id,kind,item_id,state DESC
 ) SELECT source_id,kind,item_id,generation,state,title,release_year,tmdb_id,imdb_id,
   fingerprint,status,search_key,expires_at,external_ids_checked,has_res,lease_expires_at
 FROM refs`)
	if err != nil {
		return
	}
	defer rows.Close()
	now := time.Now()
	resets := []automaticIdentityReset{}
	for rows.Next() {
		var sourceID, kind, itemID, state, title string
		var generation int64
		var releaseYear *int
		var tmdbID *int64
		var imdbID, fingerprint, status, searchKey *string
		var expiresAt, leaseExpires *time.Time
		var external *bool
		var hasResolution bool
		if rows.Scan(&sourceID, &kind, &itemID, &generation, &state, &title, &releaseYear, &tmdbID, &imdbID,
			&fingerprint, &status, &searchKey, &expiresAt, &external, &hasResolution, &leaseExpires) != nil {
			continue
		}
		x := identityCatalogRow{id: itemID, title: title, year: releaseYear, tmdb: tmdbID, imdb: imdbID}
		x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(title, releaseYear)
		stale := identityResolutionStale(hasResolution, fingerprint, status, searchKey, expiresAt, external, x, now)
		switch {
		case state == "complete" && stale:
			resets = append(resets, automaticIdentityReset{sourceID: sourceID, kind: kind, itemID: itemID, generation: generation})
			a.rememberAutomaticPriority(sourceID, kind, itemID)
		case state == "pending":
			a.rememberAutomaticPriority(sourceID, kind, itemID)
		case state == "running" && (leaseExpires == nil || !leaseExpires.After(now)):
			a.rememberAutomaticPriority(sourceID, kind, itemID)
		}
	}
	rows.Close()
	a.resetAutomaticIdentityQueueRows(ctx, resets)
}

// prioritizeAutomaticIdentityForProgress promotes catalog rows matching the
// exact normalized title/year of visible Seguir viendo entries, including
// remote Trakt entries that are not present in the local progress table.
func (a *API) prioritizeAutomaticIdentityForProgress(ctx context.Context, userID string, items []map[string]any) {
	if a.cfg.DB == nil || ctx.Err() != nil {
		return
	}
	targets := make([]progressIdentityTarget, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		// Exact destinations already have a verified active catalog resolution and
		// do not need priority hints for future identity work.
		if status, _ := item["resolutionStatus"].(string); status == "exact" {
			if destination, ok := item["destination"].(map[string]any); ok && len(destination) > 0 {
				continue
			}
		}
		target, ok := progressIdentityTargetFor(item)
		if !ok {
			continue
		}
		key := target.kind + "\x00" + target.title
		if target.year != nil {
			key += "\x00" + strings.TrimSpace(strconv.Itoa(*target.year))
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		targets = append(targets, target)
		if len(targets) >= 24 {
			break
		}
	}
	now := time.Now()
	for _, target := range targets {
		if ctx.Err() != nil {
			return
		}
		rows, err := a.cfg.DB.Query(ctx, `WITH active_sources AS MATERIALIZED (
				SELECT s.id AS source_id,s.user_id,cs.active_generation AS generation
				FROM sources s
				JOIN source_catalog_state cs ON cs.source_id=s.id AND cs.active_generation>0
				WHERE s.user_id=$1
			)
			SELECT s.source_id,e.kind,e.id,e.title,e.release_year,e.tmdb_id,e.imdb_id,
				q.generation,q.state,q.lease_expires_at,
				r.fingerprint,r.status,r.search_key,r.expires_at,r.external_ids_checked,(r.item_id IS NOT NULL)
			FROM active_sources s
			JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.generation AND e.kind=$2 AND e.title_search LIKE '%'||$3||'%'
			JOIN source_automatic_identity_queue q ON q.source_id=s.source_id AND q.kind=e.kind AND q.item_id=e.id AND q.generation=s.generation
			LEFT JOIN tmdb_item_resolutions r ON r.user_id=s.user_id AND r.source_id=s.source_id AND r.kind=e.kind AND r.item_id=e.id
			ORDER BY CASE e.language WHEN 'es-es' THEN 0 WHEN 'es-419' THEN 1 WHEN 'es' THEN 2 WHEN 'und' THEN 3 ELSE 4 END,e.title_search,e.id,s.source_id
			LIMIT 100`, userID, target.kind, target.phrase)
		if err != nil {
			continue
		}
		resets := []automaticIdentityReset{}
		matched := 0
		for rows.Next() {
			var sourceID, kind, itemID, title, state string
			var generation int64
			var releaseYear *int
			var tmdbID *int64
			var imdbID, fingerprint, status, searchKey *string
			var expiresAt, leaseExpires *time.Time
			var external *bool
			var hasResolution bool
			if rows.Scan(&sourceID, &kind, &itemID, &title, &releaseYear, &tmdbID, &imdbID,
				&generation, &state, &leaseExpires,
				&fingerprint, &status, &searchKey, &expiresAt, &external, &hasResolution) != nil {
				continue
			}
			clean, year, conflict := prepareIdentitySearch(title, releaseYear)
			if conflict || clean != target.title {
				continue
			}
			if target.year != nil && (year == nil || *year != *target.year) {
				continue
			}
			x := identityCatalogRow{id: itemID, title: title, year: releaseYear, tmdb: tmdbID, imdb: imdbID, searchTitle: clean, searchYear: year, yearConflict: conflict}
			if state == "complete" && identityResolutionStale(hasResolution, fingerprint, status, searchKey, expiresAt, external, x, now) {
				resets = append(resets, automaticIdentityReset{sourceID: sourceID, kind: kind, itemID: itemID, generation: generation})
				a.rememberAutomaticPriority(sourceID, kind, itemID)
				matched++
			} else if state == "pending" || state == "running" && (leaseExpires == nil || !leaseExpires.After(now)) {
				a.rememberAutomaticPriority(sourceID, kind, itemID)
				matched++
			}
			if matched >= 8 {
				break
			}
		}
		rows.Close()
		a.resetAutomaticIdentityQueueRows(ctx, resets)
	}
}
