package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type automaticIdentityClaim struct {
	userID, sourceID, kind, token string
	generation                    int64
	item                          identityCatalogRow
}

type automaticIdentityKey struct {
	slot chan struct{}
	refs int
}

// Concurrent variants of the same search wait for the first decision so the
// existing resolution cache can serve subsequent entries in the same source.
func (a *API) acquireAutomaticIdentityKey(ctx context.Context, claim automaticIdentityClaim) (func(), error) {
	searchKey := identitySearchKey(claim.item)
	if searchKey == "" {
		return func() {}, nil
	}
	key := claim.kind + "\x00" + searchKey
	a.automaticKeysMu.Lock()
	if a.automaticKeys == nil {
		a.automaticKeys = make(map[string]*automaticIdentityKey)
	}
	entry := a.automaticKeys[key]
	if entry == nil {
		entry = &automaticIdentityKey{slot: make(chan struct{}, 1)}
		a.automaticKeys[key] = entry
	}
	entry.refs++
	a.automaticKeysMu.Unlock()
	releaseRef := func() {
		a.automaticKeysMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(a.automaticKeys, key)
		}
		a.automaticKeysMu.Unlock()
	}
	select {
	case entry.slot <- struct{}{}:
		return func() { <-entry.slot; releaseRef() }, nil
	case <-ctx.Done():
		releaseRef()
		return nil, ctx.Err()
	}
}

func (a *API) claimAutomaticIdentity(ctx context.Context) (automaticIdentityClaim, error) {
	return a.claimAutomaticIdentityPreferred(ctx, "")
}

func (a *API) claimAutomaticIdentityPreferred(ctx context.Context, preferred string) (automaticIdentityClaim, error) {
	var claim automaticIdentityClaim
	token, err := randomToken(24)
	if err != nil {
		return claim, err
	}
	claim.token = token
	if prioritized, err := a.claimPrioritizedAutomaticIdentity(ctx, token); err == nil {
		return prioritized, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return claim, err
	}
	// Separate fixed predicates let PostgreSQL use the partial due indexes even
	// with a large catalog. Expired leases are recovered before new work.
	queries := []struct{ predicate, order string }{
		{"q.state='running' AND q.lease_expires_at<=now()", "q.lease_expires_at"},
		{"q.state='pending' AND q.next_attempt_at<=now()", "q.next_attempt_at"},
		{"q.state='complete' AND q.next_attempt_at<=now()", "q.next_attempt_at"},
	}
	kinds := []string{""}
	if preferred == "movie" {
		kinds = []string{"movie", "series"}
	}
	if preferred == "series" {
		kinds = []string{"series", "movie"}
	}
	for _, kind := range kinds {
		for _, candidate := range queries {
			kindPredicate := ""
			if kind == "movie" {
				kindPredicate = " AND q.kind='movie'"
			}
			if kind == "series" {
				kindPredicate = " AND q.kind='series'"
			}
			query := `WITH candidate AS (
 SELECT q.source_id,q.kind,q.item_id FROM source_automatic_identity_queue q
 JOIN source_catalog_state c ON c.source_id=q.source_id AND c.active_generation=q.generation
 WHERE ` + candidate.predicate + kindPredicate + ` ORDER BY ` + candidate.order + `,q.source_id,q.kind,q.item_id
 FOR UPDATE OF q SKIP LOCKED LIMIT 1
)
UPDATE source_automatic_identity_queue q SET state='running',lease_token=$1,
 lease_expires_at=now()+interval '5 minutes',updated_at=now()
FROM candidate c,sources s WHERE q.source_id=c.source_id AND q.kind=c.kind AND q.item_id=c.item_id AND s.id=q.source_id
RETURNING s.user_id,q.source_id,q.kind,q.generation,q.item_id,q.title,q.release_year,q.tmdb_id,q.imdb_id`
			err = a.cfg.DB.QueryRow(ctx, query, token).Scan(&claim.userID, &claim.sourceID, &claim.kind, &claim.generation, &claim.item.id, &claim.item.title, &claim.item.year, &claim.item.tmdb, &claim.item.imdb)
			if err == nil {
				claim.item.searchTitle, claim.item.searchYear, claim.item.yearConflict = prepareIdentitySearch(claim.item.title, claim.item.year)
				return claim, nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return claim, err
			}
		}
	}
	return claim, pgx.ErrNoRows
}

