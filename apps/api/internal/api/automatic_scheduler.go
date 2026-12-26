package api

import (
	"context"
	"sync"
	"time"
)

func (a *API) automaticWorkContext(parent context.Context, sourceID, token string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	a.automaticWorkMu.Lock()
	if a.automaticWork == nil {
		a.automaticWork = make(map[string]map[string]context.CancelFunc)
	}
	if a.automaticWork[sourceID] == nil {
		a.automaticWork[sourceID] = make(map[string]context.CancelFunc)
	}
	a.automaticWork[sourceID][token] = cancel
	a.automaticWorkMu.Unlock()
	return ctx, func() {
		cancel()
		a.automaticWorkMu.Lock()
		delete(a.automaticWork[sourceID], token)
		if len(a.automaticWork[sourceID]) == 0 {
			delete(a.automaticWork, sourceID)
		}
		a.automaticWorkMu.Unlock()
	}
}

func (a *API) cancelAutomaticSource(sourceID string) {
	a.automaticWorkMu.Lock()
	defer a.automaticWorkMu.Unlock()
	for _, cancel := range a.automaticWork[sourceID] {
		cancel()
	}
}

func (a *API) cancelAutomaticSourceAndWait(ctx context.Context, sourceID string) error {
	a.cancelAutomaticSource(sourceID)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		a.automaticWorkMu.Lock()
		idle := len(a.automaticWork[sourceID]) == 0
		a.automaticWorkMu.Unlock()
		if idle {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// runAutomaticScheduler only schedules persisted sources. The source's
// credentials are decrypted for the duration of its own synchronization.
func (a *API) runAutomaticScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	lastPrune := time.Time{}
	for {
		reconcileCtx, reconcileCancel := context.WithTimeout(ctx, 5*time.Second)
		a.reconcileProgressIdentityQueue(reconcileCtx)
		reconcileCancel()
		if time.Since(lastPrune) >= time.Hour && a.cfg.DB != nil {
			pruneCtx, pruneCancel := context.WithTimeout(ctx, 10*time.Second)
			if a.metadata != nil {
				a.metadata.pruneCooldowns(pruneCtx)
			}
			_, _ = a.cfg.DB.Exec(pruneCtx, `DELETE FROM automatic_identity_cache WHERE expires_at<now()`)
			pruneCancel()
			lastPrune = time.Now()
		}
		a.scheduleDueCatalogs(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *API) scheduleDueCatalogs(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	seedCtx, seedCancel := context.WithTimeout(ctx, 10*time.Second)
	_, err := a.cfg.DB.Exec(seedCtx, `INSERT INTO source_automatic_schedule(source_id,next_sync_at)
SELECT s.id,COALESCE(c.updated_at + interval '1 hour',now()) FROM sources s
LEFT JOIN source_catalog_state c ON c.source_id=s.id
ON CONFLICT(source_id) DO NOTHING`)
	seedCancel()
	if err != nil {
		return
	}
	recoverCtx, recoverCancel := context.WithTimeout(ctx, 10*time.Second)
	_, _ = a.cfg.DB.Exec(recoverCtx, `UPDATE source_automatic_schedule j SET next_sync_at=LEAST(j.next_sync_at,now()) FROM source_catalog_state c WHERE c.source_id=j.source_id AND c.status='error' AND c.error_code='interrupted'`)
	recoverCancel()
	readCtx, readCancel := context.WithTimeout(ctx, 10*time.Second)
	rows, err := a.cfg.DB.Query(readCtx, `SELECT s.id,s.user_id FROM source_automatic_schedule j
JOIN sources s ON s.id=j.source_id WHERE j.next_sync_at<=now()
ORDER BY j.next_sync_at,j.source_id LIMIT 100`)
	if err != nil {
		readCancel()
		return
	}
	type dueSource struct{ id, userID string }
	var due []dueSource
	for rows.Next() {
		var v dueSource
		if rows.Scan(&v.id, &v.userID) == nil {
			due = append(due, v)
		}
	}
	rows.Close()
	readCancel()
	if len(due) == 0 {
		return
	}
	// Each source uses its own bounded operation contexts and a bounded worker
	// pool, so one slow database load cannot consume the rest of the batch.
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, v := range due {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(v dueSource) {
			defer wg.Done()
			defer func() { <-sem }()
			a.scheduleOneDueCatalog(ctx, v.id, v.userID)
		}(v)
	}
	wg.Wait()
}

func (a *API) scheduleOneDueCatalog(ctx context.Context, sourceID, userID string) {
	if ctx.Err() != nil {
		return
	}
	claimCtx, claimCancel := context.WithTimeout(ctx, 5*time.Second)
	tag, err := a.cfg.DB.Exec(claimCtx, `UPDATE source_automatic_schedule SET next_sync_at=now()+interval '1 hour',last_started_at=now() WHERE source_id=$1 AND next_sync_at<=now()`, sourceID)
	claimCancel()
	if err != nil || tag.RowsAffected() != 1 {
		return
	}
	loadCtx, loadCancel := context.WithTimeout(ctx, 10*time.Second)
	src, err := a.private.loadSource(loadCtx, userID, sourceID, time.Now().Add(maxCatalogRuntime))
	loadCancel()
	if err != nil || src == nil {
		if ctx.Err() == nil {
			failCtx, failCancel := context.WithTimeout(ctx, 5*time.Second)
			_, _ = a.cfg.DB.Exec(failCtx, `UPDATE source_automatic_schedule SET next_sync_at=now()+interval '5 minutes',last_error='source_unavailable' WHERE source_id=$1`, sourceID)
			failCancel()
		}
		return
	}
	started := a.private.startCatalogSyncJob(ctx, src, true, func(syncErr error) {
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer finishCancel()
		if syncErr != nil {
			_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE source_automatic_schedule SET last_error='sync_failed',next_sync_at=LEAST(next_sync_at,now()+interval '5 minutes') WHERE source_id=$1`, sourceID)
		} else {
			_, _ = a.cfg.DB.Exec(finishCtx, `UPDATE source_automatic_schedule SET last_succeeded_at=now(),last_error='' WHERE source_id=$1`, sourceID)
		}
	})
	if !started && ctx.Err() == nil {
		if a.private.catalogSyncRunning(sourceID) {
			// A manual sync already owns this source; do not reschedule every
			// minute while it is still running. Its claimed next_sync_at stays.
			return
		}
		retryCtx, retryCancel := context.WithTimeout(ctx, 5*time.Second)
		_, _ = a.cfg.DB.Exec(retryCtx, `UPDATE source_automatic_schedule SET next_sync_at=now()+interval '1 minute' WHERE source_id=$1`, sourceID)
		retryCancel()
	}
}

func (s *privateState) catalogSyncRunning(sourceID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.catalogSync[sourceID]
	return exists
}
