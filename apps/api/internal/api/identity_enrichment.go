package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type identityJob struct {
	State       string                   `json:"state"`
	Processed   int64                    `json:"processed"`
	Linked      int64                    `json:"linked"`
	Unresolved  int64                    `json:"unresolved"`
	Ambiguous   int64                    `json:"ambiguous"`
	WithoutIMDb int64                    `json:"withoutImdb"`
	Reason      string                   `json:"reason,omitempty"`
	RetryAfter  *time.Time               `json:"retryAfter,omitempty"`
	Episodes    *episodeIdentityCoverage `json:"episodes,omitempty"`
	Consented   bool                     `json:"consented"`
	Generation  int64                    `json:"generation"`
	Total       int64                    `json:"total"`
	UpdatedAt   time.Time                `json:"updatedAt"`
}

type episodeIdentityCoverage struct {
	Total       int64 `json:"total"`
	Queued      int64 `json:"queued"`
	Linked      int64 `json:"linked"`
	WithoutIMDb int64 `json:"withoutImdb"`
	Unresolved  int64 `json:"unresolved"`
	Paused      int64 `json:"paused"`
}

type identityCatalogRow struct {
	id, title    string
	year         *int
	tmdb         *int64
	imdb         *string
	searchTitle  string
	searchYear   *int
	yearConflict bool
}
type identityWorkResult struct {
	x                                      identityCatalogRow
	status, reason                         string
	linked, unresolved, ambiguous, without int
	canonicalID                            *int64
	imdbID                                 *string
	canonicalYear                          *int
	searchKey                              string
	expiresAt                              time.Time
	err                                    error
}

func validIdentityKind(kind string) bool { return kind == "movie" || kind == "series" }

var errIdentityConsentInactive = errors.New("identity consent inactive")

func identityNormalizationKey(x identityCatalogRow) string {
	if strings.TrimSpace(x.searchTitle) == "" || x.yearConflict {
		return ""
	}
	key := metadataSearchKey(x.searchTitle, x.searchYear)
	if x.tmdb != nil || x.imdb != nil {
		return "v2d:" + strings.TrimPrefix(key, "v2:")
	}
	return key
}

func identitySearchKey(x identityCatalogRow) string {
	if x.tmdb != nil || x.imdb != nil || x.yearConflict {
		return ""
	}
	return identityNormalizationKey(x)
}

func prepareIdentitySearch(raw string, supplied *int) (string, *int, bool) {
	clean := mediaExtension.ReplaceAllString(raw, " ")
	clean = stripMetadataLeadingTags(clean)
	clean = episodeTagTail.ReplaceAllString(clean, " ")
	clean = seasonSuffix.ReplaceAllString(clean, " ")
	clean = qualityTag.ReplaceAllString(clean, " ")
	clean = stripMetadataRegionTail(clean)
	searchYear := supplied
	var extracted *int
	if match := yearTail.FindStringSubmatch(clean); len(match) == 2 {
		if n, err := strconv.Atoi(match[1]); err == nil && validMetadataYear(n) {
			withoutYear := strings.TrimSpace(clean[:len(clean)-len(match[0])])
			// A bare numeric title (e.g. "1917") is a title, not its year tag.
			if withoutYear != "" {
				v := n
				extracted = &v
				clean = withoutYear
			}
		}
	}
	clean = stripMetadataRegionTail(clean)
	conflict := supplied != nil && extracted != nil && *supplied != *extracted
	if searchYear == nil && !conflict {
		searchYear = extracted
	}
	clean = titleSeparators.ReplaceAllString(clean, " ")
	clean = normalizeMetadataTitle(clean)
	return clean, searchYear, conflict
}

