package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	DB                       *pgxpool.Pool
	Origin                   string
	SessionSecret            []byte
	IdentityKey              []byte
	EncryptionKey            []byte
	AllowedHosts             []string
	ProviderURL              string
	EPGURLs                  []string
	ProviderPorts            []string
	EventsURL                string       // internal override used by isolated tests; production uses the fixed public source
	HTTPClient               *http.Client // supplied only by deterministic tests
	TMDBToken                string
	TraktClientID            string
	TraktEncryptionKey       []byte
	VODTranscodingEnabled    bool
	VODTempDir               string // Internal override used by isolated tests; production defaults to the API-owned tmpfs.
	OpenSubtitlesBaseURL     string // Internal override used by isolated tests; production uses the public OpenSubtitles API.
	DisableBackgroundWorkers bool   // Internal override for tests that exercise handlers without scheduler side effects.
}

type API struct {
	cfg                   Config
	mux                   *http.ServeMux
	private               *privateState
	loginAttempts         loginAttemptLimiter
	metadata              *metadataService
	segments              *introDBService
	subtitles             *openSubtitlesService
	openSubtitlesAccounts openSubtitlesAccountStore
	discovery             *cinemetaService
	versions              *iptvVersionsService
	identityMu            sync.Mutex
	identityCancel        map[string]identityWorker
	identitySessions      map[string]identityConsentSession
	identitySlots         chan struct{}
	events                *eventsService
	traktClient           *http.Client
	traktUserLocks        sync.Map
	traktRateMu           sync.Mutex
	traktRateNext         map[string]time.Time
	traktHealth           *traktHealthCache
	automaticCancel       context.CancelFunc
	automaticKeysMu       sync.Mutex
	automaticKeys         map[string]*automaticIdentityKey
	automaticWorkMu       sync.Mutex
	automaticWork         map[string]map[string]context.CancelFunc
	autoPriorityMu        sync.Mutex
	autoPriority          map[string]time.Time
	backgroundMu          sync.Mutex
	backgroundClosed      bool
	backgroundWG          sync.WaitGroup
}

const (
	sessionIdleDuration           = 30 * time.Minute
	sessionAbsoluteDuration       = 12 * time.Hour
	deviceSessionIdleDuration     = 30 * 24 * time.Hour
	deviceSessionAbsoluteDuration = 180 * 24 * time.Hour
	deviceSessionRenewInterval    = 24 * time.Hour
)

const apiContractVersion = 1

var apiContractCapabilities = []string{
	"admin-users",
	"cinemeta-discovery",
	"content-feedback",
	"device-sessions",
	"episode-segments",
	"external-epg",
	"external-subtitles",
	"home-personalization",
	"home-watched-filter",
	"library-bulk-actions",
	"library-item-state",
	"continue-watching-next-up",
	"live-channel-health",
	"live-channel-navigation",
	"live-guide-batch",
	"live-guide-groups",
	"live-playback-diagnostics",
	"m3u-playlist-sources",
	"named-lists",
	"notifications-and-reminders",
	"per-user-xtream-provider",
	"playback-preferences",
	"series-follows",
	"sports-events",
	"unified-vod-catalog",
}

type identityWorker struct {
	runID  string
	cancel context.CancelFunc
}

type identityConsentSession struct {
	runID     string
	tokenHash []byte
}

type user struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type session struct {
	User       user
	ID         string
	Kind       string
	CSRF       string
	Token      string
	Absolute   time.Time
	Generation uint64
}

type contextKey string

const sessionKey contextKey = "session"

