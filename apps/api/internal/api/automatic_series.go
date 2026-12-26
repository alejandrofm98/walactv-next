package api

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type automaticSeriesClaim struct {
	userID, sourceID, seriesID, token, parentFingerprint string
	canonicalID                                          int64
}

func (a *API) claimAutomaticSeries(ctx context.Context) (automaticSeriesClaim, error) {
	var c automaticSeriesClaim
	token, err := randomToken(24)
	if err != nil {
		return c, err
	}
	c.token = token
	err = a.cfg.DB.QueryRow(ctx, `WITH candidate AS MATERIALIZED (
 SELECT q.source_id,q.kind,q.item_id,s.user_id,r.fingerprint,r.canonical_id
 FROM source_automatic_identity_queue q
 JOIN source_catalog_state cs ON cs.source_id=q.source_id AND cs.active_generation=q.generation
 JOIN tmdb_item_resolutions r ON r.source_id=q.source_id AND r.kind=q.kind AND r.item_id=q.item_id
 JOIN sources s ON s.id=q.source_id AND s.user_id=r.user_id
 WHERE q.kind='series' AND q.state='complete' AND q.episode_scan_next_at<=now()
 AND (q.episode_scan_token IS NULL OR q.episode_scan_expires_at<=now())
 AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id IS NOT NULL AND r.expires_at>now()
 ORDER BY q.episode_scan_next_at,q.source_id,q.kind,q.item_id
 FOR UPDATE OF q SKIP LOCKED LIMIT 1
)
UPDATE source_automatic_identity_queue q SET episode_scan_token=$1,episode_scan_expires_at=now()+interval '5 minutes'
FROM candidate x
WHERE q.source_id=x.source_id AND q.kind=x.kind AND q.item_id=x.item_id
RETURNING x.user_id,q.source_id,q.item_id,x.fingerprint,x.canonical_id`, token).Scan(&c.userID, &c.sourceID, &c.seriesID, &c.parentFingerprint, &c.canonicalID)
	return c, err
}

