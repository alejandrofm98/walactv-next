package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

const (
	diagnosticNone                = "none"
	diagnosticUpstreamStatus      = "upstream_status"
	diagnosticTimeout             = "timeout"
	diagnosticDNSConnection       = "dns_connection"
	diagnosticTLS                 = "tls"
	diagnosticDestinationRejected = "destination_rejected"
	diagnosticRedirectLimit       = "redirect_limit"
	diagnosticInvalidResponse     = "invalid_response"
	diagnosticUnknown             = "unknown"
	diagnosticTranscoderFailed    = "transcoder_failed"
)

const (
	playbackLeaseDuration = 90 * time.Second
	mediaUpstreamRetries  = 1
	mediaBodyIdleTimeout  = 15 * time.Second
)

type idleTimeoutReadCloser struct {
	reader   io.ReadCloser
	timer    *time.Timer
	duration time.Duration
	cancel   context.CancelFunc
	mu       sync.Mutex
	timedOut bool
	closed   bool
}

func newIdleTimeoutReadCloser(reader io.ReadCloser, duration time.Duration, cancel context.CancelFunc) *idleTimeoutReadCloser {
	wrapped := &idleTimeoutReadCloser{reader: reader, duration: duration, cancel: cancel}
	wrapped.timer = time.AfterFunc(duration, func() {
		wrapped.mu.Lock()
		if wrapped.closed {
			wrapped.mu.Unlock()
			return
		}
		wrapped.timedOut = true
		wrapped.mu.Unlock()
		cancel()
	})
	return wrapped
}

func (r *idleTimeoutReadCloser) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.timer.Reset(r.duration)
	}
	if err != nil {
		r.mu.Lock()
		timedOut := r.timedOut
		r.mu.Unlock()
		if timedOut {
			return n, context.DeadlineExceeded
		}
	}
	return n, err
}

func (r *idleTimeoutReadCloser) Close() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.timer.Stop()
	return r.reader.Close()
}

type mediaAttemptKey struct{}

type mediaAttempt struct {
	mu    sync.Mutex
	cause string
}

func (a *mediaAttempt) setCause(cause string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.cause = cause
	a.mu.Unlock()
}

func (a *mediaAttempt) getCause() string {
	if a == nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cause
}

type mediaPolicyError struct {
	cause string
}

func (e mediaPolicyError) Error() string { return "media request rejected by policy" }