func New(cfg Config) *API {
	a := &API{cfg: cfg, mux: new(http.ServeMux), private: newPrivateState(cfg), identityCancel: map[string]identityWorker{}, identitySessions: map[string]identityConsentSession{}, identitySlots: make(chan struct{}, 1), traktRateNext: map[string]time.Time{}}
	// Persisted jobs are never restarted on API startup. Mark interrupted work
	// paused so the UI reflects reality; a later explicit POST resumes it.
	if cfg.DB != nil && !cfg.DisableBackgroundWorkers {
		_, _ = cfg.DB.Exec(context.Background(), `UPDATE source_identity_jobs SET state='paused',reason='server_restarted',updated_at=now() WHERE state IN ('queued','running')`)
		_, _ = cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET state='paused',updated_at=now() WHERE state='pending' AND automatic_content_fingerprint=''`)
		// API_REPLICAS=1: leases belong to the previous process and are safe
		// to release immediately after a restart.
		_, _ = cfg.DB.Exec(context.Background(), `UPDATE source_automatic_identity_queue SET state='pending',lease_token=NULL,lease_expires_at=NULL,next_attempt_at=LEAST(next_attempt_at,now()) WHERE state='running'`)
		_, _ = cfg.DB.Exec(context.Background(), `UPDATE source_automatic_identity_queue SET episode_scan_token=NULL,episode_scan_expires_at=NULL,episode_scan_next_at=LEAST(episode_scan_next_at,now()) WHERE episode_scan_token IS NOT NULL`)
		_, _ = cfg.DB.Exec(context.Background(), `UPDATE tmdb_episode_resolutions SET automatic_lease_token=NULL,automatic_lease_expires_at=NULL,automatic_next_attempt_at=LEAST(automatic_next_attempt_at,now()) WHERE automatic_lease_token IS NOT NULL`)
	}
	a.metadata = newMetadataService(cfg)
	a.segments = newIntroDBService(cfg)
	a.subtitles = newOpenSubtitlesService(cfg)
	a.openSubtitlesAccounts = newPostgresOpenSubtitlesAccountStore(cfg.DB)
	a.events = newEventsService(cfg)
	a.traktClient = cfg.HTTPClient
	a.traktHealth = newTraktHealthCache()
	if a.traktClient == nil {
		a.traktClient = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	a.metadata.identityResolved = a.activatePendingEpisodeQueuesForIdentity
	a.discovery = newCinemetaService(cfg)
	a.versions = newIPTVVersionsService()
	a.routes()
	if cfg.DB != nil && !cfg.DisableBackgroundWorkers {
		ctx, cancel := context.WithCancel(context.Background())
		a.automaticCancel = cancel
		a.startBackground(func() { a.runAutomaticScheduler(ctx) })
		a.startBackground(func() { a.runTraktOutbox(ctx) })
		a.startBackground(func() { a.runTraktLibraryOutbox(ctx) })
		a.startBackground(func() { a.runAutomaticSeriesScanner(ctx) })
		a.startBackground(func() { a.backfillEpisodeContentKeys(ctx) })
		for i := 0; i < 4; i++ {
			a.startBackground(func() { a.runAutomaticMetadataWorker(ctx) })
		}
		// Episode external IDs (TMDB episode IMDb) are optional and not used by
		// playback, Trakt progress or library resolution. The scanner stores
		// episode coordinates without spending TMDB quota per episode; the
		// legacy episode worker remains callable by tests/manual work only.
		for i := 0; i < 12; i++ {
			kind := "movie"
			if i%2 == 1 {
				kind = "series"
			}
			a.startBackground(func() { a.runAutomaticIdentityWorker(ctx, kind) })
		}
		if len(cfg.EPGURLs) > 0 {
			a.startBackground(func() { a.runExternalEPG(ctx) })
		}
	}
	return a
}

// startBackground tracks long-running background work so Shutdown can reject
// new work and wait boundedly for goroutines to finish. Timer/ticker cleanup
// remains the responsibility of each worker.
func (a *API) startBackground(fn func()) bool {
	a.backgroundMu.Lock()
	if a.backgroundClosed {
		a.backgroundMu.Unlock()
		return false
	}
	a.backgroundWG.Add(1)
	a.backgroundMu.Unlock()
	go func() {
		defer a.backgroundWG.Done()
		fn()
	}()
	return true
}

func (a *API) closeBackground() {
	a.backgroundMu.Lock()
	a.backgroundClosed = true
	a.backgroundMu.Unlock()
}

func (a *API) waitBackground(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		a.backgroundWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *API) Handler() http.Handler { return a.mux }

// Shutdown revokes in-memory media work before the HTTP server stops accepting
// requests, causes background workers to stop, and waits boundedly by ctx.
func (a *API) Shutdown(ctx context.Context) error {
	a.closeBackground()
	if a.metadata != nil {
		a.metadata.close()
	}
	if a.automaticCancel != nil {
		a.automaticCancel()
	}
	a.identityMu.Lock()
	for _, worker := range a.identityCancel {
		worker.cancel()
	}
	a.identityCancel = map[string]identityWorker{}
	a.identitySessions = map[string]identityConsentSession{}
	a.identityMu.Unlock()
	a.versions.invalidateAll()
	a.private.mu.Lock()
	a.private.shuttingDown = true
	jobs := make([]<-chan struct{}, 0, len(a.private.catalogSync))
	for _, job := range a.private.catalogSync {
		job.cancel()
		jobs = append(jobs, job.done)
	}
	done := make([]<-chan struct{}, 0, len(a.private.playbacks))
	for id, p := range a.private.playbacks {
		a.private.releasePlaybackLocked(id)
		if p.Done != nil {
			done = append(done, p.Done)
		}
	}
	a.private.mu.Unlock()
	if err := a.private.stopJanitor(ctx); err != nil {
		return err
	}
	a.private.flushLiveHealth(context.Background())
	if err := a.waitBackground(ctx); err != nil {
		return err
	}
	if a.metadata != nil {
		if err := a.metadata.wait(ctx); err != nil {
			return err
		}
	}
	for _, ch := range append(done, jobs...) {
		if ch == nil {
			continue
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (a *API) routes() {
	a.mux.HandleFunc("GET /api/v1/version", a.version)
	a.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := requestContext(r, 2*time.Second)
		defer cancel()
		if err := a.cfg.DB.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNHEALTHY", "Servicio no disponible.")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	a.mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := requestContext(r, 2*time.Second)
		defer cancel()
		if err := a.cfg.DB.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNHEALTHY", "Servicio no disponible.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	a.mux.HandleFunc("POST /api/v1/auth/login", a.login)
	a.mux.HandleFunc("POST /api/v1/auth/device", a.deviceLogin)
	a.mux.Handle("GET /api/v1/auth/me", a.auth(http.HandlerFunc(a.me)))
	a.mux.Handle("POST /api/v1/auth/logout", a.auth(a.csrf(http.HandlerFunc(a.logout))))
	a.mux.Handle("GET /api/v1/account/sessions", a.auth(http.HandlerFunc(a.listAccountSessions)))
	a.mux.Handle("DELETE /api/v1/account/sessions/{id}", a.auth(a.csrf(http.HandlerFunc(a.revokeAccountSession))))
	a.mux.Handle("GET /api/v1/account/preferences", a.auth(http.HandlerFunc(a.getAccountPreferences)))
	a.mux.Handle("PUT /api/v1/account/preferences", a.auth(a.csrf(http.HandlerFunc(a.putAccountPreferences))))
	a.mux.Handle("GET /api/v1/account/playback-preferences", a.auth(http.HandlerFunc(a.getPlaybackPreferences)))
	a.mux.Handle("PUT /api/v1/account/playback-preferences", a.auth(a.csrf(http.HandlerFunc(a.putPlaybackPreferences))))
	a.mux.Handle("GET /api/v1/account/home-preferences", a.auth(http.HandlerFunc(a.getHomePreferences)))
	a.mux.Handle("PUT /api/v1/account/home-preferences", a.auth(a.csrf(http.HandlerFunc(a.putHomePreferences))))
	a.mux.Handle("GET /api/v1/content-feedback", a.auth(http.HandlerFunc(a.listContentFeedback)))
	a.mux.Handle("PUT /api/v1/content-feedback/{contentKey}", a.auth(a.csrf(http.HandlerFunc(a.putContentFeedback))))
	a.mux.Handle("GET /api/v1/notifications", a.auth(http.HandlerFunc(a.listNotifications)))
	a.mux.Handle("POST /api/v1/notifications/read-all", a.auth(a.csrf(http.HandlerFunc(a.markAllNotificationsRead))))
	a.mux.Handle("POST /api/v1/notifications/{id}/read", a.auth(a.csrf(http.HandlerFunc(a.markNotificationRead))))
	a.mux.Handle("GET /api/v1/reminders", a.auth(http.HandlerFunc(a.listReminders)))
	a.mux.Handle("PUT /api/v1/reminders/{kind}/{key}", a.auth(a.csrf(http.HandlerFunc(a.putReminder))))
	a.mux.Handle("DELETE /api/v1/reminders/{kind}/{key}", a.auth(a.csrf(http.HandlerFunc(a.deleteReminder))))
	a.mux.Handle("GET /api/v1/admin/users", a.auth(http.HandlerFunc(a.listAdminUsers)))
	a.mux.Handle("PUT /api/v1/admin/users/{userId}/password", a.auth(a.csrf(http.HandlerFunc(a.resetAdminUserPassword))))
	a.mux.Handle("GET /api/v1/favorites", a.auth(http.HandlerFunc(a.listFavorites)))
	a.mux.Handle("POST /api/v1/favorites", a.auth(a.csrf(http.HandlerFunc(a.createFavorite))))
	a.mux.Handle("DELETE /api/v1/favorites/{id}", a.auth(a.csrf(http.HandlerFunc(a.deleteFavorite))))
	a.mux.Handle("GET /api/v1/lists", a.auth(http.HandlerFunc(a.listUserLists)))
	a.mux.Handle("POST /api/v1/lists", a.auth(a.csrf(http.HandlerFunc(a.createUserList))))
	a.mux.Handle("PUT /api/v1/lists/{id}", a.auth(a.csrf(http.HandlerFunc(a.updateUserList))))
	a.mux.Handle("DELETE /api/v1/lists/{id}", a.auth(a.csrf(http.HandlerFunc(a.deleteUserList))))
	a.mux.Handle("POST /api/v1/lists/{id}/items", a.auth(a.csrf(http.HandlerFunc(a.addUserListItem))))
	a.mux.Handle("DELETE /api/v1/lists/{id}/items/{itemId}", a.auth(a.csrf(http.HandlerFunc(a.deleteUserListItem))))
	a.mux.Handle("GET /api/v1/series-follows", a.auth(http.HandlerFunc(a.listSeriesFollows)))
	a.mux.Handle("POST /api/v1/series-follows", a.auth(a.csrf(http.HandlerFunc(a.createSeriesFollow))))
	a.mux.Handle("DELETE /api/v1/series-follows/{id}", a.auth(a.csrf(http.HandlerFunc(a.deleteSeriesFollow))))
	a.mux.Handle("GET /api/v1/progress", a.auth(http.HandlerFunc(a.listProgress)))
	a.mux.Handle("PUT /api/v1/progress", a.auth(a.csrf(http.HandlerFunc(a.putProgress))))
	a.mux.Handle("PUT /api/v1/library/items/bulk-state", a.auth(a.csrf(http.HandlerFunc(a.putLibraryItemsState))))
	a.mux.Handle("PUT /api/v1/library/items/{contentKey}/state", a.auth(a.csrf(http.HandlerFunc(a.putLibraryItemState))))
	a.mux.Handle("GET /api/v1/library/items/{contentKey}/state", a.auth(http.HandlerFunc(a.getLibraryItemState)))
	a.mux.Handle("GET /api/v1/library/watched", a.auth(http.HandlerFunc(a.getLibraryWatched)))
	a.mux.Handle("PUT /api/v1/library/items/{contentKey}/next-up", a.auth(a.csrf(http.HandlerFunc(a.putLibraryNextUp))))
	a.mux.Handle("GET /api/v1/integrations/opensubtitles", a.auth(http.HandlerFunc(a.openSubtitlesStatus)))
	a.mux.Handle("POST /api/v1/integrations/opensubtitles", a.auth(a.csrf(http.HandlerFunc(a.connectOpenSubtitles))))
	a.mux.Handle("DELETE /api/v1/integrations/opensubtitles", a.auth(a.csrf(http.HandlerFunc(a.disconnectOpenSubtitles))))
	a.mux.Handle("GET /api/v1/integrations/trakt", a.auth(http.HandlerFunc(a.traktStatus)))
	a.mux.Handle("POST /api/v1/integrations/trakt/device", a.auth(a.csrf(http.HandlerFunc(a.startTraktDeviceAuthorization))))
	a.mux.Handle("POST /api/v1/integrations/trakt/device/poll", a.auth(a.csrf(http.HandlerFunc(a.pollTraktDeviceAuthorization))))
	a.mux.Handle("DELETE /api/v1/integrations/trakt/device", a.auth(a.csrf(http.HandlerFunc(a.cancelTraktDeviceAuthorization))))
	a.mux.Handle("DELETE /api/v1/integrations/trakt", a.auth(a.csrf(http.HandlerFunc(a.disconnectTrakt))))
	a.mux.Handle("GET /api/v1/sources", a.auth(http.HandlerFunc(a.listSources)))
	a.mux.Handle("POST /api/v1/sources", a.auth(a.csrf(http.HandlerFunc(a.createSource))))
	a.mux.Handle("PUT /api/v1/sources/{id}/credentials", a.auth(a.csrf(http.HandlerFunc(a.updateSourceCredentials))))
	a.mux.Handle("PUT /api/v1/sources/{id}/max-connections", a.auth(a.csrf(http.HandlerFunc(a.updateSourceMaxConnections))))
	a.mux.Handle("DELETE /api/v1/sources/{id}", a.auth(a.csrf(http.HandlerFunc(a.deleteSource))))
	a.mux.Handle("GET /api/v1/sources/{id}/categories", a.auth(http.HandlerFunc(a.getCategories)))
	a.mux.Handle("GET /api/v1/sources/{id}/languages", a.auth(http.HandlerFunc(a.getLanguages)))
	a.mux.Handle("GET /api/v1/sources/{id}/catalog", a.auth(http.HandlerFunc(a.getCatalogStatus)))
	a.mux.Handle("GET /api/v1/sources/{id}/discovery", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		a.auth(http.HandlerFunc(a.getCinemetaDiscovery)).ServeHTTP(w, r)
	}))
	a.mux.Handle("POST /api/v1/sources/{id}/catalog/refresh", a.auth(a.csrf(http.HandlerFunc(a.refreshCatalog))))
	a.mux.Handle("GET /api/v1/sources/{id}/images/{kind}/{itemId}", a.auth(http.HandlerFunc(a.getCatalogImage)))
	a.mux.Handle("GET /api/v1/sources/{id}/items", a.auth(http.HandlerFunc(a.getItems)))
	a.mux.Handle("GET /api/v1/sources/{id}/items/{kind}/{itemId}", a.auth(http.HandlerFunc(a.getCatalogItem)))
	a.mux.Handle("GET /api/v1/sources/{id}/live/{itemId}/guide", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		a.auth(http.HandlerFunc(a.getLiveGuide)).ServeHTTP(w, r)
	}))
	a.mux.Handle("GET /api/v1/sources/{id}/live/guides", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		a.auth(http.HandlerFunc(a.getLiveGuidesBatch)).ServeHTTP(w, r)
	}))
	a.mux.Handle("GET /api/v1/sources/{id}/live/{itemId}/neighbors", a.auth(http.HandlerFunc(a.getLiveChannelNavigation)))
	a.mux.Handle("GET /api/v1/sources/{id}/events", a.auth(http.HandlerFunc(a.getSportsEvents)))
	a.mux.Handle("GET /api/v1/sources/{id}/items/{kind}/{itemId}/versions", a.auth(http.HandlerFunc(a.getItemVersions)))
	a.mux.Handle("GET /api/v1/sources/{id}/series/{seriesId}/episodes", a.auth(http.HandlerFunc(a.getEpisodes)))
	a.mux.Handle("GET /api/v1/sources/{id}/series/{seriesId}/episodes/{episodeId}/segments", a.auth(http.HandlerFunc(a.getEpisodeSegments)))
	a.mux.Handle("GET /api/v1/sources/{id}/series/{seriesId}/continuation", a.auth(http.HandlerFunc(a.getSeriesContinuation)))
	a.mux.Handle("GET /api/v1/sources/{id}/items/{kind}/{itemId}/metadata", a.auth(http.HandlerFunc(a.getOnDemandMetadata)))
	a.mux.Handle("GET /api/v1/sources/{id}/items/{kind}/{itemId}/metadata/recommendation", a.auth(http.HandlerFunc(a.getOnDemandRecommendationMetadata)))
	a.mux.Handle("GET /api/v1/sources/{id}/items/series/{itemId}/seasons/{season}/metadata", a.auth(http.HandlerFunc(a.getOnDemandSeasonMetadata)))
	a.mux.Handle("POST /api/v1/playbacks", a.auth(a.csrf(http.HandlerFunc(a.createPlayback))))
	a.mux.Handle("GET /api/v1/playbacks/{id}/diagnostic", a.auth(http.HandlerFunc(a.playbackDiagnostic)))
	a.mux.Handle("POST /api/v1/playbacks/{id}/heartbeat", a.auth(a.csrf(http.HandlerFunc(a.heartbeatPlayback))))
	a.mux.Handle("POST /api/v1/playbacks/{id}/scrobble", a.auth(a.csrf(http.HandlerFunc(a.traktScrobble))))
	a.mux.Handle("DELETE /api/v1/playbacks/{id}", a.auth(a.csrf(http.HandlerFunc(a.deletePlayback))))
	a.mux.Handle("POST /api/v1/playbacks/{id}/transcode", a.auth(a.csrf(http.HandlerFunc(a.startVODTranscode))))
	a.mux.Handle("POST /api/v1/playbacks/{id}/tracks", a.auth(a.csrf(http.HandlerFunc(a.inspectVODTracks))))
	a.mux.Handle("DELETE /api/v1/playbacks/{id}/transcode", a.auth(a.csrf(http.HandlerFunc(a.cancelVODTranscode))))
	a.mux.Handle("GET /api/v1/playbacks/{id}/transcode/{generation}/{asset}", a.auth(http.HandlerFunc(a.serveVODAsset)))
	a.mux.Handle("GET /api/v1/playbacks/{id}/transcode/{generation}/subtitles.vtt", a.auth(http.HandlerFunc(a.serveVODSubtitles)))
	a.mux.Handle("GET /api/v1/playbacks/{id}/transcode/{generation}/reference-subtitles.vtt", a.auth(http.HandlerFunc(a.serveVODReferenceSubtitles)))
	a.mux.Handle("POST /api/v1/playbacks/{id}/subtitles/search", a.auth(a.csrf(http.HandlerFunc(a.searchExternalSubtitles))))
	a.mux.Handle("POST /api/v1/playbacks/{id}/subtitles/download", a.auth(a.csrf(http.HandlerFunc(a.downloadExternalSubtitle))))
	a.mux.Handle("POST /api/v1/playbacks/{id}/subtitles/auto", a.auth(a.csrf(http.HandlerFunc(a.autoExternalSubtitle))))
	a.mux.Handle("GET /api/v1/media/{playback}/{asset}", a.auth(http.HandlerFunc(a.proxyMedia)))
	a.mux.Handle("HEAD /api/v1/media/{playback}/{asset}", a.auth(http.HandlerFunc(a.proxyMedia)))
}

func (a *API) version(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"contractVersion": apiContractVersion,
		"capabilities":    append([]string(nil), apiContractCapabilities...),
	})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN", "El origen de la solicitud no está permitido.")
		return
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil || strings.TrimSpace(input.Username) == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Solicitud de inicio de sesión no válida.")
		return
	}
	username := strings.TrimSpace(input.Username)
	u, limitKey, ok := a.verifyLoginCredentials(w, r, username, input.Password)
	if !ok {
		return
	}
	token, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo crear la sesión.")
		return
	}
	csrf := csrfToken(a.cfg.SessionSecret, token)
	now := time.Now().UTC()
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	if _, err := a.cfg.DB.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,idle_expires_at,absolute_expires_at)
		VALUES($1,$2,$3,$4)`, hashToken(token), u.ID, now.Add(sessionIdleDuration), now.Add(sessionAbsoluteDuration)); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo crear la sesión")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, Expires: now.Add(sessionAbsoluteDuration)})
	a.loginAttempts.clear(limitKey)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "csrfToken": csrf})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	writeJSON(w, http.StatusOK, map[string]any{"user": s.User, "csrfToken": s.CSRF})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	if _, err := a.cfg.DB.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hashToken(s.Token)); err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo cerrar la sesión.")
		return
	}
	_, _ = a.cfg.DB.Exec(ctx, `UPDATE source_identity_jobs SET state='paused',reason='session_ended',updated_at=now() WHERE user_id=$1 AND state IN ('queued','running')`, s.User.ID)
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	a.private.guide.purgeSession(hex.EncodeToString(hashToken(s.Token)))
	a.private.mu.Lock()
	a.private.generation[s.User.ID]++
	for id, src := range a.private.sources {
		if src.UserID == s.User.ID {
			a.identityMu.Lock()
			for key, worker := range a.identityCancel {
				if strings.HasPrefix(key, id+"/") || strings.HasPrefix(key, "episode/"+id+"/") {
					worker.cancel()
					delete(a.identityCancel, key)
					delete(a.identitySessions, key)
				}
			}
			for key := range a.identitySessions {
				if strings.HasPrefix(key, id+"/") {
					delete(a.identitySessions, key)
				}
			}
			a.identityMu.Unlock()
			a.private.dropPlaybackForSourceLocked(id)
			delete(a.private.sources, id)
			a.private.evictSourceSessionLocked(id)
		}
	}
	a.private.mu.Unlock()
	a.discovery.invalidateUser(s.User.ID)
	a.versions.invalidateUser(s.User.ID)
	http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: "", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("walactv_session")
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
			return
		}
		ctx, cancel := requestContext(r, 5*time.Second)
		defer cancel()
		var s session
		var expires, absolute time.Time
		err = a.cfg.DB.QueryRow(ctx, `SELECT u.id,u.username,u.role,s.id,s.session_kind,s.idle_expires_at,s.absolute_expires_at
			FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1`, hashToken(cookie.Value)).Scan(&s.User.ID, &s.User.Username, &s.User.Role, &s.ID, &s.Kind, &expires, &absolute)
		now := time.Now().UTC()
		if errors.Is(err, pgx.ErrNoRows) {
			a.private.guide.purgeSession(hex.EncodeToString(hashToken(cookie.Value)))
			http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: "", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
			return
		}
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Servicio no disponible.")
			return
		}
		if now.After(expires) || now.After(absolute) {
			_, _ = a.cfg.DB.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hashToken(cookie.Value))
			a.private.guide.purgeSession(hex.EncodeToString(hashToken(cookie.Value)))
			http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: "", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
			return
		}
		// Refresh the sliding inactivity deadline. Device sessions renew at most
		// once per day so TV traffic does not write on every request; the
		// absolute session cap still bounds the total lifetime.
		kind := s.Kind
		if kind == "" {
			kind = "web"
		}
		idleDuration := sessionIdleDuration
		shouldRefresh := true
		if kind == "device" {
			idleDuration = deviceSessionIdleDuration
			shouldRefresh = expires.Sub(now) <= deviceSessionIdleDuration-deviceSessionRenewInterval
		}
		if shouldRefresh {
			newExpiry := minTime(now.Add(idleDuration), absolute)
			if newExpiry.After(expires) {
				tag, updateErr := a.cfg.DB.Exec(ctx, `UPDATE sessions SET idle_expires_at=$2 WHERE token_hash=$1 AND idle_expires_at>now() AND absolute_expires_at>now()`, hashToken(cookie.Value), newExpiry)
				if updateErr != nil {
					writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Servicio no disponible.")
					return
				}
				if tag.RowsAffected() != 1 {
					a.private.guide.purgeSession(hex.EncodeToString(hashToken(cookie.Value)))
					http.SetCookie(w, &http.Cookie{Name: "walactv_session", Value: "", Path: "/", HttpOnly: true, Secure: strings.HasPrefix(a.cfg.Origin, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: -1})
					writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
					return
				}
			}
		}
		a.private.mu.Lock()
		s.Generation = a.private.generation[s.User.ID]
		a.private.mu.Unlock()
		s.CSRF = csrfToken(a.cfg.SessionSecret, cookie.Value)
		s.Token = cookie.Value
		s.Absolute = absolute
		if w.Header().Get("Cache-Control") == "" {
			// Authenticated responses carry private state; resources that need
			// a different policy (images, media) set their own header explicitly.
			w.Header().Set("Cache-Control", "private, no-store")
		}
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, s))
		next.ServeHTTP(w, r)
	})
}