// Unresolved or ambiguous series identities cannot map episodes to TMDB. Leaving
// them due makes the scanner probe every one on each poll, so defer them until a
// later identity refresh resolves them.
func (a *API) deferUnresolvedSeriesEpisodeScans(ctx context.Context) {
	if a.cfg.DB == nil {
		return
	}
	_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_automatic_identity_queue q
 SET episode_scan_next_at=now()+interval '24 hours'
 WHERE q.kind='series' AND q.state='complete' AND q.episode_scan_next_at<=now()
 AND EXISTS (SELECT 1 FROM source_catalog_state cs WHERE cs.source_id=q.source_id AND cs.active_generation=q.generation)
 AND NOT EXISTS (
  SELECT 1 FROM tmdb_item_resolutions r
  WHERE r.source_id=q.source_id AND r.kind='series' AND r.item_id=q.item_id
  AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id IS NOT NULL AND r.expires_at>now()
 )`)
}

func (a *API) runAutomaticSeriesScanner(ctx context.Context) {
	cleanupCtx, cleanupCancel := context.WithTimeout(ctx, 15*time.Second)
	a.deferUnresolvedSeriesEpisodeScans(cleanupCtx)
	cleanupCancel()
	for ctx.Err() == nil {
		claim, err := a.claimAutomaticSeries(ctx)
		if err != nil {
			if !waitAutomaticWorker(ctx, 3*time.Second) {
				return
			}
			continue
		}
		workCtx, done := a.automaticWorkContext(ctx, claim.sourceID, claim.token)
		_ = a.processAutomaticSeries(workCtx, claim)
		done()
	}
}

func (a *API) processAutomaticSeries(ctx context.Context, c automaticSeriesClaim) error {
	workCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	src, err := a.private.loadSource(workCtx, c.userID, c.sourceID, time.Now().Add(time.Hour))
	if err == nil && src == nil {
		err = errSourceRemoved
	}
	if err == nil {
		var release func()
		var acquired bool
		release, acquired = a.private.acquireCatalogAccount(workCtx, src.Fingerprint)
		if !acquired {
			err = workCtx.Err()
		} else {
			var active bool
			err = a.cfg.DB.QueryRow(workCtx, `SELECT EXISTS(SELECT 1 FROM source_automatic_identity_queue q JOIN sources s ON s.id=q.source_id AND s.user_id=$1 WHERE q.source_id=$2 AND q.kind='series' AND q.item_id=$3 AND q.state='complete' AND q.episode_scan_token=$4 AND q.episode_scan_expires_at>now())`, c.userID, c.sourceID, c.seriesID, c.token).Scan(&active)
			if err == nil && !active {
				err = errSourceRemoved
			}
			if err == nil {
				var episodes []Episode
				if src.isM3U() {
					data, loadErr := a.private.m3uEpisodes(workCtx, src, c.seriesID)
					err = loadErr
					if err == nil {
						episodes = data.episodes[c.seriesID]
					}
				} else {
					var payload map[string]any
					payload, err = a.private.sourceProviderCall(workCtx, src, "get_series_info", url.Values{"series_id": {c.seriesID}})
					if err == nil && !validAutomaticEpisodesPayload(payload) {
						err = errCatalogMalformed
					}
					if err == nil {
						episodes = parseEpisodes(payload, src.AccountKey, a.cfg.IdentityKey)
					}
				}
				if err == nil {
					if len(episodes) == 0 {
						err = errCatalog
					} else {
						err = a.saveAutomaticSeriesEpisodes(workCtx, c, episodes)
					}
				}
			}
			release()
		}
	}
	if err != nil {
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer finishCancel()
		_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE source_automatic_identity_queue SET episode_scan_token=NULL,episode_scan_expires_at=NULL,episode_scan_next_at=now()+interval '4 hours' WHERE source_id=$1 AND kind='series' AND item_id=$2 AND episode_scan_token=$3`, c.sourceID, c.seriesID, c.token)
	}
	return err
}

// Do not remove previously known episodes when the provider returns a
// malformed or partially decoded season list.
func validAutomaticEpisodesPayload(payload map[string]any) bool {
	seasons, ok := payload["episodes"].(map[string]any)
	if !ok || len(seasons) == 0 {
		return false
	}
	count := 0
	for key, value := range seasons {
		season, err := strconv.Atoi(key)
		if err != nil || season < 0 || season > 99 {
			return false
		}
		rows, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range rows {
			row, ok := item.(map[string]any)
			if !ok || !numericID(toString(row["id"])) || strings.TrimSpace(toString(row["title"])) == "" {
				return false
			}
			count++
		}
	}
	return count > 0
}