func (a *API) getIdentityEnrichment(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if !validIdentityKind(kind) {
		writeError(w, 404, "NOT_FOUND", "No se encontró el trabajo de identidad.")
		return
	}
	sess := requestSession(r)
	if _, ok, err := a.private.sourceFor(r.Context(), sess, id); err != nil || !ok {
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	var job identityJob
	var retry *time.Time
	var consentedAt, revokedAt *time.Time
	var generation int64
	var total int64
	var updated time.Time
	var runID string
	err := a.cfg.DB.QueryRow(r.Context(), `SELECT state,processed,linked,unresolved,ambiguous,without_imdb,reason,retry_after,consented_at,consent_revoked_at,generation,updated_at,run_id,(SELECT count(*) FROM source_catalog_entries e WHERE e.source_id=source_identity_jobs.source_id AND e.generation=source_identity_jobs.generation AND e.kind=source_identity_jobs.kind) FROM source_identity_jobs WHERE user_id=$1 AND source_id=$2 AND kind=$3`, sess.User.ID, id, kind).Scan(&job.State, &job.Processed, &job.Linked, &job.Unresolved, &job.Ambiguous, &job.WithoutIMDb, &job.Reason, &retry, &consentedAt, &revokedAt, &generation, &updated, &runID, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, identityJob{State: "not_started"})
		return
	}
	if err != nil {
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el estado del enriquecimiento.")
		return
	}
	job.RetryAfter = retry
	job.Consented = consentedAt != nil && revokedAt == nil
	if job.Consented {
		key := id + "/" + kind
		a.identityMu.Lock()
		consentSession, ok := a.identitySessions[key]
		a.identityMu.Unlock()
		if !ok || consentSession.runID != runID {
			job.Consented = false
		} else {
			var sessionActive bool
			if e := a.cfg.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token_hash=$2 AND idle_expires_at>now() AND absolute_expires_at>now())`, sess.User.ID, consentSession.tokenHash).Scan(&sessionActive); e != nil || !sessionActive {
				job.Consented = false
			}
		}
	}
	job.Generation = generation
	job.Total = total
	job.UpdatedAt = updated
	if kind == "series" {
		var coverage episodeIdentityCoverage
		if e := a.cfg.DB.QueryRow(r.Context(), `SELECT count(*),
			count(*) FILTER(WHERE er.state='pending'),
			count(*) FILTER(WHERE er.state='resolved' AND er.imdb_id IS NOT NULL),
			count(*) FILTER(WHERE er.state='resolved' AND er.imdb_id IS NULL),
			count(*) FILTER(WHERE er.state='unresolved'),
			count(*) FILTER(WHERE er.state='paused')
		FROM tmdb_episode_resolutions er
		JOIN source_catalog_state cs ON cs.source_id=er.source_id AND cs.active_generation>0
		JOIN source_catalog_entries e ON e.source_id=er.source_id AND e.generation=cs.active_generation AND e.kind='series' AND e.id=er.series_item_id
		WHERE er.user_id=$1 AND er.source_id=$2
		AND er.parent_fingerprint=`+unifiedFingerprintSQL+`
		AND `+activeEpisodeResolutionCondition("er", "er.source_id", "er.series_item_id", "er.episode_item_id", "cs.active_generation"), sess.User.ID, id).Scan(&coverage.Total, &coverage.Queued, &coverage.Linked, &coverage.WithoutIMDb, &coverage.Unresolved, &coverage.Paused); e == nil {
			job.Episodes = &coverage
		}
	}
	writeJSON(w, 200, job)
}

func (a *API) startIdentityEnrichment(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if !validIdentityKind(kind) {
		writeError(w, 404, "NOT_FOUND", "No se encontró el trabajo de identidad.")
		return
	}
	var input struct {
		Consent bool `json:"consent"`
	}
	if err := decodeJSON(w, r, &input); err != nil || !input.Consent {
		writeError(w, 400, "CONSENT_REQUIRED", "Se requiere consentimiento explícito.")
		return
	}
	sess := requestSession(r)
	if _, ok, err := a.private.sourceFor(r.Context(), sess, id); err != nil || !ok {
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var generation int64
	if err := a.cfg.DB.QueryRow(ctx, `SELECT active_generation FROM source_catalog_state WHERE source_id=$1 AND status='ready' AND active_generation>0`, id).Scan(&generation); err != nil {
		writeError(w, 409, "CATALOG_NOT_READY", "El catálogo aún no está listo.")
		return
	}
	runID, err := randomToken(24)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo iniciar el enriquecimiento.")
		return
	}
	key := id + "/" + kind
	a.identityMu.Lock()
	if _, exists := a.identityCancel[key]; exists {
		a.identityMu.Unlock()
		writeJSON(w, 202, map[string]string{"state": "running"})
		return
	}
	select {
	case a.identitySlots <- struct{}{}:
	default:
		a.identityMu.Unlock()
		writeError(w, 409, "ENRICHMENT_BUSY", "Ya hay otro trabajo de identidad activo.")
		return
	}
	sessionHash := hashToken(sess.Token)
	_, err = a.cfg.DB.Exec(ctx, `INSERT INTO source_identity_jobs(user_id,source_id,kind,consented_at,consent_revoked_at,state,generation,checkpoint_item_id,reason,retry_after,run_id,updated_at)
VALUES($1,$2,$3,now(),NULL,'queued',$4,'','',NULL,$5,now()) ON CONFLICT(user_id,source_id,kind) DO UPDATE SET consented_at=now(),consent_revoked_at=NULL,state='queued',generation=EXCLUDED.generation,checkpoint_item_id=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.checkpoint_item_id ELSE '' END,processed=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.processed ELSE 0 END,linked=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.linked ELSE 0 END,unresolved=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.unresolved ELSE 0 END,ambiguous=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.ambiguous ELSE 0 END,without_imdb=CASE WHEN source_identity_jobs.generation=EXCLUDED.generation THEN source_identity_jobs.without_imdb ELSE 0 END,reason='',retry_after=NULL,run_id=EXCLUDED.run_id,updated_at=now()`, sess.User.ID, id, kind, generation, runID)
	if err != nil {
		<-a.identitySlots
		a.identityMu.Unlock()
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo iniciar el enriquecimiento.")
		return
	}
	if kind == "series" {
		_, _ = a.cfg.DB.Exec(ctx, `UPDATE tmdb_episode_resolutions er SET state='pending',tmdb_series_id=r.canonical_id,updated_at=now() FROM tmdb_item_resolutions r,source_catalog_state cs WHERE er.user_id=$1 AND er.source_id=$2 AND er.generation=$3 AND er.state='paused' AND r.user_id=er.user_id AND r.source_id=er.source_id AND r.kind='series' AND r.item_id=er.series_item_id AND r.fingerprint=er.parent_fingerprint AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id IS NOT NULL AND r.expires_at>now() AND cs.source_id=er.source_id AND cs.active_generation=er.generation AND cs.status='ready' AND EXISTS(SELECT 1 FROM source_identity_jobs j WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind='series' AND j.run_id=$4 AND j.consent_revoked_at IS NULL) AND EXISTS(SELECT 1 FROM sessions s WHERE s.user_id=$1 AND s.token_hash=$5 AND s.idle_expires_at>now() AND s.absolute_expires_at>now())`, sess.User.ID, id, generation, runID, sessionHash)
	}
	jobCtx, jobCancel := context.WithCancel(context.Background())
	a.identityCancel[key] = identityWorker{runID: runID, cancel: jobCancel}
	a.identitySessions[key] = identityConsentSession{runID: runID, tokenHash: sessionHash}
	if !a.startBackground(func() { a.runIdentityEnrichment(jobCtx, sess.User.ID, id, kind, key, runID, sessionHash) }) {
		delete(a.identityCancel, key)
		delete(a.identitySessions, key)
		jobCancel()
		<-a.identitySlots
		a.identityMu.Unlock()
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo iniciar el enriquecimiento")
		return
	}
	a.identityMu.Unlock()
	writeJSON(w, 202, map[string]string{"state": "queued"})
}

func (a *API) revokeIdentityEnrichment(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if !validIdentityKind(kind) {
		writeError(w, 404, "NOT_FOUND", "No se encontró el trabajo de identidad.")
		return
	}
	sess := requestSession(r)
	if _, ok, err := a.private.sourceFor(r.Context(), sess, id); err != nil || !ok {
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	key := id + "/" + kind
	a.identityMu.Lock()
	_, err := a.cfg.DB.Exec(r.Context(), `UPDATE source_identity_jobs SET consent_revoked_at=now(),state='paused',reason='consent_revoked',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND consent_revoked_at IS NULL`, sess.User.ID, id, kind)
	if err != nil {
		a.identityMu.Unlock()
		writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo revocar el consentimiento.")
		return
	}
	if worker, ok := a.identityCancel[key]; ok {
		worker.cancel()
		delete(a.identityCancel, key)
	}
	delete(a.identitySessions, key)
	if kind == "series" {
		prefix := "episode/" + id + "/"
		for k, worker := range a.identityCancel {
			if strings.HasPrefix(k, prefix) {
				worker.cancel()
				delete(a.identityCancel, k)
			}
		}
	}
	a.identityMu.Unlock()
	if kind == "series" {
		_, _ = a.cfg.DB.Exec(r.Context(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND state='pending'`, sess.User.ID, id)
	}
	w.WriteHeader(204)
}