func (a *API) automaticIdentityGuard(userID, sourceID, kind string, x identityCatalogRow, token string) func(context.Context) error {
	return func(ctx context.Context) error {
		var active bool
		err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_automatic_identity_queue q
 JOIN sources s ON s.id=q.source_id AND s.user_id=$1
 JOIN source_catalog_state c ON c.source_id=q.source_id AND c.active_generation=q.generation
 JOIN source_catalog_entries e ON e.source_id=q.source_id AND e.generation=q.generation AND e.kind=q.kind AND e.id=q.item_id
 WHERE q.source_id=$2 AND q.kind=$3 AND q.item_id=$4 AND q.state='running' AND q.lease_token=$5 AND q.lease_expires_at>now()
 AND e.title=$6 AND e.release_year IS NOT DISTINCT FROM $7 AND e.tmdb_id IS NOT DISTINCT FROM $8 AND e.imdb_id IS NOT DISTINCT FROM $9)`, userID, sourceID, kind, x.id, token, x.title, x.year, x.tmdb, x.imdb).Scan(&active)
		if err != nil {
			return err
		}
		if !active {
			return errIdentityConsentInactive
		}
		return nil
	}
}

func (a *API) saveAutomaticIdentityResolution(ctx context.Context, v metadataIdentity, x identityCatalogRow, status string, canonical *int64, imdb *string, year *int, preserveExpiry *time.Time, token string) (time.Time, error) {
	ttl := canonicalIdentityTTL
	if status != "resolved" {
		ttl = negativeResolutionTTL
	}
	var expires time.Time
	err := a.cfg.DB.QueryRow(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
SELECT $1,$2,$3,$4,$5,$6,$7,now(),COALESCE($17::timestamptz,now()+$8::interval),$9,$10,$11,$16
WHERE EXISTS (SELECT 1 FROM source_automatic_identity_queue q
 JOIN sources s ON s.id=q.source_id AND s.user_id=$1
 JOIN source_catalog_state c ON c.source_id=q.source_id AND c.active_generation=q.generation
 JOIN source_catalog_entries e ON e.source_id=q.source_id AND e.generation=q.generation AND e.kind=q.kind AND e.id=q.item_id
 WHERE q.source_id=$2 AND q.kind=$3 AND q.item_id=$4 AND q.state='running' AND q.lease_token=$12 AND q.lease_expires_at>now()
 AND e.title=$13 AND e.release_year IS NOT DISTINCT FROM $14 AND e.tmdb_id IS NOT DISTINCT FROM $15 AND e.imdb_id IS NOT DISTINCT FROM $18)
ON CONFLICT(user_id,source_id,kind,item_id) DO UPDATE SET fingerprint=EXCLUDED.fingerprint,status=EXCLUDED.status,canonical_id=EXCLUDED.canonical_id,checked_at=now(),expires_at=EXCLUDED.expires_at,imdb_id=EXCLUDED.imdb_id,canonical_year=EXCLUDED.canonical_year,search_key=EXCLUDED.search_key,external_ids_checked=EXCLUDED.external_ids_checked
RETURNING expires_at`, v.userID, v.sourceID, v.kind, v.itemID, v.fingerprint, status, canonical, fmt.Sprintf("%f seconds", ttl.Seconds()), imdb, year, v.searchKey, token, x.title, x.year, x.tmdb, status == "resolved", preserveExpiry, x.imdb).Scan(&expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, errIdentityConsentInactive
	}
	return expires, err
}

func (a *API) runAutomaticIdentityWorker(ctx context.Context, preferred string) {
	for ctx.Err() == nil {
		if strings.TrimSpace(a.cfg.TMDBToken) == "" || a.metadata.checkCooldown(ctx) {
			if !waitAutomaticWorker(ctx, 30*time.Second) {
				return
			}
			continue
		}
		claim, err := a.claimAutomaticIdentityPreferred(ctx, preferred)
		if err != nil {
			if !waitAutomaticWorker(ctx, 3*time.Second) {
				return
			}
			continue
		}
		workCtx, done := a.automaticWorkContext(ctx, claim.sourceID, claim.token)
		_ = a.processAutomaticIdentityClaim(workCtx, claim)
		done()
	}
}