func (a *API) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.validOrigin(r) {
			writeError(w, http.StatusForbidden, "ORIGIN", "El origen de la solicitud no está permitido.")
			return
		}
		s := requestSession(r)
		got := r.Header.Get("X-CSRF-Token")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.CSRF)) != 1 {
			writeError(w, http.StatusForbidden, "CSRF", "El token CSRF no es válido.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	if origin == a.cfg.Origin {
		return true
	}

	configured, err := url.Parse(a.cfg.Origin)
	if err != nil {
		return false
	}
	request, err := url.Parse(origin)
	if err != nil || configured.Scheme != "http" || request.Scheme != configured.Scheme || configured.Port() != request.Port() {
		return false
	}
	return loopbackAlias(configured.Hostname(), request.Hostname())
}

func loopbackAlias(first, second string) bool {
	return (first == "127.0.0.1" && second == "localhost") || (first == "localhost" && second == "127.0.0.1")
}

func requestSession(r *http.Request) session {
	v, _ := r.Context().Value(sessionKey).(session)
	return v
}

func requestContext(r *http.Request, limit time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), limit)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("multiple JSON values")
	}
	return nil
}

func hashToken(value string) []byte { sum := sha256.Sum256([]byte(value)); return sum[:] }

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func csrfToken(secret []byte, token string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("walactv-csrf:" + token))
	return hex.EncodeToString(mac.Sum(nil))
}

func minTime(a, b time.Time) time.Time {
	if a.IsZero() {
		return b
	}
	if b.IsZero() || a.Before(b) {
		return a
	}
	return b
}