func (a *API) runIdentityEnrichment(ctx context.Context, userID, sourceID, kind, key, runID string, sessionHash []byte) {
	defer func() {
		a.identityMu.Lock()
		if worker, ok := a.identityCancel[key]; ok && worker.runID == runID {
			delete(a.identityCancel, key)
		}
		a.identityMu.Unlock()
		<-a.identitySlots
		resumeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		a.resumePendingEpisodeQueues(resumeCtx)
		cancel()
	}()
	if strings.TrimSpace(a.cfg.TMDBToken) == "" {
		a.pauseIdentityJob(ctx, userID, sourceID, kind, runID, "token_unavailable", nil)
		return
	}
	var generation int64
	var cursor string
	err := a.cfg.DB.QueryRow(ctx, `SELECT generation,checkpoint_item_id FROM source_identity_jobs WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND consented_at IS NOT NULL AND consent_revoked_at IS NULL AND run_id=$4`, userID, sourceID, kind, runID).Scan(&generation, &cursor)
	if err != nil {
		return
	}
	_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET state='running',reason='',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND run_id=$4 AND consent_revoked_at IS NULL`, userID, sourceID, kind, runID)
	for ctx.Err() == nil {
		var hasSession bool
		if e := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token_hash=$2 AND idle_expires_at>now() AND absolute_expires_at>now())`, userID, sessionHash).Scan(&hasSession); e != nil || !hasSession {
			a.pauseIdentityJob(context.Background(), userID, sourceID, kind, runID, "session_expired", nil)
			return
		}
		var currentGeneration int64
		var catalogStatus string
		e := a.cfg.DB.QueryRow(ctx, `SELECT status,active_generation FROM source_catalog_state WHERE source_id=$1`, sourceID).Scan(&catalogStatus, &currentGeneration)
		if errors.Is(e, pgx.ErrNoRows) || e == nil && catalogStatus != "ready" {
			a.pauseIdentityJob(ctx, userID, sourceID, kind, runID, "catalog_not_ready", nil)
			return
		}
		if e != nil {
			a.pauseIdentityJob(ctx, userID, sourceID, kind, runID, "storage_unavailable", nil)
			return
		}
		if currentGeneration != generation {
			_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET state='paused',generation=$5,checkpoint_item_id='',processed=0,linked=0,unresolved=0,ambiguous=0,without_imdb=0,reason='catalog_changed',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND run_id=$4 AND consent_revoked_at IS NULL`, userID, sourceID, kind, runID, currentGeneration)
			return
		}
		rows, err := a.cfg.DB.Query(ctx, `SELECT id,title,release_year,tmdb_id,imdb_id FROM source_catalog_entries WHERE source_id=$1 AND generation=$2 AND kind=$3 AND id>$4 ORDER BY id LIMIT 25`, sourceID, generation, kind, cursor)
		if err != nil {
			a.pauseIdentityJob(ctx, userID, sourceID, kind, runID, "storage_unavailable", nil)
			return
		}
		batch := []identityCatalogRow{}
		for rows.Next() {
			var x identityCatalogRow
			if rows.Scan(&x.id, &x.title, &x.year, &x.tmdb, &x.imdb) == nil {
				x.searchTitle, x.searchYear, x.yearConflict = prepareIdentitySearch(x.title, x.year)
				batch = append(batch, x)
			}
		}
		rows.Close()
		if len(batch) == 0 {
			if kind == "series" {
				a.activatePendingEpisodeQueues(ctx, userID, sourceID, runID, sessionHash, generation)
			}
			_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET state='complete',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND generation=$4 AND run_id=$5 AND consent_revoked_at IS NULL`, userID, sourceID, kind, generation, runID)
			return
		}
		results := make(chan identityWorkResult, len(batch))
		slots := make(chan struct{}, 8)
		groups := make([][]identityCatalogRow, 0, len(batch))
		groupByKey := map[string]int{}
		for _, item := range batch {
			key := identitySearchKey(item)
			if key != "" {
				if index, exists := groupByKey[key]; exists {
					groups[index] = append(groups[index], item)
					continue
				}
				groupByKey[key] = len(groups)
			}
			groups = append(groups, []identityCatalogRow{item})
		}
		var wg sync.WaitGroup
		for _, group := range groups {
			items := append([]identityCatalogRow(nil), group...)
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					results <- identityWorkResult{x: items[0], err: ctx.Err()}
					return
				}
				defer func() { <-slots }()
				leader := a.enrichIdentityItem(ctx, userID, sourceID, kind, items[0], generation, runID, sessionHash)
				results <- leader
				if leader.err != nil {
					return
				}
				for _, follower := range items[1:] {
					results <- a.persistSharedIdentityResult(ctx, userID, sourceID, kind, follower, leader, runID, sessionHash)
				}
			}()
		}
		wg.Wait()
		close(results)
		processed := 0
		linkedTotal, unresolvedTotal, ambiguousTotal, withoutTotal := 0, 0, 0, 0
		var failure *identityWorkResult
		for res := range results {
			if res.err != nil {
				if failure == nil {
					copy := res
					failure = &copy
				}
				continue
			}
			processed++
			linkedTotal += res.linked
			unresolvedTotal += res.unresolved
			ambiguousTotal += res.ambiguous
			withoutTotal += res.without
		}
		if failure != nil {
			reason := failure.reason
			if reason == "" {
				reason = "provider_unavailable"
			}
			var retry *time.Time
			if reason == "rate_limited" || reason == "token_invalid" {
				var t time.Time
				if e := a.cfg.DB.QueryRow(context.Background(), `SELECT retry_after FROM tmdb_provider_cooldowns WHERE scope='global'`).Scan(&t); e == nil {
					retry = &t
				}
			}
			a.pauseIdentityJob(context.Background(), userID, sourceID, kind, runID, reason, retry)
			return
		}
		cursor = batch[len(batch)-1].id
		_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET checkpoint_item_id=$4,processed=processed+$5,linked=linked+$6,unresolved=unresolved+$7,ambiguous=ambiguous+$8,without_imdb=without_imdb+$9,updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND generation=$10 AND run_id=$11 AND consent_revoked_at IS NULL`, userID, sourceID, kind, cursor, processed, linkedTotal, unresolvedTotal, ambiguousTotal, withoutTotal, generation, runID)
		if kind == "series" {
			a.activatePendingEpisodeQueues(ctx, userID, sourceID, runID, sessionHash, generation)
		}
	}
}

func (a *API) persistSharedIdentityResult(ctx context.Context, userID, sourceID, kind string, x identityCatalogRow, leader identityWorkResult, runID string, sessionHash []byte) (out identityWorkResult) {
	out.x = x
	out.status = leader.status
	out.canonicalID = leader.canonicalID
	out.imdbID = leader.imdbID
	out.canonicalYear = leader.canonicalYear
	out.searchKey = leader.searchKey
	identity := metadataIdentity{userID: userID, sourceID: sourceID, kind: kind, itemID: x.id, title: x.searchTitle, year: x.searchYear, tmdbID: x.tmdb, imdbID: x.imdb, fingerprint: metadataFingerprint(x.title, x.year, x.tmdb, x.imdb), searchKey: leader.searchKey}
	expiry, err := a.saveEnrichmentResolution(ctx, identity, x, leader.status, leader.canonicalID, leader.imdbID, leader.canonicalYear, &leader.expiresAt, runID, sessionHash)
	if err != nil {
		out.err = err
		out.reason = "catalog_changed"
		return out
	}
	out.expiresAt = expiry
	switch leader.status {
	case "resolved":
		if leader.imdbID != nil {
			out.linked = 1
		} else {
			out.without = 1
		}
	case "ambiguous":
		out.ambiguous = 1
	default:
		out.unresolved = 1
	}
	return out
}

func terminalIdentityMismatch(err error) bool {
	return errors.Is(err, errProviderIdentityInvalid) || errors.Is(err, errProviderYearMismatch) || errors.Is(err, errProviderNotFound)
}

func (a *API) enrichIdentityItem(ctx context.Context, userID, sourceID, kind string, x identityCatalogRow, generation int64, runID string, sessionHash []byte) (out identityWorkResult) {
	out.x = x
	identity := metadataIdentity{userID: userID, sourceID: sourceID, kind: kind, itemID: x.id, title: x.searchTitle, year: x.searchYear, tmdbID: x.tmdb, imdbID: x.imdb, searchKey: identityNormalizationKey(x)}
	queryComplete := false
	identity.queryComplete = &queryComplete
	identity.fingerprint = metadataFingerprint(x.title, x.year, x.tmdb, x.imdb)
	var existingFingerprint, status, existingSearchKey string
	var existingIMDb *string
	var existingID *int64
	var existingYear *int
	var expires time.Time
	var externalChecked bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT fingerprint,status,canonical_id,imdb_id,expires_at,external_ids_checked,canonical_year,search_key FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND item_id=$4`, userID, sourceID, kind, x.id).Scan(&existingFingerprint, &status, &existingID, &existingIMDb, &expires, &externalChecked, &existingYear, &existingSearchKey); err == nil && existingFingerprint == identity.fingerprint && time.Now().Before(expires) && (status != "resolved" || externalChecked) {
		// A resolution is reusable only when it was computed with the same
		// normalization result. A changed normalization/search key must retry
		// once; direct-ID resolutions also store this signature in search_key.
		desiredSearchKey := identity.searchKey
		cacheKeyMatches := desiredSearchKey == existingSearchKey && (desiredSearchKey == "" || metadataResolutionKeyMatches(desiredSearchKey))
		if cacheKeyMatches {
			out.status = status
			if status == "resolved" {
				if existingIMDb != nil {
					out.linked = 1
				} else {
					out.without = 1
				}
			} else if status == "ambiguous" {
				out.ambiguous = 1
			} else {
				out.unresolved = 1
			}
			out.canonicalID = existingID
			out.imdbID = existingIMDb
			out.canonicalYear = existingYear
			out.expiresAt = expires
			if metadataResolutionKeyMatches(existingSearchKey) {
				out.searchKey = existingSearchKey
			}
			return out
		}
	}
	if existingFingerprint == identity.fingerprint && status == "resolved" && existingID != nil && !externalChecked && time.Now().Before(expires) {
		if imdb, canonicalYear, ok := a.metadata.cachedCanonicalIdentity(ctx, kind, *existingID, identity); ok {
			if _, err := a.saveEnrichmentResolution(ctx, identity, x, "resolved", existingID, imdb, canonicalYear, &expires, runID, sessionHash); err == nil {
				out.status = "resolved"
				out.canonicalID = existingID
				out.imdbID = imdb
				out.canonicalYear = canonicalYear
				out.expiresAt = expires
				if imdb != nil {
					out.linked = 1
				} else {
					out.without = 1
				}
				return out
			}
		}
	}
	if existingFingerprint == identity.fingerprint && status == "resolved" && existingID != nil && !externalChecked && time.Now().Before(expires) && identitySearchKey(x) == "" {
		guard := a.identityTMDBGuard(userID, sourceID, kind, x, generation, runID, sessionHash)
		imdb, canonicalYear, err := a.fetchExternalIdentity(ctx, identity, *existingID, guard)
		if err != nil {
			if terminalIdentityMismatch(err) {
				expiresAt, saveErr := a.saveEnrichmentResolution(ctx, identity, x, "unresolved", nil, nil, nil, nil, runID, sessionHash)
				if saveErr != nil {
					out.err = saveErr
					out.reason = "catalog_changed"
					return out
				}
				out.status = "unresolved"
				out.unresolved = 1
				out.expiresAt = expiresAt
				out.searchKey = identity.searchKey
				return out
			}
			out.err = err
			out.reason = identityProviderReason(err)
			return out
		}
		if _, err = a.saveEnrichmentResolution(ctx, identity, x, "resolved", existingID, imdb, canonicalYear, &expires, runID, sessionHash); err != nil {
			out.err = err
			out.reason = "catalog_changed"
			return out
		}
		out.status = "resolved"
		out.canonicalID = existingID
		out.imdbID = imdb
		out.canonicalYear = canonicalYear
		out.expiresAt = expires
		if x.imdb != nil {
			a.metadata.saveIMDbLookup(ctx, kind, *x.imdb, *existingID, canonicalYear)
		}
		if imdb != nil {
			out.linked = 1
		} else {
			out.without = 1
		}
		return out
	}
	if x.yearConflict {
		expiresAt, err := a.saveEnrichmentResolution(ctx, identity, x, "ambiguous", nil, nil, nil, nil, runID, sessionHash)
		if err != nil {
			out.err = err
			out.reason = "catalog_changed"
			return out
		}
		out.expiresAt = expiresAt
		out.status = "ambiguous"
		out.canonicalID = nil
		out.ambiguous = 1
		return out
	}
	// Reuse a verified canonical TMDB identity/metadata already shared by
	// another variant or account before spending a TMDB request.
	if x.tmdb != nil {
		if imdb, canonicalYear, ok := a.metadata.cachedCanonicalIdentity(ctx, kind, *x.tmdb, identity); ok {
			expiresAt, err := a.saveEnrichmentResolution(ctx, identity, x, "resolved", x.tmdb, imdb, canonicalYear, nil, runID, sessionHash)
			if err != nil {
				out.err = err
				out.reason = "catalog_changed"
				return out
			}
			out.status = "resolved"
			out.canonicalID = x.tmdb
			out.imdbID = imdb
			out.canonicalYear = canonicalYear
			out.expiresAt = expiresAt
			if imdb != nil {
				out.linked = 1
			} else {
				out.without = 1
			}
			return out
		}
	} else if x.imdb != nil {
		if canonicalID, _, ok := a.metadata.readIMDbLookup(ctx, kind, *x.imdb); ok {
			if imdb, canonicalYear, cached := a.metadata.cachedCanonicalIdentity(ctx, kind, canonicalID, identity); cached {
				expiresAt, err := a.saveEnrichmentResolution(ctx, identity, x, "resolved", &canonicalID, imdb, canonicalYear, nil, runID, sessionHash)
				if err != nil {
					out.err = err
					out.reason = "catalog_changed"
					return out
				}
				out.status = "resolved"
				out.canonicalID = &canonicalID
				out.imdbID = imdb
				out.canonicalYear = canonicalYear
				out.expiresAt = expiresAt
				if imdb != nil {
					out.linked = 1
				} else {
					out.without = 1
				}
				return out
			}
		}
	}
	// Exact normalized title-query results can be reused within this private
	// source/type. Resolved values need a verified year; no-year queries only
	// resolve when TMDB returned one exact candidate. Negative results key the
	// exact query, including whether an effective year was sent.
	if searchKey := identitySearchKey(x); searchKey != "" {
		var reusedStatus string
		var reusedID *int64
		var reusedIMDb *string
		var reusedYear *int
		var reusedExpiry time.Time
		err := a.cfg.DB.QueryRow(ctx, `SELECT status,canonical_id,imdb_id,canonical_year,expires_at FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND search_key<>'' AND search_key=$4 AND expires_at>now() AND item_id<>$5 AND ((status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL AND canonical_year IS NOT NULL AND ($6::integer IS NULL OR canonical_year=$6)) OR status IN ('ambiguous','unresolved')) ORDER BY checked_at DESC LIMIT 1`, userID, sourceID, kind, searchKey, x.id, x.searchYear).Scan(&reusedStatus, &reusedID, &reusedIMDb, &reusedYear, &reusedExpiry)
		if err == nil {
			identity.searchKey = searchKey
			if reusedStatus == "resolved" && reusedID != nil {
				if reusedIMDb != nil {
					out.linked = 1
				} else {
					out.without = 1
				}
			} else if reusedStatus == "ambiguous" {
				out.ambiguous = 1
			} else {
				out.unresolved = 1
			}
			if _, err := a.saveEnrichmentResolution(ctx, identity, x, reusedStatus, reusedID, reusedIMDb, reusedYear, &reusedExpiry, runID, sessionHash); err != nil {
				out.err = err
				out.reason = "catalog_changed"
				return out
			}
			out.status = reusedStatus
			out.canonicalID = reusedID
			out.imdbID = reusedIMDb
			out.canonicalYear = reusedYear
			out.expiresAt = reusedExpiry
			out.searchKey = searchKey
			return out
		}
	}
	guard := a.identityTMDBGuard(userID, sourceID, kind, x, generation, runID, sessionHash)
	id, status, err := a.resolveIdentity(ctx, identity, guard)
	if err != nil {
		if errors.Is(err, errProviderNotFound) {
			status = "unresolved"
			id = 0
		} else {
			out.err = err
			out.reason = identityProviderReason(err)
			return out
		}
	}
	identity.searchKey = identityNormalizationKey(x)
	var imdb *string
	var canonicalYear *int
	if status == "resolved" {
		imdb, canonicalYear, err = a.fetchExternalIdentity(ctx, identity, id, guard)
		if err != nil {
			if terminalIdentityMismatch(err) {
				// A provider title/year contradiction is deterministic for this
				// catalog row. Persist a negative decision so workers do not retry
				// it in a loop until the cache expires or the catalog changes.
				status = "unresolved"
				imdb = nil
				canonicalYear = nil
			} else {
				out.err = err
				out.reason = identityProviderReason(err)
				return out
			}
		}
	}
	expiresAt, err := a.saveEnrichmentResolution(ctx, identity, x, status, nullableInt64(id, status), imdb, canonicalYear, nil, runID, sessionHash)
	if err != nil {
		out.err = err
		out.reason = "catalog_changed"
		return out
	}
	if status == "resolved" && id > 0 && x.imdb != nil {
		a.metadata.saveIMDbLookup(ctx, kind, *x.imdb, id, canonicalYear)
	}
	out.status = status
	out.canonicalID = nullableInt64(id, status)
	out.imdbID = imdb
	out.canonicalYear = canonicalYear
	out.searchKey = identity.searchKey
	out.expiresAt = expiresAt
	if status == "resolved" {
		if imdb != nil {
			out.linked = 1
		} else {
			out.without = 1
		}
	} else if status == "ambiguous" {
		out.ambiguous = 1
	} else {
		out.unresolved = 1
	}
	return out
}

