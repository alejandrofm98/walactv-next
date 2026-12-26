package api

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type automaticEpisodeClaim struct {
	userID, sourceID, seriesID, episodeID, fingerprint, parentFingerprint, token string
	generation, canonicalID                                                      int64
	season, episode                                                              int
}

func (a *API) claimAutomaticEpisode(ctx context.Context) (automaticEpisodeClaim, error) {
	var c automaticEpisodeClaim
	token, err := randomToken(24)
	if err != nil {
		return c, err
	}
	c.token = token
	err = a.cfg.DB.QueryRow(ctx, `WITH candidate AS (
SELECT e.user_id,e.source_id,e.series_item_id,e.episode_item_id FROM tmdb_episode_resolutions e
JOIN sources s ON s.id=e.source_id AND s.user_id=e.user_id
JOIN source_catalog_state cs ON cs.source_id=e.source_id AND cs.active_generation=e.generation
JOIN source_automatic_identity_queue q ON q.source_id=e.source_id AND q.kind='series' AND q.item_id=e.series_item_id AND q.generation=e.generation AND q.state='complete'
JOIN tmdb_item_resolutions r ON r.user_id=e.user_id AND r.source_id=e.source_id AND r.kind='series' AND r.item_id=e.series_item_id AND r.fingerprint=e.parent_fingerprint AND r.canonical_id=e.tmdb_series_id AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
WHERE e.state='pending' AND e.automatic_content_fingerprint<>'' AND e.automatic_next_attempt_at<=now()
AND (e.automatic_lease_token IS NULL OR e.automatic_lease_expires_at<=now())
ORDER BY e.automatic_next_attempt_at,e.source_id,e.series_item_id,e.season_number,e.episode_number FOR UPDATE OF e SKIP LOCKED LIMIT 1
)
UPDATE tmdb_episode_resolutions e SET automatic_lease_token=$1,automatic_lease_expires_at=now()+interval '5 minutes'
FROM candidate c WHERE e.user_id=c.user_id AND e.source_id=c.source_id AND e.series_item_id=c.series_item_id AND e.episode_item_id=c.episode_item_id
RETURNING e.user_id,e.source_id,e.series_item_id,e.episode_item_id,e.fingerprint,e.parent_fingerprint,e.generation,e.tmdb_series_id,e.season_number,e.episode_number`, token).Scan(&c.userID, &c.sourceID, &c.seriesID, &c.episodeID, &c.fingerprint, &c.parentFingerprint, &c.generation, &c.canonicalID, &c.season, &c.episode)
	return c, err
}