func (a *API) saveAutomaticSeriesEpisodes(ctx context.Context, c automaticSeriesClaim, episodes []Episode) error {
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	// Catalog publication locks the source before queue rows. Keep the same
	// order before inserting episode rows whose foreign key locks the source.
	var lockedSource string
	if err = tx.QueryRow(ctx, `SELECT id FROM sources WHERE id=$1 AND user_id=$2 FOR KEY SHARE`, c.sourceID, c.userID).Scan(&lockedSource); err != nil {
		return err
	}
	var generation int64
	var title, accountKey string
	var year *int
	var tmdb *int64
	var imdb *string
	err = tx.QueryRow(ctx, `SELECT q.generation,q.title,q.release_year,q.tmdb_id,q.imdb_id,s.account_key
FROM source_automatic_identity_queue q JOIN sources s ON s.id=q.source_id AND s.user_id=$1
JOIN source_catalog_state cs ON cs.source_id=q.source_id AND cs.active_generation=q.generation
JOIN tmdb_item_resolutions r ON r.user_id=s.user_id AND r.source_id=q.source_id AND r.kind=q.kind AND r.item_id=q.item_id
WHERE q.source_id=$2 AND q.kind='series' AND q.item_id=$3 AND q.state='complete' AND q.episode_scan_token=$4 AND q.episode_scan_expires_at>now()
AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id=$5 AND r.fingerprint=$6 AND r.expires_at>now() FOR UPDATE OF q`, c.userID, c.sourceID, c.seriesID, c.token, c.canonicalID, c.parentFingerprint).Scan(&generation, &title, &year, &tmdb, &imdb, &accountKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return errIdentityConsentInactive
	}
	if err != nil {
		return err
	}
	if metadataFingerprint(title, year, tmdb, imdb) != c.parentFingerprint {
		return errIdentityConsentInactive
	}
	batch := &pgx.Batch{}
	ids := make([]string, 0, len(episodes))
	for _, ep := range episodes {
		if !numericID(ep.ID) || ep.Season < 0 || ep.Episode < 0 {
			continue
		}
		ids = append(ids, ep.ID)
		fingerprint := episodeIdentityFingerprint(ep.Title, c.parentFingerprint, ep.ID, generation, ep.Season, ep.Episode)
		stable := episodeIdentityFingerprint(ep.Title, c.parentFingerprint, ep.ID, 0, ep.Season, ep.Episode)
		contentKey := ep.ContentKey
		if contentKey == "" && accountKey != "" && len(a.cfg.IdentityKey) > 0 {
			contentKey = stableContentKey(a.cfg.IdentityKey, accountKey, "episode", ep.ID)
		}
		batch.Queue(`INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,state,automatic_content_fingerprint,content_key)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'unresolved',$11,$12)
ON CONFLICT(user_id,source_id,series_item_id,episode_item_id) DO UPDATE SET
state=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.tmdb_series_id=EXCLUDED.tmdb_series_id AND tmdb_episode_resolutions.state='resolved' THEN 'resolved' ELSE 'unresolved' END,
imdb_id=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.tmdb_series_id=EXCLUDED.tmdb_series_id THEN tmdb_episode_resolutions.imdb_id ELSE NULL END,
tmdb_episode_id=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.tmdb_series_id=EXCLUDED.tmdb_series_id THEN tmdb_episode_resolutions.tmdb_episode_id ELSE NULL END,
automatic_next_attempt_at=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.tmdb_series_id=EXCLUDED.tmdb_series_id THEN tmdb_episode_resolutions.automatic_next_attempt_at ELSE now() END,
automatic_lease_token=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.generation=EXCLUDED.generation THEN tmdb_episode_resolutions.automatic_lease_token ELSE NULL END,
automatic_lease_expires_at=CASE WHEN tmdb_episode_resolutions.automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint AND tmdb_episode_resolutions.generation=EXCLUDED.generation THEN tmdb_episode_resolutions.automatic_lease_expires_at ELSE NULL END,
fingerprint=EXCLUDED.fingerprint,parent_fingerprint=EXCLUDED.parent_fingerprint,generation=EXCLUDED.generation,tmdb_series_id=EXCLUDED.tmdb_series_id,season_number=EXCLUDED.season_number,episode_number=EXCLUDED.episode_number,automatic_content_fingerprint=EXCLUDED.automatic_content_fingerprint,content_key=EXCLUDED.content_key,updated_at=now()`, c.userID, c.sourceID, c.seriesID, ep.ID, fingerprint, c.parentFingerprint, generation, c.canonicalID, ep.Season, ep.Episode, stable, contentKey)
	}
	if len(ids) == 0 {
		return errCatalog
	}
	br := tx.SendBatch(ctx, batch)
	for range ids {
		if _, err = br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err = br.Close(); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND automatic_content_fingerprint<>'' AND NOT (episode_item_id=ANY($4::text[]))`, c.userID, c.sourceID, c.seriesID, ids)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE source_automatic_identity_queue SET episode_scan_token=NULL,episode_scan_expires_at=NULL,episode_scan_next_at=now()+interval '24 hours' WHERE source_id=$1 AND kind='series' AND item_id=$2 AND episode_scan_token=$3`, c.sourceID, c.seriesID, c.token)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