func (a *API) identityTMDBGuard(userID, sourceID, kind string, x identityCatalogRow, generation int64, runID string, sessionHash []byte) func(context.Context) error {
	if len(sessionHash) == 0 {
		return a.automaticIdentityGuard(userID, sourceID, kind, x, runID)
	}
	return func(ctx context.Context) error {
		var active bool
		err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(
SELECT 1 FROM source_identity_jobs j
JOIN source_catalog_state cs ON cs.source_id=j.source_id AND cs.status='ready' AND cs.active_generation=$7
JOIN source_catalog_entries e ON e.source_id=cs.source_id AND e.generation=cs.active_generation AND e.kind=j.kind AND e.id=$4
JOIN sessions s ON s.user_id=j.user_id AND s.token_hash=$6 AND s.idle_expires_at>now() AND s.absolute_expires_at>now()
WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind=$3 AND j.run_id=$5 AND j.generation=$7 AND j.state='running' AND j.consented_at IS NOT NULL AND j.consent_revoked_at IS NULL
AND e.title=$8 AND e.release_year IS NOT DISTINCT FROM $9 AND e.tmdb_id IS NOT DISTINCT FROM $10 AND e.imdb_id IS NOT DISTINCT FROM $11)`, userID, sourceID, kind, x.id, runID, sessionHash, generation, x.title, x.year, x.tmdb, x.imdb).Scan(&active)
		if err != nil {
			return err
		}
		if !active {
			return errIdentityConsentInactive
		}
		return nil
	}
}

func identityProviderReason(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	switch {
	case strings.Contains(message, "rate limited"), strings.Contains(message, "cooling down"), strings.Contains(message, "cooldown"):
		return "rate_limited"
	case strings.Contains(message, "token invalid"):
		return "token_invalid"
	case errors.Is(err, errIdentityConsentInactive):
		return "identity_context_changed"
	case strings.Contains(message, "response invalid"):
		return "provider_invalid"
	default:
		return "provider_unavailable"
	}
}

func (a *API) saveEnrichmentResolution(ctx context.Context, v metadataIdentity, x identityCatalogRow, status string, canonical *int64, imdb *string, canonicalYear *int, preserveExpiry *time.Time, runID string, sessionHash []byte) (time.Time, error) {
	if len(sessionHash) == 0 {
		return a.saveAutomaticIdentityResolution(ctx, v, x, status, canonical, imdb, canonicalYear, preserveExpiry, runID)
	}
	ttl := canonicalIdentityTTL
	if status != "resolved" {
		ttl = negativeResolutionTTL
	}
	checked := status == "resolved"
	var expires time.Time
	err := a.cfg.DB.QueryRow(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,imdb_id,canonical_year,search_key,external_ids_checked)
SELECT $1,$2,$3,$4,$5,$6,$7,now(),COALESCE($19::timestamptz,now()+$8::interval),$9,$10,$11,$18
WHERE EXISTS(SELECT 1 FROM source_catalog_state s JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation WHERE s.source_id=$2 AND s.active_generation>0 AND e.kind=$3 AND e.id=$4 AND e.title=$12 AND e.release_year IS NOT DISTINCT FROM $13 AND e.tmdb_id IS NOT DISTINCT FROM $14 AND e.imdb_id IS NOT DISTINCT FROM $15)
AND EXISTS(SELECT 1 FROM source_identity_jobs j WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind=$3 AND j.run_id=$16 AND j.consent_revoked_at IS NULL)
AND EXISTS(SELECT 1 FROM sessions se WHERE se.user_id=$1 AND se.token_hash=$17 AND se.idle_expires_at>now() AND se.absolute_expires_at>now())
ON CONFLICT(user_id,source_id,kind,item_id) DO UPDATE SET fingerprint=EXCLUDED.fingerprint,status=EXCLUDED.status,canonical_id=EXCLUDED.canonical_id,checked_at=now(),expires_at=EXCLUDED.expires_at,imdb_id=EXCLUDED.imdb_id,canonical_year=EXCLUDED.canonical_year,search_key=EXCLUDED.search_key,external_ids_checked=EXCLUDED.external_ids_checked
RETURNING expires_at`, v.userID, v.sourceID, v.kind, v.itemID, v.fingerprint, status, canonical, fmt.Sprintf("%f seconds", ttl.Seconds()), imdb, canonicalYear, v.searchKey, x.title, x.year, x.tmdb, x.imdb, runID, sessionHash, checked, preserveExpiry).Scan(&expires)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, errors.New("identity run or catalog changed")
		}
		return time.Time{}, err
	}
	return expires, nil
}

