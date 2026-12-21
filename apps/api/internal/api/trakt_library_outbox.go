package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type traktLibraryActionEntry struct {
	UserID     string
	ContentKey string
	Sequence   int64
	Action     libraryItemAction
	Identity   traktMediaIdentity
	Attempts   int
}

func (a *API) runTraktLibraryOutbox(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		processed, err := a.processNextTraktLibraryAction(ctx)
		if err != nil && ctx.Err() != nil {
			return
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *API) processNextTraktLibraryAction(ctx context.Context) (bool, error) {
	if a.cfg.DB == nil || !a.traktConfigured() {
		return false, nil
	}
	entry, err := a.claimTraktLibraryAction(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lock := a.traktUserLock(entry.UserID)
	lock.Lock()
	defer lock.Unlock()

	var encoded json.RawMessage
	if err := a.cfg.DB.QueryRow(ctx, `SELECT action_sequence,action,identity,attempts
		FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2 AND state='pending' AND lease_until>now()`,
		entry.UserID, entry.ContentKey).Scan(&entry.Sequence, &entry.Action, &encoded, &entry.Attempts); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, nil
		}
		return true, err
	}
	if err := json.Unmarshal(encoded, &entry.Identity); err != nil || !validTraktLibraryIdentity(&entry.Identity) {
		return true, a.failTraktLibraryAction(ctx, entry, "invalid_identity", 0, nil)
	}
	var stateSequence int64
	var actionAt time.Time
	err = a.cfg.DB.QueryRow(ctx, `SELECT action_sequence,updated_at FROM library_item_state WHERE user_id=$1 AND content_key=$2`, entry.UserID, entry.ContentKey).Scan(&stateSequence, &actionAt)
	if errors.Is(err, pgx.ErrNoRows) {
		_, deleteErr := a.cfg.DB.Exec(ctx, `DELETE FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence)
		return true, deleteErr
	}
	if err != nil {
		return true, err
	}
	if stateSequence != entry.Sequence {
		_, deleteErr := a.cfg.DB.Exec(ctx, `DELETE FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence)
		return true, deleteErr
	}

	// A new local playback after hide/restart owns the progress state now. Do
	// not let a delayed remote clear erase that newer remote playback.
	if entry.Action == libraryActionHidden || entry.Action == libraryActionRestart {
		var newerPlayback bool
		if err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM progress WHERE user_id=$1 AND content_key=$2 AND playback_started_at>$3 AND playback_id<>'' AND trakt_identity=true)`, entry.UserID, entry.ContentKey, actionAt).Scan(&newerPlayback); err != nil {
			return true, err
		}
		if newerPlayback {
			return true, a.completeTraktLibraryAction(ctx, entry)
		}
	}

	token, err := a.traktAccessToken(ctx, entry.UserID)
	if err != nil || token == "" {
		return true, a.failTraktLibraryAction(ctx, entry, "token_unavailable", 0, nil)
	}
	status, headers, callErr := a.applyTraktLibraryAction(ctx, entry, token)
	if callErr != nil {
		if !isTraktAuthRefreshError(callErr) {
			healthState, cause := classifyTraktHealth(status, nil, callErr)
			a.observeTraktHealth(entry.UserID, healthState, cause)
		}
		return true, a.failTraktLibraryAction(ctx, entry, safeTraktError(status), status, headers)
	}
	a.observeTraktHealth(entry.UserID, "healthy", "none")
	return true, a.completeTraktLibraryAction(ctx, entry)
}

func (a *API) claimTraktLibraryAction(ctx context.Context) (traktLibraryActionEntry, error) {
	var entry traktLibraryActionEntry
	err := a.cfg.DB.QueryRow(ctx, `WITH candidate AS (
		SELECT o.user_id,o.content_key FROM trakt_library_action_outbox o
		JOIN users u ON u.id=o.user_id AND u.progress_source='trakt'
		WHERE o.state='pending' AND o.next_attempt_at<=now() AND (o.lease_until IS NULL OR o.lease_until<now())
		ORDER BY o.next_attempt_at,o.created_at FOR UPDATE OF o SKIP LOCKED LIMIT 1
	)
	UPDATE trakt_library_action_outbox o SET lease_until=now()+interval '30 seconds',updated_at=now()
	FROM candidate c WHERE o.user_id=c.user_id AND o.content_key=c.content_key
	RETURNING o.user_id,o.content_key,o.action_sequence,o.action,o.attempts`).Scan(
		&entry.UserID, &entry.ContentKey, &entry.Sequence, &entry.Action, &entry.Attempts)
	return entry, err
}

func validTraktLibraryIdentity(identity *traktMediaIdentity) bool {
	if identity == nil || identity.Title == "" || identity.IMDbID == "" && identity.TMDBID == nil {
		return false
	}
	if identity.IMDbID != "" && !imdbPattern.MatchString(identity.IMDbID) {
		return false
	}
	if identity.TMDBID != nil && *identity.TMDBID < 1 {
		return false
	}
	if identity.Kind == "movie" {
		return identity.Season == 0 && identity.Episode == 0
	}
	return identity.Kind == "episode" && identity.Season >= 0 && identity.Episode > 0
}

func (a *API) applyTraktLibraryAction(ctx context.Context, entry traktLibraryActionEntry, token string) (int, http.Header, error) {
	switch entry.Action {
	case libraryActionWatched, libraryActionUnwatched:
		path := "/sync/history"
		if entry.Action == libraryActionUnwatched {
			path += "/remove"
		}
		if err := a.waitTraktWriteSlot(ctx, entry.UserID); err != nil {
			return 0, nil, err
		}
		status, _, headers, err := a.traktCallWithHeadersAuthRetry(ctx, entry.UserID, http.MethodPost, path, traktHistoryBody(&entry.Identity), token, nil)
		return status, headers, err
	case libraryActionHidden, libraryActionRestart:
		return a.clearExactTraktPlayback(ctx, entry, token)
	default:
		return 0, nil, errors.New("invalid Trakt library action")
	}
}

func traktHistoryBody(identity *traktMediaIdentity) map[string]any {
	ids := make(map[string]any, 2)
	if identity.IMDbID != "" {
		ids["imdb"] = identity.IMDbID
	}
	if identity.TMDBID != nil && *identity.TMDBID > 0 {
		ids["tmdb"] = *identity.TMDBID
	}
	media := map[string]any{"title": identity.Title, "ids": ids}
	if identity.Year != nil {
		media["year"] = *identity.Year
	}
	if identity.Kind == "movie" {
		return map[string]any{"movies": []any{media}}
	}
	show := map[string]any{"ids": ids, "seasons": []any{map[string]any{
		"number":   identity.Season,
		"episodes": []any{map[string]int{"number": identity.Episode}},
	}}}
	if identity.Title != "" {
		show["title"] = identity.Title
	}
	if identity.Year != nil {
		show["year"] = *identity.Year
	}
	return map[string]any{"shows": []any{show}}
}

func (a *API) clearExactTraktPlayback(ctx context.Context, entry traktLibraryActionEntry, token string) (int, http.Header, error) {
	var records []traktPlaybackRecord
	status, _, headers, err := a.traktCallWithHeadersAuthRetry(ctx, entry.UserID, http.MethodGet, "/sync/playback", nil, token, &records)
	if err != nil {
		return status, headers, fmt.Errorf("read Trakt playback: %w", err)
	}
	for _, record := range records {
		if !traktPlaybackMatchesIdentity(&entry.Identity, record) {
			continue
		}
		if record.ID < 1 {
			return http.StatusBadGateway, headers, errors.New("matching Trakt playback has no exact ID")
		}
		if err := a.waitTraktWriteSlot(ctx, entry.UserID); err != nil {
			return 0, nil, err
		}
		deletePath := "/sync/playback/" + url.PathEscape(strconv.FormatInt(record.ID, 10))
		deleteStatus, _, deleteHeaders, deleteErr := a.traktCallWithHeadersAuthRetry(ctx, entry.UserID, http.MethodDelete, deletePath, nil, token, nil)
		if deleteErr != nil && deleteStatus == http.StatusNotFound {
			continue
		}
		if deleteErr != nil {
			return deleteStatus, deleteHeaders, fmt.Errorf("delete exact Trakt playback: %w", deleteErr)
		}
		headers = deleteHeaders
	}
	return status, headers, nil
}

func traktPlaybackMatchesIdentity(identity *traktMediaIdentity, record traktPlaybackRecord) bool {
	if identity == nil {
		return false
	}
	if identity.Kind == "movie" {
		return record.Movie != nil && traktIDsMatch(identity, record.Movie.IDs)
	}
	return identity.Kind == "episode" && record.Show != nil && record.Episode != nil &&
		record.Episode.Season == identity.Season && record.Episode.Number == identity.Episode && traktIDsMatch(identity, record.Show.IDs)
}

func traktIDsMatch(identity *traktMediaIdentity, ids traktProgressIDs) bool {
	matched := false
	if identity.IMDbID != "" {
		if ids.IMDb != "" && ids.IMDb != identity.IMDbID {
			return false
		}
		matched = ids.IMDb == identity.IMDbID
	}
	if identity.TMDBID != nil && *identity.TMDBID > 0 {
		if ids.TMDB > 0 && ids.TMDB != *identity.TMDBID {
			return false
		}
		matched = matched || ids.TMDB == *identity.TMDBID
	}
	return matched
}

func (a *API) completeTraktLibraryAction(ctx context.Context, entry traktLibraryActionEntry) error {
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `UPDATE library_item_state SET trakt_sync_status='synced',trakt_error_code=''
		WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trakt_library_action_outbox WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) failTraktLibraryAction(ctx context.Context, entry traktLibraryActionEntry, code string, status int, headers http.Header) error {
	attempt := entry.Attempts + 1
	if attempt >= 12 {
		tx, err := a.cfg.DB.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(context.Background())
		if _, err := tx.Exec(ctx, `UPDATE trakt_library_action_outbox SET state='failed',attempts=$3,lease_until=NULL,last_error_code=$4,updated_at=now()
			WHERE user_id=$1 AND content_key=$2 AND action_sequence=$5`, entry.UserID, entry.ContentKey, attempt, code, entry.Sequence); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE library_item_state SET trakt_sync_status='failed',trakt_error_code=$4
			WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence, code); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	delay := min(300, 1<<min(attempt, 8))
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		delay = parseTraktRetryAfterHeader(headers, delay)
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `UPDATE trakt_library_action_outbox SET attempts=$3,next_attempt_at=now()+make_interval(secs=>$4),lease_until=NULL,last_error_code=$5,updated_at=now()
		WHERE user_id=$1 AND content_key=$2 AND action_sequence=$6 AND state='pending'`, entry.UserID, entry.ContentKey, attempt, float64(delay), code, entry.Sequence); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_item_state SET trakt_sync_status='pending',trakt_error_code=$4
		WHERE user_id=$1 AND content_key=$2 AND action_sequence=$3`, entry.UserID, entry.ContentKey, entry.Sequence, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