func (a *API) automaticEpisodeGuard(ctx context.Context, c automaticEpisodeClaim) error {
	var active bool
	err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tmdb_episode_resolutions e
JOIN sources s ON s.id=e.source_id AND s.user_id=e.user_id
JOIN source_catalog_state cs ON cs.source_id=e.source_id AND cs.active_generation=e.generation
JOIN source_automatic_identity_queue q ON q.source_id=e.source_id AND q.kind='series' AND q.item_id=e.series_item_id AND q.generation=e.generation AND q.state='complete'
JOIN tmdb_item_resolutions r ON r.user_id=e.user_id AND r.source_id=e.source_id AND r.kind='series' AND r.item_id=e.series_item_id AND r.fingerprint=e.parent_fingerprint AND r.canonical_id=e.tmdb_series_id AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now()
WHERE e.user_id=$1 AND e.source_id=$2 AND e.series_item_id=$3 AND e.episode_item_id=$4 AND e.fingerprint=$5 AND e.generation=$6 AND e.automatic_lease_token=$7 AND e.automatic_lease_expires_at>now())`, c.userID, c.sourceID, c.seriesID, c.episodeID, c.fingerprint, c.generation, c.token).Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return errIdentityConsentInactive
	}
	return nil
}

func (a *API) runAutomaticEpisodeWorker(ctx context.Context) {
	for ctx.Err() == nil {
		if strings.TrimSpace(a.cfg.TMDBToken) == "" || a.metadata.checkCooldown(ctx) {
			if !waitAutomaticWorker(ctx, 30*time.Second) {
				return
			}
			continue
		}
		claim, err := a.claimAutomaticEpisode(ctx)
		if err != nil {
			if !waitAutomaticWorker(ctx, 3*time.Second) {
				return
			}
			continue
		}
		workCtx, done := a.automaticWorkContext(ctx, claim.sourceID, claim.token)
		_ = a.processAutomaticEpisode(workCtx, claim)
		done()
	}
}

func (a *API) processAutomaticEpisode(ctx context.Context, c automaticEpisodeClaim) error {
	payload, err := a.metadata.tmdbGETGuarded(ctx, fmt.Sprintf("/tv/%d/season/%d/episode/%d/external_ids", c.canonicalID, c.season, c.episode), nil, func(guardCtx context.Context) error { return a.automaticEpisodeGuard(guardCtx, c) })
	var episodeID int64
	var imdb *string
	if err == nil {
		var valid bool
		episodeID, valid = numberID(payload["id"])
		if !valid {
			err = fmt.Errorf("invalid episode metadata")
		} else if value, _ := payload["imdb_id"].(string); imdbPattern.MatchString(value) {
			imdb = &value
		}
	}
	finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err != nil {
		_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE tmdb_episode_resolutions SET automatic_lease_token=NULL,automatic_lease_expires_at=NULL,automatic_next_attempt_at=now()+interval '1 minute' WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND episode_item_id=$4 AND automatic_lease_token=$5`, c.userID, c.sourceID, c.seriesID, c.episodeID, c.token)
		return err
	}
	state := "unresolved"
	ttl := fmt.Sprintf("%f seconds", negativeResolutionTTL.Seconds())
	if imdb != nil {
		state = "resolved"
		ttl = "365 days"
	}
	tag, err := a.cfg.DB.Exec(finishCtx, `UPDATE tmdb_episode_resolutions e SET state=$8,tmdb_episode_id=$9,imdb_id=$10,checked_at=now(),updated_at=now(),automatic_lease_token=NULL,automatic_lease_expires_at=NULL,automatic_next_attempt_at=now()+$11::interval
WHERE e.user_id=$1 AND e.source_id=$2 AND e.series_item_id=$3 AND e.episode_item_id=$4 AND e.fingerprint=$5 AND e.generation=$6 AND e.automatic_lease_token=$7 AND e.automatic_lease_expires_at>now()
AND EXISTS(SELECT 1 FROM sources s JOIN source_catalog_state cs ON cs.source_id=s.id JOIN source_automatic_identity_queue q ON q.source_id=s.id AND q.kind='series' AND q.item_id=e.series_item_id AND q.state='complete' AND q.generation=cs.active_generation JOIN tmdb_item_resolutions r ON r.user_id=s.user_id AND r.source_id=s.id AND r.kind='series' AND r.item_id=e.series_item_id AND r.fingerprint=e.parent_fingerprint AND r.canonical_id=e.tmdb_series_id AND r.status='resolved' AND r.external_ids_checked=true AND r.expires_at>now() WHERE s.id=e.source_id AND s.user_id=e.user_id AND cs.active_generation=e.generation)`, c.userID, c.sourceID, c.seriesID, c.episodeID, c.fingerprint, c.generation, c.token, state, episodeID, imdb, ttl)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errIdentityConsentInactive
	}
	return nil
}

// Enrich an already authorized episode list from stored identities only.
func (a *API) attachAutomaticEpisodeIdentities(ctx context.Context, userID, sourceID, seriesID string, episodes []Episode) {
	var title string
	var year *int
	var tmdb *int64
	var imdb *string
	var generation int64
	err := a.cfg.DB.QueryRow(ctx, `SELECT e.title,e.release_year,e.tmdb_id,e.imdb_id,cs.active_generation FROM sources s JOIN source_catalog_state cs ON cs.source_id=s.id JOIN source_catalog_entries e ON e.source_id=s.id AND e.generation=cs.active_generation WHERE s.id=$1 AND s.user_id=$2 AND e.kind='series' AND e.id=$3`, sourceID, userID, seriesID).Scan(&title, &year, &tmdb, &imdb, &generation)
	if err != nil {
		return
	}
	parent := metadataFingerprint(title, year, tmdb, imdb)
	rows, err := a.cfg.DB.Query(ctx, `SELECT episode_item_id,fingerprint,imdb_id FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND generation=$4 AND parent_fingerprint=$5 AND state='resolved' AND imdb_id IS NOT NULL`, userID, sourceID, seriesID, generation, parent)
	if err != nil {
		return
	}
	defer rows.Close()
	type entry struct{ fingerprint, imdb string }
	records := map[string]entry{}
	for rows.Next() {
		var id string
		var v entry
		if rows.Scan(&id, &v.fingerprint, &v.imdb) == nil {
			records[id] = v
		}
	}
	for i := range episodes {
		ep := &episodes[i]
		if v, ok := records[ep.ID]; ok && v.fingerprint == episodeIdentityFingerprint(ep.Title, parent, ep.ID, generation, ep.Season, ep.Episode) {
			ep.ExternalID = v.imdb
		}
	}
}