func nullableID(id int64, status string) any {
	if status != "resolved" {
		return nil
	}
	return id
}
func nullableInt64(id int64, status string) *int64 {
	if status != "resolved" {
		return nil
	}
	return &id
}
func (a *API) pauseIdentityJob(ctx context.Context, u, s, k, runID, reason string, retry *time.Time) {
	_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET state='paused',reason=$5,retry_after=$6,updated_at=now() WHERE user_id=$1 AND source_id=$2 AND kind=$3 AND run_id=$4 AND consent_revoked_at IS NULL`, u, s, k, runID, reason, retry)
}
func episodeIdentityFingerprint(title, parentFingerprint, episodeID string, generation int64, season, number int) string {
	payload := strings.Join([]string{metadataFingerprint(title, nil, nil, nil), parentFingerprint, episodeID, strconv.FormatInt(generation, 10), strconv.Itoa(season), strconv.Itoa(number)}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func (a *API) queueLoadedEpisodeIdentities(ctx context.Context, userID, sourceID, seriesID string, episodes []Episode) {
	if a.cfg.DB == nil || len(episodes) == 0 {
		return
	}
	a.attachAutomaticEpisodeIdentities(ctx, userID, sourceID, seriesID, episodes)
	var seriesTitle, accountKey string
	var year *int
	var providerTMDB *int64
	var providerIMDb *string
	var generation int64
	var runID string
	err := a.cfg.DB.QueryRow(ctx, `SELECT e.title,e.release_year,e.tmdb_id,e.imdb_id,s.active_generation,j.run_id,src.account_key FROM source_catalog_state s JOIN sources src ON src.id=s.source_id AND src.user_id=$3 JOIN source_catalog_entries e ON e.source_id=s.source_id AND e.generation=s.active_generation JOIN source_identity_jobs j ON j.source_id=s.source_id AND j.user_id=$3 AND j.kind='series' AND j.consent_revoked_at IS NULL WHERE s.source_id=$1 AND e.kind='series' AND e.id=$2 AND j.consented_at IS NOT NULL`, sourceID, seriesID, userID).Scan(&seriesTitle, &year, &providerTMDB, &providerIMDb, &generation, &runID, &accountKey)
	if err != nil || generation <= 0 || runID == "" {
		return
	}
	consentKey := sourceID + "/series"
	a.identityMu.Lock()
	consentSession, sessionOK := a.identitySessions[consentKey]
	a.identityMu.Unlock()
	if !sessionOK || consentSession.runID != runID {
		return
	}
	sessionHash := consentSession.tokenHash
	parentFingerprint := metadataFingerprint(seriesTitle, year, providerTMDB, providerIMDb)
	var parent sql.NullInt64
	_ = a.cfg.DB.QueryRow(ctx, `SELECT canonical_id FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id=$3 AND fingerprint=$4 AND status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL AND expires_at>now()`, userID, sourceID, seriesID, parentFingerprint).Scan(&parent)
	ids := make([]string, 0, len(episodes))
	batch := &pgx.Batch{}
	for _, ep := range episodes {
		if ep.Season < 0 || ep.Episode < 0 || !numericID(ep.ID) {
			continue
		}
		fp := episodeIdentityFingerprint(ep.Title, parentFingerprint, ep.ID, generation, ep.Season, ep.Episode)
		ids = append(ids, ep.ID)
		var parentID any
		if parent.Valid {
			parentID = parent.Int64
		}
		contentKey := ep.ContentKey
		if contentKey == "" && accountKey != "" && len(a.cfg.IdentityKey) > 0 {
			contentKey = stableContentKey(a.cfg.IdentityKey, accountKey, "episode", ep.ID)
		}
		batch.Queue(`INSERT INTO tmdb_episode_resolutions(user_id,source_id,series_item_id,episode_item_id,fingerprint,parent_fingerprint,generation,tmdb_series_id,season_number,episode_number,state,content_key) SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'pending',$11 WHERE EXISTS(SELECT 1 FROM source_catalog_state WHERE source_id=$2 AND active_generation=$7 AND status='ready') ON CONFLICT(user_id,source_id,series_item_id,episode_item_id) DO UPDATE SET fingerprint=EXCLUDED.fingerprint,parent_fingerprint=EXCLUDED.parent_fingerprint,generation=EXCLUDED.generation,tmdb_series_id=EXCLUDED.tmdb_series_id,season_number=EXCLUDED.season_number,episode_number=EXCLUDED.episode_number,content_key=EXCLUDED.content_key,state=CASE WHEN tmdb_episode_resolutions.state='paused' AND tmdb_episode_resolutions.fingerprint=EXCLUDED.fingerprint AND tmdb_episode_resolutions.parent_fingerprint=EXCLUDED.parent_fingerprint AND tmdb_episode_resolutions.generation=EXCLUDED.generation AND tmdb_episode_resolutions.season_number=EXCLUDED.season_number AND tmdb_episode_resolutions.episode_number=EXCLUDED.episode_number THEN 'paused' ELSE 'pending' END,imdb_id=NULL,tmdb_episode_id=NULL,updated_at=now() WHERE tmdb_episode_resolutions.fingerprint<>EXCLUDED.fingerprint OR tmdb_episode_resolutions.parent_fingerprint<>EXCLUDED.parent_fingerprint OR tmdb_episode_resolutions.generation<>EXCLUDED.generation OR tmdb_episode_resolutions.tmdb_series_id IS DISTINCT FROM EXCLUDED.tmdb_series_id OR tmdb_episode_resolutions.season_number<>EXCLUDED.season_number OR tmdb_episode_resolutions.episode_number<>EXCLUDED.episode_number`, userID, sourceID, seriesID, ep.ID, fp, parentFingerprint, generation, parentID, ep.Season, ep.Episode, contentKey)
	}
	if len(ids) == 0 {
		return
	}
	br := a.cfg.DB.SendBatch(ctx, batch)
	for range ids {
		if _, e := br.Exec(); e != nil {
			_ = br.Close()
			return
		}
	}
	if br.Close() != nil {
		return
	}
	rows, e := a.cfg.DB.Query(ctx, `SELECT episode_item_id,fingerprint,imdb_id,state,parent_fingerprint,generation,season_number,episode_number FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND episode_item_id=ANY($4::text[])`, userID, sourceID, seriesID, ids)
	if e == nil {
		defer rows.Close()
		records := map[string]struct {
			fp              string
			imdb            *string
			state, parentFP string
			generation      int64
			season, number  int
		}{}
		for rows.Next() {
			var id, fp, state, parentFP string
			var imdb *string
			var gen int64
			var season, num int
			if rows.Scan(&id, &fp, &imdb, &state, &parentFP, &gen, &season, &num) == nil {
				records[id] = struct {
					fp              string
					imdb            *string
					state, parentFP string
					generation      int64
					season, number  int
				}{fp, imdb, state, parentFP, gen, season, num}
			}
		}
		for i := range episodes {
			rec, ok := records[episodes[i].ID]
			if !ok || rec.state != "resolved" || rec.imdb == nil {
				continue
			}
			expected := episodeIdentityFingerprint(episodes[i].Title, parentFingerprint, episodes[i].ID, generation, episodes[i].Season, episodes[i].Episode)
			if rec.fp == expected && rec.parentFP == parentFingerprint && rec.generation == generation && rec.season == episodes[i].Season && rec.number == episodes[i].Episode {
				episodes[i].ExternalID = *rec.imdb
			}
		}
	}
	a.activatePendingEpisodeQueues(ctx, userID, sourceID, runID, sessionHash, generation)
}

func (a *API) startEpisodeIdentityWorker(userID, sourceID, seriesID, runID, parentFingerprint string, sessionHash []byte, generation int64) {
	key := "episode/" + sourceID + "/" + seriesID
	a.identityMu.Lock()
	if current, ok := a.identityCancel[key]; ok {
		if current.runID != runID {
			current.cancel()
		}
		a.identityMu.Unlock()
		return
	}
	// Admission happens before goroutine creation. If the global identity slot is
	// occupied, the pending rows remain in PostgreSQL for the next scheduler pass.
	select {
	case a.identitySlots <- struct{}{}:
	default:
		a.identityMu.Unlock()
		return
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	a.identityCancel[key] = identityWorker{runID: runID, cancel: cancel}
	if !a.startBackground(func() {
		a.runEpisodeIdentityQueue(jobCtx, userID, sourceID, seriesID, key, runID, parentFingerprint, sessionHash, generation)
	}) {
		delete(a.identityCancel, key)
		cancel()
		<-a.identitySlots
		a.identityMu.Unlock()
		return
	}
	a.identityMu.Unlock()
}

func (a *API) activatePendingEpisodeQueues(ctx context.Context, userID, sourceID, runID string, sessionHash []byte, generation int64) {
	if a.metadata.checkCooldown(ctx) {
		return
	}
	rows, err := a.cfg.DB.Query(ctx, `SELECT DISTINCT er.series_item_id,er.parent_fingerprint FROM tmdb_episode_resolutions er JOIN tmdb_item_resolutions r ON r.user_id=er.user_id AND r.source_id=er.source_id AND r.kind='series' AND r.item_id=er.series_item_id AND r.fingerprint=er.parent_fingerprint AND r.status='resolved' AND r.external_ids_checked=true AND r.canonical_id IS NOT NULL AND r.expires_at>now() JOIN source_catalog_state cs ON cs.source_id=er.source_id AND cs.active_generation=er.generation AND cs.status='ready' WHERE er.user_id=$1 AND er.source_id=$2 AND er.generation=$3 AND er.state='pending'`, userID, sourceID, generation)
	if err != nil {
		return
	}
	type pendingSeries struct{ id, fingerprint string }
	pending := []pendingSeries{}
	for rows.Next() {
		var p pendingSeries
		if rows.Scan(&p.id, &p.fingerprint) == nil {
			pending = append(pending, p)
		}
	}
	rows.Close()
	for _, p := range pending {
		a.startEpisodeIdentityWorker(userID, sourceID, p.id, runID, p.fingerprint, sessionHash, generation)
	}
}

func (a *API) activatePendingEpisodeQueuesForIdentity(ctx context.Context, v metadataIdentity) {
	var runID string
	var generation int64
	if err := a.cfg.DB.QueryRow(ctx, `SELECT j.run_id,s.active_generation FROM source_identity_jobs j JOIN source_catalog_state s ON s.source_id=j.source_id AND s.status='ready' WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind='series' AND j.state IN ('running','complete') AND j.consent_revoked_at IS NULL AND j.consented_at IS NOT NULL`, v.userID, v.sourceID).Scan(&runID, &generation); err != nil || runID == "" {
		return
	}
	key := v.sourceID + "/series"
	a.identityMu.Lock()
	consentSession, ok := a.identitySessions[key]
	a.identityMu.Unlock()
	if !ok || consentSession.runID != runID {
		return
	}
	a.activatePendingEpisodeQueues(ctx, v.userID, v.sourceID, runID, consentSession.tokenHash, generation)
}

func (a *API) resumePendingEpisodeQueues(ctx context.Context) {
	type activeConsent struct {
		sourceID string
		consent  identityConsentSession
	}
	a.identityMu.Lock()
	active := make([]activeConsent, 0, len(a.identitySessions))
	for key, consent := range a.identitySessions {
		if strings.HasSuffix(key, "/series") {
			active = append(active, activeConsent{sourceID: strings.TrimSuffix(key, "/series"), consent: consent})
		}
	}
	a.identityMu.Unlock()
	for _, item := range active {
		var userID string
		var generation int64
		var state string
		err := a.cfg.DB.QueryRow(ctx, `SELECT j.user_id,j.state,s.active_generation FROM source_identity_jobs j JOIN source_catalog_state s ON s.source_id=j.source_id AND s.status='ready' WHERE j.source_id=$1 AND j.kind='series' AND j.run_id=$2 AND j.consent_revoked_at IS NULL AND j.consented_at IS NOT NULL AND j.state IN ('running','complete')`, item.sourceID, item.consent.runID).Scan(&userID, &state, &generation)
		if err != nil || userID == "" || generation <= 0 {
			continue
		}
		var activeSession bool
		if err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token_hash=$2 AND idle_expires_at>now() AND absolute_expires_at>now())`, userID, item.consent.tokenHash).Scan(&activeSession); err != nil || !activeSession {
			continue
		}
		a.activatePendingEpisodeQueues(ctx, userID, item.sourceID, item.consent.runID, item.consent.tokenHash, generation)
	}
}

