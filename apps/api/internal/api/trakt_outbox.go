package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const traktOutboxMaxRowsPerUser = 100

var errTraktAccountDisconnected = errors.New("Trakt account disconnected")

type traktOutboxEntry struct {
	UserID     string
	Playback   string
	ContentKey string
	StartedAt  time.Time
	Sequence   int64
	Event      string
	Identity   traktMediaIdentity
	Position   float64
	Duration   float64
	Attempts   int
}

func enqueueTraktOutbox(ctx context.Context, tx pgx.Tx, userID, playbackID, contentKey string, startedAt time.Time, sequence int64, event string, identity *traktMediaIdentity, position, duration float64) error {
	if identity == nil || playbackID == "" {
		return errors.New("Trakt queue requires a verified playback identity")
	}
	var accountID string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM trakt_accounts WHERE user_id=$1 FOR KEY SHARE`, userID).Scan(&accountID); errors.Is(err, pgx.ErrNoRows) {
		return errTraktAccountDisconnected
	} else if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND state='failed' AND updated_at<now()-interval '30 days'`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND content_key=$2 AND playback_id<>$3 AND playback_started_at<$4`, userID, contentKey, playbackID, startedAt); err != nil {
		return err
	}
	encoded, err := json.Marshal(identity)
	if err != nil {
		return err
	}
	var existing bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trakt_scrobble_outbox WHERE user_id=$1 AND playback_id=$2)`, userID, playbackID).Scan(&existing); err != nil {
		return err
	}
	if !existing {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM trakt_scrobble_outbox WHERE user_id=$1`, userID).Scan(&count); err != nil {
			return err
		}
		if count >= traktOutboxMaxRowsPerUser {
			return errors.New("Trakt queue is full")
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO trakt_scrobble_outbox(user_id,playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9)
		ON CONFLICT(user_id,playback_id) DO UPDATE SET sequence=EXCLUDED.sequence,event=EXCLUDED.event,identity=EXCLUDED.identity,
		content_key=EXCLUDED.content_key,playback_started_at=EXCLUDED.playback_started_at,position_seconds=EXCLUDED.position_seconds,duration_seconds=EXCLUDED.duration_seconds,state='pending',attempts=0,
		next_attempt_at=now(),lease_until=NULL,last_error_code='',updated_at=now()
		WHERE EXCLUDED.sequence >= trakt_scrobble_outbox.sequence`, userID, playbackID, contentKey, startedAt, sequence, event, encoded, position, duration)
	return err
}

func (a *API) reconcileTraktProgressStatuses(ctx context.Context) error {
	if a.cfg.DB == nil {
		return nil
	}
	_, err := a.cfg.DB.Exec(ctx, `UPDATE progress p SET trakt_sync_status='local'
		WHERE p.trakt_sync_status='pending'
		AND NOT EXISTS (SELECT 1 FROM trakt_scrobble_outbox o WHERE o.user_id=p.user_id AND o.playback_id=p.playback_id)`)
	return err
}

