package api

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// publishAutomaticIdentityQueue runs in the same transaction as catalog
// publication. Existing work keeps its state and lease only when its identity
// is unchanged. Old workers cannot commit a changed or removed item.
func publishAutomaticIdentityQueue(ctx context.Context, tx pgx.Tx, sourceID string, generation int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO source_automatic_identity_queue
(source_id,kind,item_id,generation,title,release_year,tmdb_id,imdb_id)
SELECT source_id,kind,id,generation,title,release_year,tmdb_id,imdb_id
FROM source_catalog_entries WHERE source_id=$1 AND generation=$2 AND kind IN ('movie','series')
ON CONFLICT (source_id,kind,item_id) DO UPDATE SET
  generation=EXCLUDED.generation,
  state=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN 'pending' ELSE source_automatic_identity_queue.state END,
  next_attempt_at=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN now() ELSE source_automatic_identity_queue.next_attempt_at END,
  lease_token=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN NULL ELSE source_automatic_identity_queue.lease_token END,
  lease_expires_at=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN NULL ELSE source_automatic_identity_queue.lease_expires_at END,
  episode_scan_next_at=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN now() ELSE source_automatic_identity_queue.episode_scan_next_at END,
  episode_scan_token=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN NULL ELSE source_automatic_identity_queue.episode_scan_token END,
  episode_scan_expires_at=CASE WHEN (source_automatic_identity_queue.title,source_automatic_identity_queue.release_year,source_automatic_identity_queue.tmdb_id,source_automatic_identity_queue.imdb_id)
    IS DISTINCT FROM (EXCLUDED.title,EXCLUDED.release_year,EXCLUDED.tmdb_id,EXCLUDED.imdb_id) THEN NULL ELSE source_automatic_identity_queue.episode_scan_expires_at END,
  title=EXCLUDED.title,release_year=EXCLUDED.release_year,tmdb_id=EXCLUDED.tmdb_id,imdb_id=EXCLUDED.imdb_id,updated_at=now()`, sourceID, generation)
	if err != nil {
		return err
	}
	// Every item still present was updated to the published generation above;
	// older rows are therefore precisely the removed items. This avoids a
	// large anti-join on every hourly refresh.
	_, err = tx.Exec(ctx, `DELETE FROM source_automatic_identity_queue WHERE source_id=$1 AND generation<>$2`, sourceID, generation)
	return err
}