func (a *API) episodeIdentityRunActive(ctx context.Context, userID, sourceID, seriesID, parentFingerprint, runID string, sessionHash []byte, generation int64) (bool, error) {
	var active bool
	err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s JOIN source_identity_jobs j ON j.user_id=s.user_id WHERE s.user_id=$1 AND s.token_hash=$2 AND s.idle_expires_at>now() AND s.absolute_expires_at>now() AND j.source_id=$3 AND j.kind='series' AND j.run_id=$4 AND j.consented_at IS NOT NULL AND j.consent_revoked_at IS NULL AND j.state IN ('running','complete') AND EXISTS(SELECT 1 FROM source_catalog_state cs WHERE cs.source_id=$3 AND cs.active_generation=$5 AND cs.status='ready') AND EXISTS(SELECT 1 FROM tmdb_episode_resolutions er WHERE er.user_id=$1 AND er.source_id=$3 AND er.series_item_id=$6 AND er.generation=$5 AND er.parent_fingerprint=$7 AND er.state='pending'))`, userID, sessionHash, sourceID, runID, generation, seriesID, parentFingerprint).Scan(&active)
	return active, err
}

func (a *API) runEpisodeIdentityQueue(ctx context.Context, userID, sourceID, seriesID, key, runID, parentFingerprint string, sessionHash []byte, generation int64) {
	defer func() {
		a.identityMu.Lock()
		if worker, ok := a.identityCancel[key]; ok && worker.runID == runID {
			delete(a.identityCancel, key)
		}
		a.identityMu.Unlock()
		<-a.identitySlots
		resumeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		a.resumePendingEpisodeQueues(resumeCtx)
		cancel()
	}()
	if strings.TrimSpace(a.cfg.TMDBToken) == "" {
		return
	}
	for ctx.Err() == nil {
		var err error
		var sessionOK, consented, generationOK bool
		err = a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token_hash=$2 AND idle_expires_at>now() AND absolute_expires_at>now()), EXISTS(SELECT 1 FROM source_identity_jobs WHERE user_id=$1 AND source_id=$3 AND kind='series' AND consented_at IS NOT NULL AND consent_revoked_at IS NULL AND run_id=$4), EXISTS(SELECT 1 FROM source_catalog_state WHERE source_id=$3 AND active_generation=$5 AND status='ready')`, userID, sessionHash, sourceID, runID, generation).Scan(&sessionOK, &consented, &generationOK)
		if err != nil || !sessionOK || !consented || !generationOK {
			_, _ = a.cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND state='pending' AND generation=$4 AND parent_fingerprint=$5`, userID, sourceID, seriesID, generation, parentFingerprint)
			return
		}
		var parentID int64
		err = a.cfg.DB.QueryRow(ctx, `SELECT canonical_id FROM tmdb_item_resolutions WHERE user_id=$1 AND source_id=$2 AND kind='series' AND item_id=$3 AND fingerprint=$4 AND status='resolved' AND external_ids_checked=true AND canonical_id IS NOT NULL AND expires_at>now()`, userID, sourceID, seriesID, parentFingerprint).Scan(&parentID)
		if errors.Is(err, pgx.ErrNoRows) {
			timer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				continue
			}
		}
		if err != nil {
			return
		}
		_, _ = a.cfg.DB.Exec(ctx, `UPDATE tmdb_episode_resolutions er SET tmdb_series_id=$6,updated_at=now() WHERE er.user_id=$1 AND er.source_id=$2 AND er.series_item_id=$3 AND er.state='pending' AND er.generation=$4 AND er.parent_fingerprint=$5 AND er.tmdb_series_id IS NULL AND EXISTS(SELECT 1 FROM source_catalog_state sc WHERE sc.source_id=$2 AND sc.active_generation=$4 AND sc.status='ready') AND EXISTS(SELECT 1 FROM source_identity_jobs j WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind='series' AND j.run_id=$7 AND j.consent_revoked_at IS NULL) AND EXISTS(SELECT 1 FROM sessions s WHERE s.user_id=$1 AND s.token_hash=$8 AND s.idle_expires_at>now() AND s.absolute_expires_at>now())`, userID, sourceID, seriesID, generation, parentFingerprint, parentID, runID, sessionHash)
		var epID string
		var season, episode int
		var epFingerprint string
		err = a.cfg.DB.QueryRow(ctx, `SELECT episode_item_id,season_number,episode_number,fingerprint FROM tmdb_episode_resolutions WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND state='pending' AND generation=$4 AND parent_fingerprint=$5 ORDER BY season_number,episode_number LIMIT 1`, userID, sourceID, seriesID, generation, parentFingerprint).Scan(&epID, &season, &episode, &epFingerprint)
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		if err != nil {
			return
		}
		payload, err := a.metadata.tmdbGETGuarded(ctx, fmt.Sprintf("/tv/%d/season/%d/episode/%d/external_ids", parentID, season, episode), nil, func(guardCtx context.Context) error {
			active, guardErr := a.episodeIdentityRunActive(guardCtx, userID, sourceID, seriesID, parentFingerprint, runID, sessionHash, generation)
			if guardErr != nil {
				return guardErr
			}
			if !active {
				return errIdentityConsentInactive
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, errIdentityConsentInactive) {
				_, _ = a.cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND state='pending' AND generation=$4 AND parent_fingerprint=$5`, userID, sourceID, seriesID, generation, parentFingerprint)
				return
			}
			_, _ = a.cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND state='pending' AND generation=$4 AND parent_fingerprint=$5`, userID, sourceID, seriesID, generation, parentFingerprint)
			return
		}
		id, ok := numberID(payload["id"])
		if !ok {
			_, _ = a.cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE user_id=$1 AND source_id=$2 AND series_item_id=$3 AND state='pending' AND generation=$4 AND parent_fingerprint=$5`, userID, sourceID, seriesID, generation, parentFingerprint)
			return
		}
		var imdb *string
		if value, _ := payload["imdb_id"].(string); imdbPattern.MatchString(value) {
			imdb = &value
		}
		state := "unresolved"
		if imdb != nil {
			state = "resolved"
		}
		_, _ = a.cfg.DB.Exec(ctx, `UPDATE tmdb_episode_resolutions er SET tmdb_episode_id=$6,imdb_id=$7,state=$8,checked_at=now(),updated_at=now() WHERE er.user_id=$1 AND er.source_id=$2 AND er.series_item_id=$3 AND er.episode_item_id=$4 AND er.fingerprint=$5 AND er.generation=$9 AND er.parent_fingerprint=$10 AND er.tmdb_series_id=$11 AND EXISTS(SELECT 1 FROM source_catalog_state sc WHERE sc.source_id=$2 AND sc.active_generation=$9 AND sc.status='ready') AND EXISTS(SELECT 1 FROM source_identity_jobs j WHERE j.user_id=$1 AND j.source_id=$2 AND j.kind='series' AND j.run_id=$12 AND j.consent_revoked_at IS NULL) AND EXISTS(SELECT 1 FROM sessions s WHERE s.user_id=$1 AND s.token_hash=$13 AND s.idle_expires_at>now() AND s.absolute_expires_at>now())`, userID, sourceID, seriesID, epID, epFingerprint, id, imdb, state, generation, parentFingerprint, parentID, runID, sessionHash)
	}
}