func (a *API) runTraktOutbox(ctx context.Context) {
	// Older queues could discard an outbox row without clearing the pending
	// marker on local progress. Reconcile those rows once on startup; the
	// normal worker paths keep both states in sync afterwards.
	_ = a.reconcileTraktProgressStatuses(ctx)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 8; i++ {
			processed, err := a.processNextTraktOutbox(ctx)
			if err != nil || !processed {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *API) processNextTraktOutbox(ctx context.Context) (bool, error) {
	if a.cfg.DB == nil || !a.traktConfigured() {
		return false, nil
	}
	entry, err := a.claimTraktOutbox(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lock := a.traktUserLock(entry.UserID)
	lock.Lock()
	defer lock.Unlock()

	// Refresh from the row after taking the account lock. A newer snapshot may
	// have replaced the one initially claimed while this worker was waiting.
	var encoded json.RawMessage
	if err := a.cfg.DB.QueryRow(ctx, `SELECT playback_id,content_key,playback_started_at,sequence,event,identity,position_seconds,duration_seconds,attempts
		FROM trakt_scrobble_outbox WHERE user_id=$1 AND playback_id=$2 AND state='pending' AND lease_until>now()`,
		entry.UserID, entry.Playback).Scan(&entry.Playback, &entry.ContentKey, &entry.StartedAt, &entry.Sequence, &entry.Event, &encoded, &entry.Position, &entry.Duration, &entry.Attempts); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, nil
		}
		return true, err
	}
	if err := json.Unmarshal(encoded, &entry.Identity); err != nil {
		return true, a.failTraktOutbox(ctx, entry, "invalid_identity", 0, nil)
	}
	progress := 0.0
	if entry.Duration > 0 {
		progress = math.Min(100, entry.Position/entry.Duration*100)
	}
	if entry.Duration <= 0 || entry.Event != "start" && progress < 1 {
		// Trakt rejects pause/stop scrobbles below 1% (and unknown-duration
		// entries) with 422. They cannot be retried successfully; drop the
		// invalid queue row while preserving local progress.
		return true, a.discardTraktOutbox(ctx, entry)
	}
	token, err := a.traktAccessToken(ctx, entry.UserID)
	if err != nil || token == "" {
		return true, a.failTraktOutbox(ctx, entry, "token_unavailable", 0, nil)
	}
	if err := a.waitTraktWriteSlot(ctx, entry.UserID); err != nil {
		return true, err
	}
	var result map[string]any
	status, _, headers, callErr := a.traktCallWithHeadersAuthRetry(ctx, entry.UserID, http.MethodPost, "/scrobble/"+entry.Event, traktScrobbleBody(&entry.Identity, progress), token, &result)
	if callErr != nil {
		// Validation failures and duplicate-scrobble conflicts are local
		// outcomes, not a broken integration. Discard the entry instead of
		// retrying it twelve times and degrading the Trakt status.
		if status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusConflict || status == http.StatusUnprocessableEntity {
			return true, a.discardTraktOutbox(ctx, entry)
		}
		if !isTraktAuthRefreshError(callErr) {
			healthState, cause := classifyTraktHealth(status, nil, callErr)
			a.observeTraktHealth(entry.UserID, healthState, cause)
		}
		return true, a.failTraktOutbox(ctx, entry, safeTraktError(status), status, headers)
	}
	a.observeTraktHealth(entry.UserID, "healthy", "none")
	if _, err := a.cfg.DB.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND playback_id=$2 AND sequence=$3`, entry.UserID, entry.Playback, entry.Sequence); err != nil {
		return true, err
	}
	_, err = a.cfg.DB.Exec(ctx, `UPDATE progress SET trakt_sync_status='sent',updated_at=GREATEST(updated_at,now())
		WHERE user_id=$1 AND playback_id=$2 AND client_sequence<=$3`, entry.UserID, entry.Playback, entry.Sequence)
	return true, err
}

func (a *API) discardTraktOutbox(ctx context.Context, entry traktOutboxEntry) error {
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_scrobble_outbox WHERE user_id=$1 AND playback_id=$2 AND sequence=$3`, entry.UserID, entry.Playback, entry.Sequence); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE progress SET trakt_sync_status='local'
		WHERE user_id=$1 AND playback_id=$2 AND client_sequence<=$3 AND trakt_sync_status='pending'
		AND NOT EXISTS (SELECT 1 FROM trakt_scrobble_outbox o WHERE o.user_id=$1 AND o.playback_id=$2 AND o.state='pending')`,
		entry.UserID, entry.Playback, entry.Sequence); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) claimTraktOutbox(ctx context.Context) (traktOutboxEntry, error) {
	var entry traktOutboxEntry
	var encoded json.RawMessage
	err := a.cfg.DB.QueryRow(ctx, `WITH candidate AS (
		SELECT o.user_id,o.playback_id FROM trakt_scrobble_outbox o
		JOIN users u ON u.id=o.user_id AND u.progress_source='trakt'
		WHERE o.state='pending' AND o.next_attempt_at<=now() AND (o.lease_until IS NULL OR o.lease_until<now())
		ORDER BY o.next_attempt_at,o.created_at FOR UPDATE OF o SKIP LOCKED LIMIT 1
	)
	UPDATE trakt_scrobble_outbox o SET lease_until=now()+interval '30 seconds',updated_at=now()
	FROM candidate c WHERE o.user_id=c.user_id AND o.playback_id=c.playback_id
	RETURNING o.user_id,o.playback_id,o.content_key,o.playback_started_at,o.sequence,o.event,o.identity,o.position_seconds,o.duration_seconds,o.attempts`).Scan(
		&entry.UserID, &entry.Playback, &entry.ContentKey, &entry.StartedAt, &entry.Sequence, &entry.Event, &encoded, &entry.Position, &entry.Duration, &entry.Attempts)
	return entry, err
}

func (a *API) failTraktOutbox(ctx context.Context, entry traktOutboxEntry, code string, status int, headers http.Header) error {
	attempt := entry.Attempts + 1
	if attempt >= 12 {
		_, err := a.cfg.DB.Exec(ctx, `UPDATE trakt_scrobble_outbox SET state='failed',attempts=$3,lease_until=NULL,last_error_code=$4,updated_at=now()
			WHERE user_id=$1 AND playback_id=$2 AND sequence=$5`, entry.UserID, entry.Playback, attempt, code, entry.Sequence)
		if err == nil {
			_, err = a.cfg.DB.Exec(ctx, `UPDATE progress SET trakt_sync_status='failed' WHERE user_id=$1 AND playback_id=$2 AND client_sequence<=$3`, entry.UserID, entry.Playback, entry.Sequence)
		}
		return err
	}
	delay := min(300, 1<<min(attempt, 8))
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		delay = parseTraktRetryAfterHeader(headers, delay)
	}
	_, err := a.cfg.DB.Exec(ctx, `UPDATE trakt_scrobble_outbox SET attempts=$3,next_attempt_at=now()+make_interval(secs=>$4),lease_until=NULL,last_error_code=$5,updated_at=now()
		WHERE user_id=$1 AND playback_id=$2 AND sequence=$6 AND state='pending'`, entry.UserID, entry.Playback, attempt, float64(delay), code, entry.Sequence)
	return err
}

func safeTraktError(status int) string {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return "remote_auth"
	}
	if status == http.StatusTooManyRequests {
		return "rate_limited"
	}
	if status >= 500 {
		return "remote_unavailable"
	}
	if status == 0 {
		return "network_or_token"
	}
	return fmt.Sprintf("remote_http_%d", status)
}

func parseTraktRetryAfterHeader(headers http.Header, fallback int) int {
	value := headers.Get("Retry-After")
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return min(300, seconds)
	}
	if at, err := http.ParseTime(value); err == nil {
		seconds := int(time.Until(at).Seconds())
		if seconds > 0 {
			return min(300, seconds)
		}
	}
	return fallback
}