type PlaybackView struct {
	ID           string    `json:"id"`
	URL          string    `json:"url"`
	Format       string    `json:"format"`
	Title        string    `json:"title"`
	ContentKey   string    `json:"contentKey"`
	IdentityKeys []string  `json:"identityKeys,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

func (a *API) createPlayback(w http.ResponseWriter, r *http.Request) {
	var input struct {
		SourceID string `json:"sourceId"`
		Kind     string `json:"kind"`
		ItemID   string `json:"itemId"`
		SeriesID string `json:"seriesId"`
	}
	if decodeJSON(w, r, &input) != nil || !numericID(input.ItemID) || !(input.Kind == "live" || input.Kind == "movie" || input.Kind == "episode") {
		writeError(w, 400, "INVALID_INPUT", "Solicitud de reproducción no válida.")
		return
	}
	sess := requestSession(r)
	src, ok, err := a.private.sourceFor(r.Context(), sess, input.SourceID)
	if !ok {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
		} else {
			writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		}
		return
	}
	if err := a.private.ensureSourceActive(r.Context(), src); err != nil {
		if errors.Is(err, errSourceStore) {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo validar la fuente guardada.")
		} else {
			providerError(w, err)
		}
		return
	}
	var title, key, ext string
	var selectedEpisode *Episode
	var streamCandidateURL string
	if input.Kind == "episode" {
		if !numericID(input.SeriesID) {
			writeError(w, 400, "INVALID_INPUT", "Solicitud de episodio no válida.")
			return
		}
		data, err := a.private.episodes(r.Context(), src, input.SeriesID)
		if err != nil {
			providerError(w, err)
			return
		}
		for _, ep := range data.episodes[input.SeriesID] {
			if ep.ID == input.ItemID {
				title, key, ext = ep.Title, ep.ContentKey, ep.ContainerExtension
				episode := ep
				selectedEpisode = &episode
				break
			}
		}
	} else {
		var candidate CatalogItem
		var exists bool
		if a.cfg.DB != nil {
			candidate, exists, err = a.private.dbCatalogItem(r.Context(), src, input.Kind, input.ItemID)
			if err != nil {
				writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el elemento del catálogo.")
				return
			}
		} else {
			candidate, exists = a.private.authorizedItem(src.ID, input.Kind, input.ItemID)
		}
		if !exists || a.cfg.DB == nil && !numericID(candidate.CategoryID) {
			writeError(w, 404, "NOT_FOUND", "No se encontró el elemento del catálogo.")
			return
		}
		if a.cfg.DB != nil {
			title, key, ext = candidate.Title, candidate.ContentKey, candidate.ContainerExtension
		} else {
			data, err := a.private.catalog(r.Context(), src, input.Kind, candidate.CategoryID)
			if err != nil {
				providerError(w, err)
				return
			}
			for _, item := range data.items[input.Kind+":"+candidate.CategoryID] {
				if item.ID == input.ItemID && item.Kind == input.Kind {
					title, key, ext = item.Title, item.ContentKey, item.ContainerExtension
					streamCandidateURL = item.URL
					break
				}
			}
		}
	}
	if title == "" {
		writeError(w, 404, "NOT_FOUND", "No se encontró el elemento del catálogo.")
		return
	}
	if input.Kind == "live" && !src.isM3U() {
		ext = "m3u8"
	}
	if !validPlaybackExtension(ext) {
		writeError(w, 415, "UNSUPPORTED_FORMAT", "El formato de medio del proveedor no es compatible.")
		return
	}
	var upstream string
	if src.isM3U() {
		if input.Kind == "episode" {
			if selectedEpisode != nil {
				upstream = selectedEpisode.URL
			}
		} else if a.cfg.DB != nil {
			var streamErr error
			upstream, streamErr = a.private.dbCatalogStreamURL(r.Context(), src, input.Kind, input.ItemID)
			if streamErr != nil {
				if errors.Is(streamErr, errCatalog) {
					writeError(w, 404, "NOT_FOUND", "No se encontró el medio del catálogo.")
				} else {
					writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el medio guardado.")
				}
				return
			}
		} else {
			upstream = streamCandidateURL
		}
		if upstream == "" {
			writeError(w, 404, "NOT_FOUND", "No se encontró el medio del catálogo.")
			return
		}
	} else {
		var err error
		upstream, err = providerMediaURL(src, input.Kind, input.ItemID, ext)
		if err != nil {
			writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
			return
		}
	}
	rootURL, err := url.Parse(upstream)
	if err != nil || !a.private.allowedHost(rootURL.Hostname()) || !a.private.validMediaURL(rootURL) {
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	format := "file"
	if ext == "m3u8" {
		format = "hls"
	}
	id, err := randomToken(18)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo iniciar la reproducción.")
		return
	}
	asset, err := randomToken(18)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo iniciar la reproducción.")
		return
	}
	playCtx, cancel := context.WithCancel(context.Background())
	mediaCtx, mediaCancel := context.WithCancel(playCtx)
	now := time.Now()
	if input.Kind == "live" {
		a.private.hydrateLiveHealth(r.Context(), src.ID)
	}
	traktIdentity := a.resolveTraktPlaybackIdentity(r.Context(), sess.User.ID, src.ID, input.Kind, input.ItemID, input.SeriesID, selectedEpisode)
	resumeIdentity := a.resolvePlaybackIdentity(r.Context(), sess.User.ID, src.ID, input.Kind, input.ItemID, input.SeriesID, selectedEpisode)
	season, episodeNumber := 0, 0
	if selectedEpisode != nil {
		season, episodeNumber = selectedEpisode.Season, selectedEpisode.Episode
	}
	p := &playback{ID: id, UserID: sess.User.ID, SessionHash: hex.EncodeToString(hashToken(sess.Token)), SourceID: src.ID, Fingerprint: src.Fingerprint, ExpiresAt: minTime(now.Add(playbackLeaseDuration), minTime(sess.Absolute, src.AbsoluteExpiresAt)), StartedAt: now, Title: title, Kind: input.Kind, ItemID: input.ItemID, ContentKey: key, TraktIdentity: traktIdentity, MediaIdentity: resumeIdentity, Season: season, Episode: episodeNumber, Format: format, RootAsset: asset, Assets: map[string]string{asset: upstream}, AssetByURL: map[string]string{upstream: asset}, AssetUsed: map[string]time.Time{asset: now}, Ctx: playCtx, Cancel: cancel, Done: make(chan struct{}), MediaCtx: mediaCtx, MediaCancel: mediaCancel}
	a.private.storeMu.Lock()
	checkCtx, checkCancel := context.WithTimeout(r.Context(), 5*time.Second)
	if err := a.private.checkSourceSession(checkCtx, sess); err != nil {
		checkCancel()
		a.private.storeMu.Unlock()
		cancel()
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo verificar la sesión.")
		}
		return
	}
	checkCancel()
	a.private.mu.Lock()
	if a.private.shuttingDown {
		a.private.mu.Unlock()
		a.private.storeMu.Unlock()
		cancel()
		writeError(w, http.StatusServiceUnavailable, "SHUTTING_DOWN", "El servicio se está cerrando.")
		return
	}
	for existingID, existing := range a.private.playbacks {
		if time.Now().After(existing.ExpiresAt) {
			a.private.releasePlaybackLocked(existingID)
		}
	}
	if a.private.sources[src.ID] != src || time.Now().After(src.ExpiresAt) {
		a.private.mu.Unlock()
		a.private.storeMu.Unlock()
		cancel()
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	active := a.private.leases[src.Fingerprint]
	if len(active) >= src.MaxConnections {
		a.private.mu.Unlock()
		a.private.storeMu.Unlock()
		cancel()
		writeError(w, 409, "PLAYBACK_LIMIT", "Esta cuenta del proveedor ya está en uso.")
		return
	}
	if active == nil {
		active = map[string]struct{}{}
		a.private.leases[src.Fingerprint] = active
	}
	active[id] = struct{}{}
	a.private.playbacks[id] = p
	expiresAt := p.ExpiresAt
	identityKeys := mergeTraktProgressKeys(traktIdentityKeys(resumeIdentity), traktIdentityKeys(traktIdentity))
	a.private.mu.Unlock()
	a.private.storeMu.Unlock()
	writeJSON(w, 201, PlaybackView{ID: id, URL: "/api/v1/media/" + id + "/" + asset, Format: format, Title: title, ContentKey: key, IdentityKeys: identityKeys, ExpiresAt: expiresAt})
}

func (a *API) heartbeatPlayback(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	id := r.PathValue("id")
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) {
		writeError(w, 404, "NOT_FOUND", "No se encontró la reproducción.")
		return
	}
	src := a.private.sources[p.SourceID]
	if src == nil || src.UserID != sess.User.ID {
		a.private.releasePlaybackLocked(id)
		writeError(w, 404, "NOT_FOUND", "No se encontró la reproducción.")
		return
	}
	now := time.Now()
	p.ExpiresAt = minTime(now.Add(playbackLeaseDuration), minTime(sess.Absolute, src.AbsoluteExpiresAt))
	src.Activity = now
	src.ExpiresAt = minTime(now.Add(30*time.Minute), minTime(sess.Absolute, src.AbsoluteExpiresAt))
	w.WriteHeader(204)
}

func (a *API) playbackDiagnostic(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	id := r.PathValue("id")
	w.Header().Set("Cache-Control", "no-store")
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la reproducción.")
		return
	}
	src := a.private.sources[p.SourceID]
	if src == nil || src.UserID != sess.User.ID || time.Now().After(src.ExpiresAt) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la reproducción.")
		return
	}
	diagnostic := p.Diagnostic
	if diagnostic.Cause == "" {
		diagnostic.Cause = diagnosticNone
	}
	diagnostic.LastFailure = p.LastFailure
	writeJSON(w, http.StatusOK, diagnostic)
}

func (a *API) deletePlayback(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	id := r.PathValue("id")
	a.private.mu.Lock()
	p := a.private.playbacks[id]
	if p != nil && p.UserID != sess.User.ID {
		a.private.mu.Unlock()
		writeError(w, 404, "NOT_FOUND", "No se encontró la reproducción.")
		return
	}
	if p != nil {
		a.private.releasePlaybackLocked(id)
	}
	a.private.mu.Unlock()
	if p != nil && p.Done != nil {
		select {
		case <-p.Done:
		case <-time.After(5 * time.Second):
			writeError(w, 504, "PLAYBACK_CLOSING", "Las solicitudes de reproducción aún se están cerrando.")
			return
		}
	}
	w.WriteHeader(204)
}

func (a *API) proxyMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método de medio no compatible.")
		return
	}
	sess := requestSession(r)
	id, assetID := r.PathValue("playback"), r.PathValue("asset")
	a.private.mu.Lock()
	p := a.private.playbacks[id]
	if p == nil || p.UserID != sess.User.ID || p.Closing || time.Now().After(p.ExpiresAt) {
		a.private.mu.Unlock()
		writeError(w, 404, "NOT_FOUND", "No se encontró el medio.")
		return
	}
	if p.VOD != nil {
		a.private.mu.Unlock()
		writeError(w, http.StatusConflict, "TRANSCODING_ACTIVE", "La reproducción está usando la versión compatible")
		return
	}
	src := a.private.sources[p.SourceID]
	upstream := p.Assets[assetID]
	if src == nil || src.UserID != sess.User.ID || time.Now().After(src.ExpiresAt) || upstream == "" {
		a.private.mu.Unlock()
		writeError(w, 404, "NOT_FOUND", "No se encontró el medio.")
		return
	}
	p.Active++
	if p.AssetUsed != nil {
		p.AssetUsed[assetID] = time.Now()
	}
	if assetID == p.RootAsset {
		p.DiagnosticGeneration++
		p.Diagnostic = PlaybackDiagnostic{Cause: diagnosticNone, LastFailure: p.LastFailure}
	}
	resourceType := playbackResourceType(p, assetID, upstream)
	diagnosticGeneration := p.DiagnosticGeneration
	now := time.Now()
	p.ExpiresAt = minTime(now.Add(playbackLeaseDuration), minTime(sess.Absolute, src.AbsoluteExpiresAt))
	src.Activity = now
	src.ExpiresAt = minTime(now.Add(30*time.Minute), minTime(sess.Absolute, src.AbsoluteExpiresAt))
	playCtx := p.MediaCtx
	if playCtx == nil {
		playCtx = p.Ctx
	}
	a.private.mu.Unlock()
	defer a.private.endMediaRequest(id, p)
	u, err := url.Parse(upstream)
	if err != nil || !a.private.validMediaURL(u) {
		a.setPlaybackDiagnostic(p, diagnosticGeneration, diagnosticDestinationRejected, 0, resourceType)
		a.recordLiveMediaFailure(p, diagnosticDestinationRejected)
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	attempt := &mediaAttempt{}
	ctx = context.WithValue(ctx, mediaAttemptKey{}, attempt)
	writeControl := http.NewResponseController(w)
	stop := context.AfterFunc(playCtx, func() {
		cancel()
		// A mode switch or logout cancels playCtx. Unblock a potentially stuck
		// write to a slow media client so the old request drains promptly.
		_ = writeControl.SetWriteDeadline(time.Now())
	})
	defer func() { stop(); cancel() }()
	req, err := http.NewRequestWithContext(ctx, r.Method, u.String(), nil)
	if err != nil {
		a.setPlaybackDiagnostic(p, diagnosticGeneration, diagnosticInvalidResponse, 0, resourceType)
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	for _, header := range []string{"Range", "If-Range"} {
		if value := r.Header.Get(header); value != "" {
			req.Header.Set(header, value)
		}
	}
	client := a.private.media
	resp, err := requestMediaWithRetry(client, req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			// The incoming client request was cancelled (nothing can be sent).
			// If only the server-side playback context was cancelled, close the
			// response explicitly instead of leaving an implicit empty 200.
			if r.Context().Err() == nil {
				writeError(w, http.StatusServiceUnavailable, "PLAYBACK_CLOSED", "La reproducción ya no está activa.")
			}
			return
		}
		cause := attempt.getCause()
		if cause == "" {
			cause = classifyMediaError(err)
		}
		a.setPlaybackDiagnostic(p, diagnosticGeneration, cause, 0, resourceType)
		a.recordLiveMediaFailure(p, cause)
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	resp.Body = newIdleTimeoutReadCloser(resp.Body, mediaBodyIdleTimeout, cancel)
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		cause := attempt.getCause()
		if cause == "" {
			cause = diagnosticInvalidResponse
		}
		a.setPlaybackDiagnostic(p, diagnosticGeneration, cause, 0, resourceType)
		a.recordLiveMediaFailure(p, cause)
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 && resp.StatusCode != 416 {
		a.setPlaybackDiagnostic(p, diagnosticGeneration, diagnosticUpstreamStatus, resp.StatusCode, resourceType)
		a.recordLiveMediaFailure(p, diagnosticUpstreamStatus)
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
		return
	}
	if assetID == p.RootAsset {
		version := mediaResourceVersion(resp.Header)
		a.private.mu.Lock()
		if a.private.playbacks[id] == p && !p.Closing {
			p.RootValidator = version
			if p.Tracks != nil && version != "" && version != p.Tracks.assetVersion {
				p.Tracks = nil
			}
		}
		a.private.mu.Unlock()
	}
	var stream io.Reader = resp.Body
	if p.Format == "hls" && r.Method == http.MethodGet && resp.StatusCode == http.StatusOK {
		manifestReader := bufio.NewReaderSize(resp.Body, 1024)
		prefix, _ := manifestReader.Peek(1024)
		stream = manifestReader
		isManifest := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "mpegurl") || strings.HasSuffix(strings.ToLower(u.Path), ".m3u8") || isHLSManifestPrefix(prefix)
		if isManifest {
			// Do not copy upstream manifest headers until the body has been
			// validated and rewritten: an error response must not inherit the
			// upstream Content-Length, ETag, Content-Range or Content-Type.
			body, err := io.ReadAll(io.LimitReader(manifestReader, (5<<20)+1))
			if err != nil {
				cause := classifyMediaError(err)
				a.setPlaybackDiagnostic(p, diagnosticGeneration, cause, 0, resourceType)
				a.recordLiveMediaFailure(p, cause)
				writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
				return
			}
			if len(body) > 5<<20 {
				a.setPlaybackDiagnostic(p, diagnosticGeneration, diagnosticInvalidResponse, 0, resourceType)
				a.recordLiveMediaFailure(p, diagnosticInvalidResponse)
				writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
				return
			}
			body = bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})
			body = bytes.TrimLeft(body, " \t\r\n")
			manifestText := strings.TrimSpace(string(body))
			if !strings.HasPrefix(manifestText, "#EXTM3U") {
				a.setPlaybackDiagnostic(p, diagnosticGeneration, diagnosticInvalidResponse, 0, resourceType)
				a.recordLiveMediaFailure(p, diagnosticInvalidResponse)
				writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
				return
			}
			manifestURL := u
			if resp.Request != nil && resp.Request.URL != nil {
				manifestURL = resp.Request.URL
			}
			rewritten, err := a.rewriteManifest(p, manifestURL, body)
			if err != nil {
				cause := diagnosticInvalidResponse
				if policyCause := classifyMediaError(err); policyCause == diagnosticDestinationRejected || policyCause == diagnosticRedirectLimit {
					cause = policyCause
				}
				a.setPlaybackDiagnostic(p, diagnosticGeneration, cause, 0, resourceType)
				a.recordLiveMediaFailure(p, cause)
				writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Header().Del("Content-Length")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(200)
			_, _ = w.Write(rewritten)
			return
		}
	}
	copyMediaHeaders(w.Header(), resp.Header)
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", a.mediaContentType(upstream, ""))
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		w.Header().Set("Content-Length", "0")
	}
	if p.Format != "hls" {
		a.recordLiveMediaSuccess(p)
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if resourceType == "segment" {
			a.recordLiveMediaSuccess(p)
		}
		return
	}
	if _, err := io.Copy(w, stream); err != nil && r.Context().Err() == nil {
		cause := classifyMediaError(err)
		a.setPlaybackDiagnostic(p, diagnosticGeneration, cause, 0, resourceType)
		if cause == diagnosticTimeout {
			a.recordLiveMediaFailure(p, cause)
		}
	} else if err == nil && resourceType == "segment" {
		a.recordLiveMediaSuccess(p)
	}
}

// requestMediaWithRetry retries idempotent media requests that hit a transient
// transport failure or a brief upstream 5xx. Providers occasionally reset a
// connection while starting or rotating a live stream; a small bounded retry
// lets the player continue without exposing a single blip as a fatal error.
func requestMediaWithRetry(client *http.Client, req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		resp, err := client.Do(req.Clone(req.Context()))
		if err != nil {
			if req.Context().Err() != nil || attempt >= mediaUpstreamRetries {
				return resp, err
			}
			var policyErr mediaPolicyError
			if errors.As(err, &policyErr) {
				return resp, err
			}
		} else if resp == nil || !retryableMediaStatus(resp.StatusCode) || attempt >= mediaUpstreamRetries {
			return resp, err
		} else if resp.Body != nil {
			// Do not reuse a response body from a failed attempt or let its payload
			// reach the player. Closing it immediately also bounds retry latency.
			_ = resp.Body.Close()
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 150 * time.Millisecond)
		select {
		case <-req.Context().Done():
			timer.Stop()
			return nil, req.Context().Err()
		case <-timer.C:
		}
	}
}

func retryableMediaStatus(status int) bool {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func playbackResourceType(p *playback, assetID, upstream string) string {
	if p == nil {
		return "unknown"
	}
	if p.Format != "hls" {
		if assetID == p.RootAsset {
			return "file"
		}
		return "unknown"
	}
	if assetID == p.RootAsset {
		return "manifest"
	}
	if parsed, err := url.Parse(upstream); err == nil && strings.EqualFold(path.Ext(parsed.Path), ".m3u8") {
		return "playlist"
	}
	return "segment"
}

func (a *API) setPlaybackDiagnostic(p *playback, generation uint64, cause string, upstreamStatus int, resourceType string) {
	switch cause {
	case diagnosticUpstreamStatus, diagnosticTimeout, diagnosticDNSConnection, diagnosticTLS, diagnosticDestinationRejected, diagnosticRedirectLimit, diagnosticInvalidResponse, diagnosticTranscoderFailed:
	default:
		cause = diagnosticUnknown
	}
	switch resourceType {
	case "manifest", "playlist", "segment", "file":
	default:
		resourceType = "unknown"
	}
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	if current := a.private.playbacks[p.ID]; current == p && p.DiagnosticGeneration == generation && !p.Closing && time.Now().Before(p.ExpiresAt) {
		failureCount := uint16(1)
		if p.LastFailure != nil {
			failureCount = p.LastFailure.FailureCount
			if failureCount < 999 {
				failureCount++
			}
		}
		failure := &PlaybackMediaFailure{
			Cause: cause, UpstreamStatus: upstreamStatus, ResourceType: resourceType,
			OccurredAt: time.Now().UTC(), FailureCount: failureCount,
		}
		p.LastFailure = failure
		p.Diagnostic = PlaybackDiagnostic{Cause: cause, UpstreamStatus: upstreamStatus, LastFailure: failure}
	}
}

func classifyMediaError(err error) string {
	if err == nil {
		return diagnosticUnknown
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return diagnosticTimeout
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return diagnosticInvalidResponse
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return diagnosticTimeout
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return diagnosticDNSConnection
	}
	var verifyErr *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError
	var certInvalid x509.CertificateInvalidError
	var recordErr tls.RecordHeaderError
	if errors.As(err, &verifyErr) || errors.As(err, &unknownAuthority) || errors.As(err, &hostnameErr) || errors.As(err, &certInvalid) || errors.As(err, &recordErr) {
		return diagnosticTLS
	}
	var policyErr mediaPolicyError
	if errors.As(err, &policyErr) {
		return policyErr.cause
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		if strings.Contains(strings.ToLower(opErr.Op), "tls") || opErr.Err != nil && strings.Contains(strings.ToLower(opErr.Err.Error()), "tls") {
			return diagnosticTLS
		}
		return diagnosticDNSConnection
	}
	return diagnosticUnknown
}

func isHLSManifestPrefix(prefix []byte) bool {
	text := strings.TrimSpace(string(prefix))
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "#EXTM3U") {
		return true
	}
	for _, tag := range []string{"#EXT-X-STREAM-INF", "#EXT-X-I-FRAME-STREAM-INF", "#EXT-X-TARGETDURATION", "#EXT-X-MEDIA-SEQUENCE", "#EXT-X-KEY", "#EXT-X-MAP", "#EXTINF:"} {
		if strings.Contains(text, tag) {
			return true
		}
	}
	return false
}

func (s *privateState) newMediaClient() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, MaxIdleConns: 64, MaxIdleConnsPerHost: 16, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 15 * time.Second, IdleConnTimeout: 60 * time.Second, DialContext: s.dialMediaPublic}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		attempt, _ := req.Context().Value(mediaAttemptKey{}).(*mediaAttempt)
		if len(via) > 8 {
			attempt.setCause(diagnosticRedirectLimit)
			return http.ErrUseLastResponse
		}
		if !s.validMediaURL(req.URL) || (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.Response != nil && strings.Contains(req.Response.Header.Get("Location"), "#") {
			attempt.setCause(diagnosticDestinationRejected)
			return http.ErrUseLastResponse
		}
		// net/http synthesizes Referer on redirects. Playback URLs may include
		// provider credentials, so never let it cross a redirect boundary.
		allowed := make(http.Header)
		for _, header := range []string{"Range", "If-Range"} {
			if values := req.Header.Values(header); len(values) != 0 {
				allowed[http.CanonicalHeaderKey(header)] = append([]string(nil), values...)
			}
		}
		req.Header = allowed
		return nil
	}}
}

func (a *API) rewriteManifest(p *playback, base *url.URL, body []byte) ([]byte, error) {
	lines := strings.Split(string(body), "\n")
	uriCount := 0
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "#") {
			uriCount += strings.Count(line, "URI=")
			if uriCount > 4096 {
				return nil, errors.New("too many manifest assets")
			}
			rewritten, err := rewriteURIAttribute(line, func(value string) (string, error) { return a.opaqueAsset(p, base, value) })
			if err != nil {
				return nil, err
			}
			lines[i] = rewritten
			continue
		}
		uriCount++
		if uriCount > 4096 {
			return nil, errors.New("too many manifest assets")
		}
		asset, err := a.opaqueAsset(p, base, trim)
		if err != nil {
			return nil, err
		}
		prefix := line[:strings.Index(line, trim)]
		suffix := line[strings.Index(line, trim)+len(trim):]
		lines[i] = prefix + asset + suffix
	}
	return []byte(strings.Join(lines, "\n")), nil
}

func (a *API) opaqueAsset(p *playback, base *url.URL, raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	resolved := base.ResolveReference(u)
	if strings.Contains(raw, "#") || !a.private.validMediaURL(resolved) {
		return "", mediaPolicyError{cause: diagnosticDestinationRejected}
	}
	if resolved.Path == "" {
		resolved.Path = path.Clean(base.Path)
	}
	a.private.mu.Lock()
	if current := a.private.playbacks[p.ID]; current == nil || current != p {
		a.private.mu.Unlock()
		return "", errors.New("playback was released")
	}
	now := time.Now()
	if asset := p.AssetByURL[resolved.String()]; asset != "" {
		p.AssetUsed[asset] = now
		a.private.mu.Unlock()
		return "/api/v1/media/" + p.ID + "/" + asset, nil
	}
	if len(p.Assets) >= 8192 {
		oldest, oldestAt := "", time.Time{}
		for asset, lastUsed := range p.AssetUsed {
			if asset == p.RootAsset {
				continue
			}
			if oldest == "" || lastUsed.Before(oldestAt) {
				oldest, oldestAt = asset, lastUsed
			}
		}
		if oldest == "" {
			a.private.mu.Unlock()
			return "", errors.New("asset map is full")
		}
		delete(p.AssetByURL, p.Assets[oldest])
		delete(p.Assets, oldest)
		delete(p.AssetUsed, oldest)
	}
	asset, err := randomToken(18)
	if err != nil {
		a.private.mu.Unlock()
		return "", err
	}
	p.Assets[asset] = resolved.String()
	p.AssetByURL[resolved.String()] = asset
	p.AssetUsed[asset] = now
	a.private.mu.Unlock()
	return "/api/v1/media/" + p.ID + "/" + asset, nil
}

func rewriteURIAttribute(line string, rewrite func(string) (string, error)) (string, error) {
	for search := 0; ; {
		idx := strings.Index(line[search:], "URI=")
		if idx < 0 {
			return line, nil
		}
		start := search + idx + 4
		if start >= len(line) || line[start] != '"' {
			search = start
			continue
		}
		end := strings.IndexByte(line[start+1:], '"')
		if end < 0 {
			return "", errors.New("invalid manifest attribute")
		}
		end += start + 1
		value, err := rewrite(line[start+1 : end])
		if err != nil {
			return "", err
		}
		line = line[:start+1] + value + line[end:]
		search = start + 1 + len(value) + 1
	}
}

func copyMediaHeaders(dst, src http.Header) {
	for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if value := src.Get(key); value != "" {
			dst.Set(key, value)
		}
	}
	dst.Set("Cache-Control", "no-store")
}

func providerMediaURL(src *source, kind, id, ext string) (string, error) {
	base, err := url.Parse(src.Base)
	if err != nil {
		return "", err
	}
	route := kind
	if kind == "episode" {
		route = "series"
	}
	return strings.TrimRight(base.String(), "/") + "/" + route + "/" + url.PathEscape(src.Username) + "/" + url.PathEscape(src.Password) + "/" + id + "." + ext, nil
}

func validPlaybackExtension(ext string) bool {
	return ext == "m3u8" || ext == "mp4" || ext == "mkv" || ext == "avi" || ext == "ts"
}

func providerPortAllowed(u *url.URL) bool {
	return providerPortAllowedWithExtras(u, nil)
}

func validMediaURL(u *url.URL) bool {
	return validMediaURLWithPorts(u, nil)
}

func (s *privateState) validMediaURL(u *url.URL) bool {
	return validMediaURLWithPorts(u, s.cfg.ProviderPorts)
}

func (a *API) mediaContentType(upstream, header string) string {
	if header != "" {
		if typ, _, err := mime.ParseMediaType(header); err == nil {
			return typ
		}
	}
	u, err := url.Parse(upstream)
	if err == nil {
		if typ := mime.TypeByExtension(path.Ext(u.Path)); typ != "" {
			return typ
		}
	}
	return "application/octet-stream"
}