func (a *API) resolveIdentity(ctx context.Context, v metadataIdentity, beforeRequest func(context.Context) error) (int64, string, error) {
	if v.tmdbID != nil {
		return *v.tmdbID, "resolved", nil
	}
	return a.metadata.resolveGuarded(ctx, v, beforeRequest)
}

func (a *API) fetchExternalIdentity(ctx context.Context, identity metadataIdentity, id int64, beforeRequest func(context.Context) error) (*string, *int, error) {
	kind := identity.kind
	path := fmt.Sprintf("/%s/%d", map[string]string{"movie": "movie", "series": "tv"}[kind], id)
	payload, err := a.metadata.tmdbGETGuarded(ctx, path, url.Values{"language": {metadataLanguage}, "append_to_response": {"external_ids,credits"}}, beforeRequest)
	if err != nil {
		return nil, nil, err
	}
	if got, _ := numberID(payload["id"]); got != id {
		return nil, nil, errors.New("provider identity mismatch")
	}
	titleKey, originalKey := "title", "original_title"
	if kind == "series" {
		titleKey, originalKey = "name", "original_name"
	}
	canonicalTitle, _ := payload[titleKey].(string)
	originalTitle, _ := payload[originalKey].(string)
	// Ensure the chosen search candidate still matches its verified detail.
	// The job's input title is intentionally not sent through this request.
	want := normalizeMetadataTitle(identity.title)
	if want == "" || (normalizeMetadataTitle(canonicalTitle) != want && normalizeMetadataTitle(originalTitle) != want) {
		return nil, nil, errProviderIdentityInvalid
	}
	dateKey := "release_date"
	if kind == "series" {
		dateKey = "first_air_date"
	}
	date, _ := payload[dateKey].(string)
	year := yearFromDate(date)
	if identity.year != nil && year != *identity.year {
		return nil, nil, errProviderYearMismatch
	}
	var yearPtr *int
	if year > 0 {
		yearPtr = &year
	}
	ids, ok := payload["external_ids"].(map[string]any)
	if !ok {
		return nil, nil, errProviderResponseInvalid
	}
	imdbValue, _ := ids["imdb_id"].(string)
	var imdbPtr *string
	if imdbPattern.MatchString(imdbValue) {
		value := imdbValue
		imdbPtr = &value
	} else {
		imdbValue = ""
	}
	// The same verified detail response also contains the localized metadata.
	// Cache it only when the response includes credits and genres; canonical
	// IMDb/year metadata is shared across variants even if payload is partial.
	_, hasCredits := payload["credits"].(map[string]any)
	_, hasGenres := payload["genres"].([]any)
	if hasCredits && hasGenres && a.cfg.DB != nil {
		record := normalizeTMDBRecord(kind, payload)
		if data, marshalErr := json.Marshal(record); marshalErr == nil {
			_, _ = a.cfg.DB.Exec(ctx, `INSERT INTO tmdb_metadata_cache(kind,canonical_id,language,payload,fetched_at,expires_at)
VALUES($1,$2,$3,$4::jsonb,now(),now()+interval '7 days') ON CONFLICT(kind,canonical_id,language) DO UPDATE
SET payload=EXCLUDED.payload,fetched_at=EXCLUDED.fetched_at,expires_at=EXCLUDED.expires_at`, kind, id, metadataLanguage, string(data))
		}
	}
	a.metadata.saveCanonicalIdentity(ctx, kind, id, imdbPtr, yearPtr, true)
	if imdbPtr == nil {
		return nil, yearPtr, nil
	}
	return imdbPtr, yearPtr, nil
}

var _ = strconv.Itoa
