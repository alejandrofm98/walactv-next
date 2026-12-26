package api

import (
	"context"
	"strings"
	"time"
)

// The lease makes this queue safe for more than one API instance. All HTTP
// requests still pass through the shared TMDB rate limit and cooldown.
func (a *API) runAutomaticMetadataWorker(ctx context.Context) {
	for ctx.Err() == nil {
		if strings.TrimSpace(a.cfg.TMDBToken) == "" || a.metadata.checkCooldown(ctx) {
			if !waitAutomaticWorker(ctx, 30*time.Second) {
				return
			}
			continue
		}
		var kind string
		var id int64
		var lease time.Time
		err := a.cfg.DB.QueryRow(ctx, `WITH next AS (
 SELECT kind,canonical_id FROM tmdb_catalog_metadata_queue
 WHERE next_attempt_at<=now() AND (lease_until IS NULL OR lease_until<=now())
 ORDER BY next_attempt_at,kind,canonical_id FOR UPDATE SKIP LOCKED LIMIT 1
 ) UPDATE tmdb_catalog_metadata_queue q SET lease_until=now()+interval '2 minutes'
 FROM next WHERE q.kind=next.kind AND q.canonical_id=next.canonical_id
 RETURNING q.kind,q.canonical_id,q.lease_until`).Scan(&kind, &id, &lease)
		if err != nil {
			if !waitAutomaticWorker(ctx, 3*time.Second) {
				return
			}
			continue
		}
		workCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		public := a.metadata.fetchCanonicalRecord(workCtx, kind, id, metadataLanguage)
		success := public.err == nil && public.record != nil
		cancel()
		if success {
			checkCtx, checkCancel := context.WithTimeout(context.Background(), 5*time.Second)
			cached := a.metadata.readRecordFull(checkCtx, kind, id, metadataLanguage)
			checkCancel()
			success = cached.found
		}
		finishCtx, finish := context.WithTimeout(context.Background(), 5*time.Second)
		if success {
			// Keep the row scheduled for stale-while-revalidate refresh instead
			// of deleting it; failures use bounded exponential backoff.
			_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE tmdb_catalog_metadata_queue
 SET lease_until=NULL,failures=0,next_attempt_at=now()+interval '7 days'
 WHERE kind=$1 AND canonical_id=$2 AND lease_until=$3`, kind, id, lease)
		} else {
			_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE tmdb_catalog_metadata_queue
 SET lease_until=NULL,failures=failures+1,
     next_attempt_at=now()+(LEAST(86400, 60*power(2, LEAST(failures, 10)))*interval '1 second')
 WHERE kind=$1 AND canonical_id=$2 AND lease_until=$3`, kind, id, lease)
		}
		finish()
	}
}