func (a *API) processAutomaticIdentityClaim(ctx context.Context, claim automaticIdentityClaim) error {
	release, lockErr := a.acquireAutomaticIdentityKey(ctx, claim)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	result, reused := a.reuseAutomaticIdentity(ctx, claim)
	if !reused {
		result = a.enrichIdentityItem(ctx, claim.userID, claim.sourceID, claim.kind, claim.item, claim.generation, claim.token, nil)
		if result.err == nil {
			a.cacheAutomaticIdentity(ctx, claim, result)
		}
	}
	finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if result.err != nil {
		_, err := a.cfg.DB.Exec(finishCtx, `UPDATE source_automatic_identity_queue SET state='pending',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=now()+interval '5 minutes',updated_at=now() WHERE source_id=$1 AND kind=$2 AND item_id=$3 AND state='running' AND lease_token=$4`, claim.sourceID, claim.kind, claim.item.id, claim.token)
		if err != nil {
			return err
		}
		return result.err
	}
	expires := result.expiresAt
	if expires.IsZero() {
		expires = time.Now().Add(negativeResolutionTTL)
	}
	resolved := result.status == "resolved"
	tag, err := a.cfg.DB.Exec(finishCtx, `UPDATE source_automatic_identity_queue SET state='complete',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=$5,
		episode_scan_next_at=CASE WHEN kind='series' THEN CASE WHEN $6::boolean THEN now() ELSE now()+interval '24 hours' END ELSE episode_scan_next_at END,
		updated_at=now() WHERE source_id=$1 AND kind=$2 AND item_id=$3 AND state='running' AND lease_token=$4`, claim.sourceID, claim.kind, claim.item.id, claim.token, expires, resolved)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errIdentityConsentInactive
	}
	return nil
}

func (a *API) reuseAutomaticIdentity(ctx context.Context, claim automaticIdentityClaim) (identityWorkResult, bool) {
	var result identityWorkResult
	key := identitySearchKey(claim.item)
	if key == "" {
		return result, false
	}
	var status string
	var canonical *int64
	var imdb *string
	var year *int
	var expires time.Time
	err := a.cfg.DB.QueryRow(ctx, `SELECT status,canonical_id,imdb_id,canonical_year,expires_at FROM automatic_identity_cache WHERE kind=$1 AND search_key=$2 AND expires_at>now() AND (status<>'resolved' OR (canonical_year IS NOT NULL AND ($3::integer IS NULL OR canonical_year=$3)))`, claim.kind, key, claim.item.searchYear).Scan(&status, &canonical, &imdb, &year, &expires)
	if err != nil {
		return result, false
	}
	v := metadataIdentity{userID: claim.userID, sourceID: claim.sourceID, kind: claim.kind, itemID: claim.item.id, fingerprint: metadataFingerprint(claim.item.title, claim.item.year, claim.item.tmdb, claim.item.imdb), searchKey: key}
	_, err = a.saveAutomaticIdentityResolution(ctx, v, claim.item, status, canonical, imdb, year, &expires, claim.token)
	result = identityWorkResult{x: claim.item, status: status, canonicalID: canonical, imdbID: imdb, canonicalYear: year, searchKey: key, expiresAt: expires, err: err}
	return result, true
}

func (a *API) cacheAutomaticIdentity(ctx context.Context, claim automaticIdentityClaim, result identityWorkResult) {
	key := identitySearchKey(claim.item)
	if key == "" || result.searchKey != key || result.expiresAt.IsZero() || (result.status == "resolved" && (result.canonicalID == nil || result.canonicalYear == nil)) {
		return
	}
	_, _ = a.cfg.DB.Exec(ctx, `INSERT INTO automatic_identity_cache(kind,search_key,status,canonical_id,imdb_id,canonical_year,expires_at)
SELECT $1,$2,$3,$4,$5,$6,$7 WHERE EXISTS(SELECT 1 FROM source_automatic_identity_queue q JOIN sources s ON s.id=q.source_id AND s.user_id=$8 JOIN source_catalog_state cs ON cs.source_id=q.source_id AND cs.active_generation=q.generation WHERE q.source_id=$9 AND q.kind=$1 AND q.item_id=$10 AND q.state='running' AND q.lease_token=$11 AND q.lease_expires_at>now())
ON CONFLICT(kind,search_key) DO UPDATE SET status=EXCLUDED.status,canonical_id=EXCLUDED.canonical_id,imdb_id=EXCLUDED.imdb_id,canonical_year=EXCLUDED.canonical_year,expires_at=EXCLUDED.expires_at`, claim.kind, key, result.status, result.canonicalID, result.imdbID, result.canonicalYear, result.expiresAt, claim.userID, claim.sourceID, claim.item.id, claim.token)
}

func waitAutomaticWorker(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
