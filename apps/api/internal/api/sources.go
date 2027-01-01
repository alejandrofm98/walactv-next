package api

import (
	"container/list"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type source struct {
	ID, UserID, Label, AccountKey, Fingerprint string
	Kind                                       string
	PlaylistURL, Base, Username, Password      string
	ExpiresAt                                  time.Time
	AbsoluteExpiresAt                          time.Time
	MaxConnections                             int
	Activity                                   time.Time
	VerifiedAt                                 time.Time
	Saved                                      bool
	workContext                                context.Context
}

type SourceView struct {
	ID             string    `json:"id"`
	Label          string    `json:"label"`
	Kind           string    `json:"kind"`
	AccountKey     string    `json:"accountKey"`
	MaxConnections int       `json:"maxConnections"`
	ExpiresAt      time.Time `json:"expiresAt"`
	Saved          bool      `json:"saved"`
}

type CatalogItem struct {
	ID                 string        `json:"id"`
	Title              string        `json:"title"`
	Kind               string        `json:"kind"`
	ContainerExtension string        `json:"containerExtension,omitempty"`
	CategoryID         string        `json:"categoryId"`
	CategoryName       string        `json:"categoryName,omitempty"`
	Language           string        `json:"language"`
	ImageURL           string        `json:"imageUrl,omitempty"`
	FallbackImageURL   string        `json:"fallbackImageUrl,omitempty"`
	Rating             *float64      `json:"rating,omitempty"`
	Genres             []string      `json:"genres,omitempty"`
	SeriesID           string        `json:"-"`
	URL                string        `json:"-"`
	ContentKey         string        `json:"contentKey,omitempty"`
	VariantCount       int           `json:"variantCount,omitempty"`
	Variants           []CatalogItem `json:"variants,omitempty"`
	Health             string        `json:"health,omitempty"`
}

type Episode struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Season             int    `json:"season"`
	Episode            int    `json:"episode"`
	ContainerExtension string `json:"containerExtension"`
	URL                string `json:"-"`
	ContentKey         string `json:"contentKey,omitempty"`
	ExternalID         string `json:"externalId,omitempty"`
}

type category struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type playback struct {
	ID                   string
	UserID               string
	SessionHash          string
	SourceID             string
	Fingerprint          string
	ExpiresAt            time.Time
	StartedAt            time.Time
	Title                string
	Kind                 string
	ItemID               string
	ContentKey           string
	TraktIdentity        *traktMediaIdentity
	MediaIdentity        *traktMediaIdentity
	Season               int
	Episode              int
	SubtitleCandidates   map[string]externalSubtitleCandidate
	SubtitleLanguages    string
	SubtitleCandidatesAt time.Time
	Format               string
	RootAsset            string
	Assets               map[string]string
	AssetByURL           map[string]string
	AssetUsed            map[string]time.Time
	Ctx                  context.Context
	Cancel               context.CancelFunc
	Done                 chan struct{}
	Active               int
	Closing              bool
	Diagnostic           PlaybackDiagnostic
	LastFailure          *PlaybackMediaFailure
	DiagnosticGeneration uint64
	VOD                  *vodJob
	MediaCtx             context.Context
	MediaCancel          context.CancelFunc
	Tracks               *vodTrackInventory
	RootValidator        string
	MediaDuration        float64
}

// PlaybackDiagnostic contains only a coarse, safe-to-return transport cause.
// It is read and written while privateState.mu is held.
type PlaybackDiagnostic struct {
	Cause          string                `json:"cause"`
	UpstreamStatus int                   `json:"upstreamStatus,omitempty"`
	LastFailure    *PlaybackMediaFailure `json:"lastFailure,omitempty"`
}

// PlaybackMediaFailure contains only a bounded summary of the last failed
// request. It must never include an upstream URL, header, body, or message.
type PlaybackMediaFailure struct {
	Cause          string    `json:"cause"`
	UpstreamStatus int       `json:"upstreamStatus,omitempty"`
	ResourceType   string    `json:"resourceType,omitempty"`
	OccurredAt     time.Time `json:"occurredAt"`
	FailureCount   uint16    `json:"failureCount"`
}

type privateState struct {
	mu                  sync.Mutex
	shuttingDown        bool
	storeMu             sync.Mutex
	cfg                 Config
	generation          map[string]uint64
	sources             map[string]*source
	catalogs            map[string]catalogData
	flights             map[string]*catalogFlight
	playbacks           map[string]*playback
	leases              map[string]map[string]struct{}
	control             *http.Client
	providerCatalog     *http.Client
	media               *http.Client
	images              *http.Client
	catalogSync         map[string]*catalogSyncJob
	sourceWork          map[string]sourceWorkLease
	catalogAccounts     map[string]chan struct{}
	catalogSlots        chan struct{}
	imageMu             sync.Mutex
	imageCache          map[string]*cachedImage
	imageCacheLRU       *list.List
	imageCacheBytes     int
	imageFlights        map[string]*imageFlight
	imageEpoch          map[string]uint64
	imageFetchSlots     chan struct{}
	vodSlots            chan struct{}
	authorized          map[string]map[string]CatalogItem
	guide               *programGuideService
	liveHealth          *liveHealthTracker
	liveHealthHydrateMu sync.Mutex
	liveHealthHydrated  map[string]time.Time
	navTotalMu          sync.Mutex
	navTotals           map[string]liveNavTotalCache
	liveGuideMu         sync.Mutex
	liveGuidePages      map[string]liveGuideGroupCacheEntry
	janitorCancel       context.CancelFunc
	janitorDone         chan struct{}
}

type catalogData struct {
	expires    time.Time
	categories map[string][]category
	items      map[string][]CatalogItem
	episodes   map[string][]Episode
}
type catalogFlight struct {
	done chan struct{}
	data catalogData
	err  error
}

func newPrivateState(cfg Config) *privateState {
	s := &privateState{cfg: cfg, sources: map[string]*source{}, catalogs: map[string]catalogData{}, flights: map[string]*catalogFlight{}, playbacks: map[string]*playback{}, leases: map[string]map[string]struct{}{}, authorized: map[string]map[string]CatalogItem{}, generation: map[string]uint64{}, catalogSync: map[string]*catalogSyncJob{}, sourceWork: map[string]sourceWorkLease{}, catalogAccounts: map[string]chan struct{}{}, catalogSlots: make(chan struct{}, 2), imageCache: map[string]*cachedImage{}, imageCacheLRU: list.New(), imageFlights: map[string]*imageFlight{}, imageEpoch: map[string]uint64{}, imageFetchSlots: make(chan struct{}, 4), vodSlots: make(chan struct{}, 1), guide: newProgramGuideService(), liveHealth: newLiveHealthTracker(), navTotals: map[string]liveNavTotalCache{}, liveGuidePages: map[string]liveGuideGroupCacheEntry{}}
	if cfg.HTTPClient != nil {
		s.control, s.providerCatalog, s.media, s.images = cfg.HTTPClient, cfg.HTTPClient, cfg.HTTPClient, cfg.HTTPClient
	} else {
		s.control = s.newControlClient()
		s.providerCatalog = s.newControlClient()
		s.providerCatalog.Timeout = catalogRequestTimeout
		s.media = s.newMediaClient()
		s.images = s.newImageClient()
	}
	if !cfg.DisableBackgroundWorkers {
		janitorCtx, janitorCancel := context.WithCancel(context.Background())
		s.janitorCancel = janitorCancel
		s.janitorDone = make(chan struct{})
		go s.janitor(janitorCtx)
	}
	if cfg.DB != nil && !cfg.DisableBackgroundWorkers {
		s.recoverInterruptedCatalogSyncs()
	}
	return s
}

func (s *privateState) stopJanitor(ctx context.Context) error {
	if s.janitorCancel != nil {
		s.janitorCancel()
	}
	if s.janitorDone == nil {
		return nil
	}
	select {
	case <-s.janitorDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *API) listSources(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	if err := a.private.checkSourceSession(ctx, sess); err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las fuentes guardadas.")
		}
		return
	}
	var loaded []*source
	var err error
	if a.cfg.DB == nil {
		a.private.mu.Lock()
		for _, src := range a.private.sources {
			if src.UserID == sess.User.ID {
				loaded = append(loaded, src)
			}
		}
		a.private.mu.Unlock()
	} else {
		loaded, err = a.private.loadSources(ctx, sess.User.ID, sess.Absolute)
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las fuentes guardadas.")
		return
	}
	a.private.mu.Lock()
	now := time.Now()
	seen := make(map[string]struct{}, len(loaded))
	out := make([]SourceView, 0, len(loaded))
	for _, restored := range loaded {
		seen[restored.ID] = struct{}{}
		src := restored
		if current := a.private.sources[src.ID]; current != nil && current.UserID == sess.User.ID {
			src = current
			src.AbsoluteExpiresAt = sess.Absolute
		}
		src.Activity = now
		src.ExpiresAt = minTime(now.Add(30*time.Minute), sess.Absolute)
		src.Saved = a.cfg.DB != nil
		a.private.sources[src.ID] = src
		out = append(out, src.view())
	}
	for id, current := range a.private.sources {
		if current.UserID == sess.User.ID {
			if _, ok := seen[id]; !ok {
				a.private.dropPlaybackForSourceLocked(id)
				delete(a.private.sources, id)
				a.private.forgetSourceLocked(id)
			}
		}
	}
	activeForSync := make([]*source, 0, len(loaded))
	for _, restored := range loaded {
		if current := a.private.sources[restored.ID]; current != nil {
			activeForSync = append(activeForSync, current)
		}
	}
	a.private.mu.Unlock()
	if a.cfg.DB != nil {
		for _, current := range activeForSync {
			status, statusErr := a.private.catalogStatus(r.Context(), current.ID)
			if statusErr == nil && status.Status == "empty" {
				a.private.startCatalogSync(current)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out})
}

func (a *API) createSource(w http.ResponseWriter, r *http.Request) {
	var input struct {
		SourceType     string `json:"sourceType"`
		PlaylistURL    string `json:"playlistUrl"`
		ServerURL      string `json:"serverUrl"`
		Username       string `json:"username"`
		Password       string `json:"password"`
		MaxConnections int    `json:"maxConnections"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, 400, "INVALID_INPUT", "Solicitud de fuente no válida.")
		return
	}
	kind := normalizeSourceKind(input.SourceType)
	if kind == "" {
		writeError(w, 400, "INVALID_INPUT", "Tipo de fuente no válido.")
		return
	}
	base, username, password, host := "", "", "", ""
	label, maxConn := "Lista privada", 1
	if kind == sourceKindM3U {
		if input.ServerURL != "" || input.Username != "" || input.Password != "" || strings.TrimSpace(input.PlaylistURL) == "" || len(input.PlaylistURL) > m3uMaxURLBytes {
			writeError(w, 400, "INVALID_INPUT", "Solicitud de fuente no válida.")
			return
		}
		if input.MaxConnections != 0 {
			if input.MaxConnections < 1 || input.MaxConnections > 64 {
				writeError(w, 400, "INVALID_INPUT", "Las conexiones simultáneas deben estar entre 1 y 64.")
				return
			}
			maxConn = input.MaxConnections
		}
		parsed, err := parseM3USourceURL(input.PlaylistURL, a.cfg.ProviderPorts)
		if err != nil || !a.private.allowedHost(parsed.Host) {
			writeError(w, 400, "INVALID_SOURCE", "La URL de la lista M3U no está permitida.")
			return
		}
		ctx, cancel := requestContext(r, 15*time.Second)
		err = a.private.validateM3UPlaylist(ctx, parsed)
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				writeError(w, 504, "UPSTREAM_TIMEOUT", "La lista M3U tardó demasiado en responder.")
			} else {
				writeError(w, 502, "SOURCE_REJECTED", "La lista M3U no está disponible o no es válida.")
			}
			return
		}
		base, host = parsed.Base, parsed.Host
		input.PlaylistURL = parsed.URL
		label = "Lista M3U"
	} else {
		if input.MaxConnections != 0 {
			writeError(w, 400, "INVALID_INPUT", "Las conexiones simultáneas de Xtream las define el proveedor.")
			return
		}
		if input.ServerURL != "" || input.Username != "" || input.Password != "" {
			if input.PlaylistURL != "" || input.Username == "" || input.Password == "" || len(input.Username) > 256 || len(input.Password) > 512 || len(input.ServerURL) > 2048 {
				writeError(w, 400, "INVALID_INPUT", "Solicitud de fuente no válida.")
				return
			}
			var err error
			if strings.TrimSpace(input.ServerURL) != "" {
				input.PlaylistURL, err = configuredProviderPlaylistWithPorts(input.ServerURL, input.Username, input.Password, a.cfg.ProviderPorts)
				if err != nil {
					writeError(w, 400, "INVALID_SOURCE", "El servidor del proveedor no es válido.")
					return
				}
			} else if input.ServerURL != "" {
				writeError(w, 400, "INVALID_INPUT", "Solicitud de fuente no válida.")
				return
			} else {
				input.PlaylistURL, err = configuredProviderPlaylistWithPorts(a.cfg.ProviderURL, input.Username, input.Password, a.cfg.ProviderPorts)
				if err != nil {
					writeError(w, 503, "PROVIDER_NOT_CONFIGURED", "El proveedor IPTV no está configurado.")
					return
				}
			}
		}
		var err error
		base, username, password, host, err = parsePlaylistURLWithPorts(input.PlaylistURL, a.cfg.ProviderPorts)
		if err != nil || !a.private.allowedHost(host) {
			writeError(w, 400, "INVALID_SOURCE", "La URL de la lista no está permitida.")
			return
		}
		ctx, cancel := requestContext(r, 15*time.Second)
		info, providerErr := a.private.providerCall(ctx, base, username, password, "", nil)
		cancel()
		if providerErr != nil || !accountActive(info) {
			writeError(w, 502, "SOURCE_REJECTED", "El proveedor no aceptó esta cuenta.")
			return
		}
		userInfo, _ := info["user_info"].(map[string]any)
		maxConn = asInt(userInfo["max_connections"])
		if maxConn < 1 || maxConn > 64 {
			maxConn = 1
		}
		input.PlaylistURL = strings.TrimSpace(input.PlaylistURL)
	}
	user := requestSession(r)
	accountKey, fingerprint := a.private.sourceIdentity(kind, base, username, input.PlaylistURL)
	id, err := randomToken(18)
	if err != nil {
		writeError(w, 500, "INTERNAL", "No se pudo crear la fuente.")
		return
	}
	now := time.Now().UTC()
	abs := user.Absolute
	if abs.IsZero() {
		abs = now.Add(12 * time.Hour)
	}
	created := &source{ID: id, UserID: user.User.ID, Label: label, Kind: kind, AccountKey: accountKey, Fingerprint: fingerprint, PlaylistURL: input.PlaylistURL, Base: base, Username: username, Password: password, ExpiresAt: minTime(now.Add(30*time.Minute), abs), AbsoluteExpiresAt: abs, Activity: now, VerifiedAt: now, MaxConnections: maxConn, Saved: a.cfg.DB != nil}
	a.private.storeMu.Lock()
	storeCtx, storeCancel := requestContext(r, 5*time.Second)
	defer storeCancel()
	if err := a.private.checkSourceSession(storeCtx, user); err != nil {
		a.private.storeMu.Unlock()
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo guardar la fuente.")
		}
		return
	}
	var previousID string
	if a.cfg.DB != nil {
		if err := a.cfg.DB.QueryRow(storeCtx, `SELECT id FROM sources WHERE user_id=$1`, user.User.ID).Scan(&previousID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			a.private.storeMu.Unlock()
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo guardar la fuente.")
			return
		}
	}
	if err := a.private.saveSource(storeCtx, created, hashToken(user.Token)); err != nil {
		a.private.storeMu.Unlock()
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo guardar la fuente.")
		return
	}
	if previousID != "" {
		a.cancelAutomaticSource(previousID)
	}
	a.private.mu.Lock()
	created.workContext = a.private.sourceWorkContextLocked(id)
	for oldID, old := range a.private.sources {
		if old.UserID == user.User.ID {
			a.private.dropPlaybackForSourceLocked(oldID)
			delete(a.private.sources, oldID)
			a.private.forgetSourceLocked(oldID)
		}
	}
	a.private.sources[id] = created
	view := created.view()
	a.private.mu.Unlock()
	a.private.storeMu.Unlock()
	if a.cfg.DB != nil {
		a.private.startCatalogSync(created)
	}
	writeJSON(w, http.StatusCreated, view)
}

func (a *API) updateSourceMaxConnections(w http.ResponseWriter, r *http.Request) {
	var input struct {
		MaxConnections int `json:"maxConnections"`
	}
	if decodeJSON(w, r, &input) != nil || input.MaxConnections < 1 || input.MaxConnections > 64 {
		writeError(w, 400, "INVALID_INPUT", "Las conexiones simultáneas deben estar entre 1 y 64.")
		return
	}
	sess := requestSession(r)
	id := r.PathValue("id")
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	if err := a.private.checkSourceSession(ctx, sess); err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las conexiones simultáneas.")
		}
		return
	}
	a.private.mu.Lock()
	src := a.private.sources[id]
	a.private.mu.Unlock()
	if src != nil && src.UserID != sess.User.ID {
		src = nil
	}
	if src == nil && a.cfg.DB != nil {
		loaded, err := a.private.loadSource(ctx, sess.User.ID, id, sess.Absolute)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
			return
		}
		src = loaded
	}
	if src == nil || src.UserID != sess.User.ID {
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	if !src.isM3U() {
		writeError(w, 400, "INVALID_INPUT", "Las conexiones simultáneas de Xtream las define el proveedor.")
		return
	}
	if a.cfg.DB != nil {
		tag, err := a.cfg.DB.Exec(ctx, `UPDATE sources SET max_connections=$2,updated_at=now() WHERE id=$1 AND user_id=$3`, id, input.MaxConnections, sess.User.ID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las conexiones simultáneas.")
			return
		}
		if tag.RowsAffected() != 1 {
			writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
			return
		}
	}
	a.private.mu.Lock()
	if current := a.private.sources[id]; current != nil {
		if current.UserID != sess.User.ID {
			a.private.mu.Unlock()
			writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
			return
		}
		src = current
	} else {
		a.private.sources[id] = src
	}
	src.MaxConnections = input.MaxConnections
	view := src.view()
	a.private.mu.Unlock()
	writeJSON(w, http.StatusOK, view)
}

func (a *API) deleteSource(w http.ResponseWriter, r *http.Request) {
	s := requestSession(r)
	id := r.PathValue("id")
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	if err := a.private.checkSourceSession(ctx, s); err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo eliminar la fuente.")
		}
		return
	}
	deleted, err := a.private.deleteSavedSource(ctx, s.User.ID, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo eliminar la fuente.")
		return
	}
	if !deleted {
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	a.cancelAutomaticSource(id)
	a.identityMu.Lock()
	for key, worker := range a.identityCancel {
		if strings.HasPrefix(key, id+"/") || strings.HasPrefix(key, "episode/"+id+"/") {
			worker.cancel()
			delete(a.identityCancel, key)
		}
	}
	for key := range a.identitySessions {
		if strings.HasPrefix(key, id+"/") {
			delete(a.identitySessions, key)
		}
	}
	a.identityMu.Unlock()
	a.private.mu.Lock()
	src := a.private.sources[id]
	// A background sync may hold a persisted source without a web session.
	// Its work must still be cancelled when the owner deletes the source.
	if a.cfg.DB != nil && src == nil {
		a.private.forgetSourceLocked(id)
	}
	if (src == nil || src.UserID != s.User.ID) && a.cfg.DB == nil {
		a.private.mu.Unlock()
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	if src != nil && src.UserID == s.User.ID {
		a.private.dropPlaybackForSourceLocked(id)
		delete(a.private.sources, id)
		a.private.forgetSourceLocked(id)
	}
	a.private.mu.Unlock()
	a.discovery.invalidateSource(id)
	a.versions.invalidateSource(id)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) getCategories(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB != nil {
		src, ok := a.catalogSource(w, r)
		if !ok {
			return
		}
		typ := r.URL.Query().Get("type")
		language := r.URL.Query().Get("language")
		if !validCatalogType(typ) || !validCatalogLanguage(language) {
			writeError(w, 400, "INVALID_INPUT", "Tipo de catálogo no válido.")
			return
		}
		rows, err := a.private.dbCategories(r.Context(), src.ID, typ, language)
		if err != nil {
			writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las categorías del catálogo.")
			return
		}
		writeJSON(w, 200, map[string]any{"categories": rows})
		return
	}
	sess := requestSession(r)
	src, ok, err := a.private.sourceFor(r.Context(), sess, r.PathValue("id"))
	if !ok {
		if err != nil {
			if errors.Is(err, errSourceSessionRevoked) {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
				return
			}
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
			return
		}
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	typ := r.URL.Query().Get("type")
	language := r.URL.Query().Get("language")
	if !validCatalogType(typ) || !validCatalogLanguage(language) {
		writeError(w, 400, "INVALID_INPUT", "Tipo de catálogo no válido.")
		return
	}
	data, err := a.private.catalog(r.Context(), src, typ, "")
	if err != nil {
		providerError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"categories": data.categories[typ]})
}

func (a *API) getItems(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB != nil {
		src, ok := a.catalogSource(w, r)
		if !ok {
			return
		}
		kind, cat, lang, year, page, pageSize, err := parseCatalogPage(r.URL.Query())
		if err != nil {
			writeError(w, 400, "INVALID_INPUT", "Consulta de catálogo no válida.")
			return
		}
		var items []CatalogItem
		var total int
		var hasMore bool
		guideOnly := false
		if rawGuide := r.URL.Query().Get("guide"); rawGuide != "" {
			if rawGuide != "0" && rawGuide != "1" {
				writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
				return
			}
			if rawGuide == "1" {
				if kind != "live" {
					writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
					return
				}
				guideOnly = true
			}
		}
		grouped := false
		if rawGrouped := r.URL.Query().Get("grouped"); rawGrouped != "" {
			if rawGrouped != "0" && rawGrouped != "1" || rawGrouped == "1" && !guideOnly {
				writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
				return
			}
			if rawGrouped == "1" {
				grouped = true
			}
		}
		includeHidden := false
		if rawIncludeHidden := r.URL.Query().Get("includeHidden"); rawIncludeHidden != "" {
			if (rawIncludeHidden != "0" && rawIncludeHidden != "1") || kind != "live" {
				writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
				return
			}
			includeHidden = rawIncludeHidden == "1"
		}
		var hiddenLive map[string]struct{}
		if kind == "live" {
			hiddenLive = a.hiddenLiveChannels(r.Context(), src.ID)
		}
		if r.URL.Query().Get("unified") == "1" && (kind == "movie" || kind == "series") {
			genre, valid := unifiedGenreID(kind, r.URL.Query().Get("genre"))
			other := r.URL.Query().Get("unidentified")
			if !valid || (other != "" && other != "1") {
				writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
				return
			}
			search := strings.TrimSpace(r.URL.Query().Get("search"))
			if other == "1" && search == "" && genre == 0 {
				items, hasMore, err = a.queryUnidentifiedPage(r.Context(), requestSession(r).User.ID, src.ID, kind, cat, lang, year, page, pageSize)
				total = -1
			} else {
				items, total, err = a.queryUnifiedCatalog(r.Context(), requestSession(r).User.ID, src.ID, kind, cat, lang, search, genre, other == "1", year, page, pageSize)
			}
		} else {
			search := strings.TrimSpace(r.URL.Query().Get("search"))
			excludedHidden := []string{}
			if kind == "live" && !includeHidden {
				excludedHidden = sortedStringSet(hiddenLive)
			}
			if grouped {
				var groupedActive bool
				items, total, groupedActive, err = a.queryCatalogLiveGuideGroups(r.Context(), src.ID, cat, lang, search, year, page, pageSize, hiddenLive, includeHidden)
				if err == nil && groupedActive {
					hasMore = page*pageSize < total
				} else if err == nil {
					grouped = false
					items, total, err = a.queryCatalogItems(r.Context(), src.ID, kind, cat, lang, search, year, page, pageSize, guideOnly, excludedHidden)
				}
			} else {
				items, total, err = a.queryCatalogItems(r.Context(), src.ID, kind, cat, lang, search, year, page, pageSize, guideOnly, excludedHidden)
			}
		}
		if err != nil {
			writeError(w, 503, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar los elementos del catálogo.")
			return
		}
		if kind == "live" && includeHidden && len(hiddenLive) > 0 {
			items = applyLiveItemHealth(items, hiddenLive, true)
		}
		a.applyCachedPosters(r.Context(), requestSession(r).User.ID, src.ID, kind, items)
		a.private.mu.Lock()
		if a.private.authorized[src.ID] == nil {
			a.private.authorized[src.ID] = map[string]CatalogItem{}
		}
		for _, item := range items {
			a.private.authorized[src.ID][item.ContentKey] = item
			for _, variant := range item.Variants {
				a.private.authorized[src.ID][variant.ContentKey] = variant
			}
		}
		a.private.mu.Unlock()
		response := map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize, "hasMore": hasMore}
		if grouped {
			response["grouped"] = true
		}
		writeJSON(w, 200, response)
		return
	}
	sess := requestSession(r)
	src, ok, err := a.private.sourceFor(r.Context(), sess, r.PathValue("id"))
	if !ok {
		if err != nil {
			if errors.Is(err, errSourceSessionRevoked) {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
				return
			}
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
			return
		}
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	q := r.URL.Query()
	typ, cat := q.Get("type"), q.Get("categoryId")
	if !validCatalogType(typ) || !numericID(cat) {
		writeError(w, 400, "INVALID_INPUT", "Consulta de catálogo no válida.")
		return
	}
	page := positiveInt(q.Get("page"), 1)
	pageSize := positiveInt(q.Get("pageSize"), 40)
	if pageSize > 100 {
		pageSize = 100
	}
	data, err := a.private.catalog(r.Context(), src, typ, cat)
	if err != nil {
		providerError(w, err)
		return
	}
	all := data.items[typ+":"+cat]
	search := strings.ToLower(strings.TrimSpace(q.Get("search")))
	includeHidden := q.Get("includeHidden") == "1"
	if rawIncludeHidden := q.Get("includeHidden"); rawIncludeHidden != "" && (rawIncludeHidden != "0" && rawIncludeHidden != "1" || typ != "live") {
		writeError(w, 400, "INVALID_INPUT", "Filtro de catálogo no válido.")
		return
	}
	var hiddenLive map[string]struct{}
	if typ == "live" {
		hiddenLive = a.hiddenLiveChannels(r.Context(), src.ID)
	}
	filtered := make([]CatalogItem, 0, len(all))
	for _, item := range all {
		if search == "" || strings.Contains(strings.ToLower(item.Title), search) {
			filtered = append(filtered, item)
		}
	}
	if typ == "live" && len(hiddenLive) > 0 {
		filtered = applyLiveItemHealth(filtered, hiddenLive, includeHidden)
	}
	start := (page - 1) * pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	writeJSON(w, 200, map[string]any{"items": filtered[start:end], "total": len(filtered), "page": page, "pageSize": pageSize})
}

// getCatalogItem resolves a single item from the authenticated source's active
// catalog generation. It deliberately does not search titles or provider URLs.
func (a *API) getCatalogItem(w http.ResponseWriter, r *http.Request) {
	src, ok := a.catalogSource(w, r)
	if !ok {
		return
	}
	kind, itemID := r.PathValue("kind"), r.PathValue("itemId")
	if !validCatalogType(kind) || !numericID(itemID) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Elemento de catálogo no válido.")
		return
	}
	if a.cfg.DB != nil {
		generation, err := a.private.activeGeneration(r.Context(), src.ID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el elemento del catálogo.")
			return
		}
		if generation == 0 {
			writeError(w, http.StatusServiceUnavailable, "CATALOG_NOT_READY", "El catálogo se está preparando.")
			return
		}
		item, found, err := a.private.dbCatalogItem(r.Context(), src, kind, itemID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el elemento del catálogo.")
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento del catálogo.")
			return
		}
		items := []CatalogItem{item}
		if kind == "live" {
			if hidden := a.hiddenLiveChannels(r.Context(), src.ID); len(hidden) > 0 {
				if _, hiddenItem := hidden[item.ID]; hiddenItem {
					items[0].Health = "degraded"
				}
			}
		}
		a.applyCachedPosters(r.Context(), requestSession(r).User.ID, src.ID, kind, items)
		writeJSON(w, http.StatusOK, items[0])
		return
	}

	writeError(w, http.StatusServiceUnavailable, "CATALOG_LOOKUP_UNAVAILABLE", "El catálogo no está disponible.")
}

func (a *API) getEpisodes(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	src, ok, err := a.private.sourceFor(r.Context(), sess, r.PathValue("id"))
	if !ok {
		if err != nil {
			if errors.Is(err, errSourceSessionRevoked) {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
				return
			}
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar la fuente.")
			return
		}
		writeError(w, 404, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	seriesID := r.PathValue("seriesId")
	if !numericID(seriesID) {
		writeError(w, 400, "INVALID_INPUT", "ID de serie no válido.")
		return
	}
	data, err := a.private.episodes(r.Context(), src, seriesID)
	if err != nil {
		providerError(w, err)
		return
	}
	eps := append([]Episode(nil), data.episodes[seriesID]...)
	sort.Slice(eps, func(i, j int) bool {
		if eps[i].Season == eps[j].Season {
			return eps[i].Episode < eps[j].Episode
		}
		return eps[i].Season < eps[j].Season
	})
	// The background worker resolves episodes; opening a list only reads results.
	if a.cfg.DB != nil {
		a.attachAutomaticEpisodeIdentities(r.Context(), sess.User.ID, src.ID, seriesID, eps)
	}
	states := map[string]map[string]any{}
	if len(eps) > 0 {
		keys := make([]string, 0, len(eps))
		for _, episode := range eps {
			if episode.ContentKey != "" {
				keys = append(keys, episode.ContentKey)
			}
		}
		if loaded, err := a.libraryItemStatesForKeys(r.Context(), sess.User.ID, keys); err == nil {
			states = loaded
		}
	}
	writeJSON(w, 200, map[string]any{"episodes": eps, "states": states})
}

func (s *source) view() SourceView {
	kind := normalizeSourceKind(s.Kind)
	if kind == "" {
		kind = sourceKindXtream
	}
	maxConn := s.MaxConnections
	if maxConn < 1 || maxConn > 64 {
		maxConn = 1
	}
	return SourceView{ID: s.ID, Label: s.Label, Kind: kind, AccountKey: s.AccountKey, MaxConnections: maxConn, ExpiresAt: s.ExpiresAt, Saved: s.Saved}
}
func (s *privateState) sourceFor(ctx context.Context, sess session, id string) (*source, bool, error) {
	userID, absolute := sess.User.ID, sess.Absolute
	generation := sess.Generation
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.checkSourceSession(checkCtx, sess); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	src := s.sources[id]
	if src != nil && src.UserID != userID {
		s.mu.Unlock()
		return nil, false, nil
	}
	now := time.Now()
	if src != nil && now.After(src.ExpiresAt) {
		s.dropPlaybackForSourceLocked(id)
		delete(s.sources, id)
		s.forgetSourceLocked(id)
		src = nil
	}
	if !absolute.IsZero() && now.After(absolute) {
		s.mu.Unlock()
		return nil, false, nil
	}
	if src != nil {
		if src.workContext == nil {
			src.workContext = s.sourceWorkContextLocked(id)
		}
		if !absolute.IsZero() {
			src.AbsoluteExpiresAt = absolute
		}
		src.ExpiresAt = minTime(now.Add(30*time.Minute), src.AbsoluteExpiresAt)
		src.Activity = now
		s.mu.Unlock()
		return src, true, nil
	}
	s.mu.Unlock()
	if s.cfg.DB == nil {
		return nil, false, nil
	}
	restored, err := s.loadSource(checkCtx, userID, id, absolute)
	if err != nil {
		return nil, false, err
	}
	if restored == nil {
		return nil, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation[userID] != generation {
		return nil, false, errSourceSessionRevoked
	}
	if current := s.sources[id]; current != nil {
		if current.UserID != userID {
			return nil, false, nil
		}
		return current, true, nil
	}
	restored.workContext = s.sourceWorkContextLocked(id)
	s.sources[id] = restored
	return restored, true, nil
}

func (s *privateState) ensureSourceActive(ctx context.Context, src *source) error {
	now := time.Now()
	s.mu.Lock()
	if s.sources[src.ID] != src || now.After(src.ExpiresAt) {
		s.mu.Unlock()
		return errSourceRemoved
	}
	if src.isM3U() {
		s.mu.Unlock()
		return nil
	}
	if !src.VerifiedAt.IsZero() && now.Sub(src.VerifiedAt) < 60*time.Second {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	info, err := s.sourceProviderCall(ctx, src, "", nil)
	if err != nil {
		return err
	}
	if !accountActive(info) {
		return errProvider
	}
	userInfo, _ := info["user_info"].(map[string]any)
	maxConn := asInt(userInfo["max_connections"])
	if maxConn < 1 || maxConn > 64 {
		maxConn = 1
	}
	s.mu.Lock()
	if s.sources[src.ID] != src || time.Now().After(src.ExpiresAt) {
		s.mu.Unlock()
		return errSourceRemoved
	}
	src.MaxConnections = maxConn
	src.VerifiedAt = time.Now()
	s.mu.Unlock()
	if s.cfg.DB != nil {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		tag, err := s.cfg.DB.Exec(ctx, "UPDATE sources SET max_connections=$2,updated_at=now() WHERE id=$1 AND user_id=$3", src.ID, maxConn, src.UserID)
		if err != nil || tag.RowsAffected() != 1 {
			return errSourceStore
		}
	}
	return nil
}

func (s *privateState) knownContent(userID, key, kind string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for sourceID, src := range s.sources {
		if src.UserID != userID || now.After(src.ExpiresAt) {
			continue
		}
		if item, ok := s.authorized[sourceID][key]; ok && item.Kind == kind {
			return item.Title, true
		}
	}
	return "", false
}

func (s *privateState) authorizedItem(sourceID, kind, id string) (CatalogItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.authorized[sourceID] {
		if item.ID == id && item.Kind == kind {
			return item, true
		}
	}
	return CatalogItem{}, false
}

func (s *privateState) forgetSourceLocked(sourceID string) {
	if job := s.catalogSync[sourceID]; job != nil {
		job.cancel()
	}
	delete(s.authorized, sourceID)
	if work, ok := s.sourceWork[sourceID]; ok {
		work.cancel()
		delete(s.sourceWork, sourceID)
	}
	s.guide.invalidateSource(sourceID)
	if s.liveHealth != nil {
		s.liveHealth.forgetSource(sourceID)
	}
	s.liveHealthHydrateMu.Lock()
	delete(s.liveHealthHydrated, sourceID)
	s.liveHealthHydrateMu.Unlock()
	s.liveGuideMu.Lock()
	for key := range s.liveGuidePages {
		if strings.HasPrefix(key, sourceID+"\x00") {
			delete(s.liveGuidePages, key)
		}
	}
	s.liveGuideMu.Unlock()
	for key := range s.catalogs {
		if strings.HasPrefix(key, sourceID+":") {
			delete(s.catalogs, key)
		}
	}
	s.purgeSourceImages(sourceID)
}

// evictSourceSessionLocked drops session-scoped state while leaving a persistent
// source and its background catalog synchronization intact (logout path).
func (s *privateState) evictSourceSessionLocked(sourceID string) {
	delete(s.authorized, sourceID)
	for key := range s.catalogs {
		if strings.HasPrefix(key, sourceID+":") {
			delete(s.catalogs, key)
		}
	}
	s.purgeSourceImages(sourceID)
}

func (s *privateState) dropPlaybackForSourceLocked(sourceID string) {
	for id, p := range s.playbacks {
		if p.SourceID == sourceID {
			s.releasePlaybackLocked(id)
		}
	}
}
func (s *privateState) releasePlaybackLocked(id string) {
	p := s.playbacks[id]
	if p == nil {
		return
	}
	p.Closing = true
	if p.VOD != nil {
		p.VOD.stop()
	}
	if p.Cancel != nil {
		p.Cancel()
	}
	if p.Active == 0 {
		s.finalizePlaybackLocked(id, p)
	}
}

func (s *privateState) finalizePlaybackLocked(id string, p *playback) {
	if s.playbacks[id] != p {
		return
	}
	delete(s.playbacks, id)
	if set := s.leases[p.Fingerprint]; set != nil {
		delete(set, id)
		if len(set) == 0 {
			delete(s.leases, p.Fingerprint)
		}
	}
	if p.Done != nil {
		close(p.Done)
	}
}

func (s *privateState) endMediaRequest(id string, p *playback) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.playbacks[id] != p {
		return
	}
	if p.Active > 0 {
		p.Active--
	}
	if p.Closing && p.Active == 0 {
		s.finalizePlaybackLocked(id, p)
	}
}

func (s *privateState) catalog(ctx context.Context, src *source, typ, id string) (catalogData, error) {
	key := src.ID + ":" + typ + ":" + id
	s.mu.Lock()
	if data, ok := s.catalogs[key]; ok && time.Now().Before(data.expires) {
		s.mu.Unlock()
		return data, nil
	}
	if flight, ok := s.flights[key]; ok {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return catalogData{}, ctx.Err()
		case <-flight.done:
			return flight.data, flight.err
		}
	}
	flight := &catalogFlight{done: make(chan struct{})}
	s.flights[key] = flight
	s.mu.Unlock()
	data, loaded, err := s.loadCatalog(ctx, src, catalogStoreKey(typ, id))
	if err == nil && !loaded {
		data, err = s.fetchCatalog(ctx, src, typ, id)
		if err == nil {
			data.expires = time.Now().Add(60 * time.Second)
			err = s.saveCatalog(ctx, src, catalogStoreKey(typ, id), data)
		}
	}
	s.mu.Lock()
	flight.data, flight.err = data, err
	if err == nil && s.sources[src.ID] != src {
		flight.err = errSourceRemoved
	} else if err == nil {
		s.catalogs[key] = data
		s.rememberCatalogLocked(src.ID, data)
		flight.data = data
	}
	delete(s.flights, key)
	close(flight.done)
	s.mu.Unlock()
	return data, flight.err
}

func (s *privateState) fetchCatalog(ctx context.Context, src *source, typ, id string) (catalogData, error) {
	data := catalogData{categories: map[string][]category{}, items: map[string][]CatalogItem{}, episodes: map[string][]Episode{}}
	if src.isM3U() {
		full, err := s.parseM3UData(ctx, src)
		if err != nil {
			return data, err
		}
		data.categories[typ] = full.categories[typ]
		if id != "" {
			data.items[typ+":"+id] = full.items[typ+":"+id]
		}
		return data, nil
	}
	catAction, streamAction := "get_live_categories", "get_live_streams"
	idField := "stream_id"
	switch typ {
	case "movie":
		catAction, streamAction, idField = "get_vod_categories", "get_vod_streams", "stream_id"
	case "series":
		catAction, streamAction, idField = "get_series_categories", "get_series", "series_id"
	}
	raw, err := s.sourceProviderCall(ctx, src, catAction, nil)
	if err != nil {
		return data, err
	}
	data.categories[typ] = parseCategories(raw)
	if id != "" {
		values := url.Values{"category_id": {id}}
		streams, err := s.sourceProviderCall(ctx, src, streamAction, values)
		if err != nil {
			return data, err
		}
		data.items[typ+":"+id] = parseItems(streams, typ, idField, src.AccountKey, s.cfg.IdentityKey)
		for i := range data.items[typ+":"+id] {
			if data.items[typ+":"+id][i].CategoryID == "" {
				data.items[typ+":"+id][i].CategoryID = id
			}
		}
	}
	return data, nil
}

func (s *privateState) episodes(ctx context.Context, src *source, seriesID string) (catalogData, error) {
	if src.isM3U() {
		return s.m3uEpisodes(ctx, src, seriesID)
	}
	key := src.ID + ":episodes:" + seriesID
	s.mu.Lock()
	if data, ok := s.catalogs[key]; ok && time.Now().Before(data.expires) {
		s.mu.Unlock()
		return data, nil
	}
	if flight, ok := s.flights[key]; ok {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return catalogData{}, ctx.Err()
		case <-flight.done:
			return flight.data, flight.err
		}
	}
	flight := &catalogFlight{done: make(chan struct{})}
	s.flights[key] = flight
	s.mu.Unlock()
	storeKey := episodesStoreKey(seriesID)
	data, loaded, err := s.loadCatalog(ctx, src, storeKey)
	if err == nil && !loaded {
		data = catalogData{categories: map[string][]category{}, items: map[string][]CatalogItem{}, episodes: map[string][]Episode{}}
		raw, providerErr := s.sourceProviderCall(ctx, src, "get_series_info", url.Values{"series_id": {seriesID}})
		err = providerErr
		if err == nil {
			episodes := parseEpisodes(raw, src.AccountKey, s.cfg.IdentityKey)
			if len(episodes) == 0 {
				err = errCatalog
			} else {
				data.episodes[seriesID] = episodes
			}
		}
		if err == nil {
			data.expires = time.Now().Add(60 * time.Second)
			err = s.saveCatalog(ctx, src, storeKey, data)
		}
	}
	s.mu.Lock()
	flight.data, flight.err = data, err
	if err == nil && s.sources[src.ID] != src {
		flight.err = errSourceRemoved
	} else if err == nil {
		s.catalogs[key] = data
		s.rememberCatalogLocked(src.ID, data)
		flight.data = data
	}
	delete(s.flights, key)
	close(flight.done)
	s.mu.Unlock()
	return data, flight.err
}

func (s *privateState) rememberCatalogLocked(sourceID string, data catalogData) {
	if s.authorized[sourceID] == nil {
		s.authorized[sourceID] = map[string]CatalogItem{}
	}
	for _, items := range data.items {
		for _, item := range items {
			s.authorized[sourceID][item.ContentKey] = item
		}
	}
	for _, episodes := range data.episodes {
		for _, episode := range episodes {
			s.authorized[sourceID][episode.ContentKey] = CatalogItem{ID: episode.ID, Title: episode.Title, Kind: "episode", ContainerExtension: episode.ContainerExtension, ContentKey: episode.ContentKey}
		}
	}
}

func (s *privateState) providerCall(ctx context.Context, base, username, password, action string, extra url.Values) (map[string]any, error) {
	return s.providerCallLimited(ctx, base, username, password, action, extra, 5<<20)
}

func (s *privateState) providerCallLimited(ctx context.Context, base, username, password, action string, extra url.Values, maxBody int64) (map[string]any, error) {
	u, err := url.Parse(base + "/player_api.php")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("username", username)
	q.Set("password", password)
	if action != "" {
		q.Set("action", action)
	}
	for k, values := range extra {
		for _, v := range values {
			q.Add(k, v)
		}
	}
	u.RawQuery = q.Encode()
	client := s.control
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errProvider
	}
	if maxBody < 1 {
		return nil, errTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBody {
		return nil, errTooLarge
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err == nil && out != nil {
		return out, nil
	}
	var list []map[string]any
	if err := json.Unmarshal(body, &list); err == nil {
		return map[string]any{"_list": list}, nil
	}
	return nil, errProvider
}

func (s *privateState) newControlClient() *http.Client {
	transport := &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 15 * time.Second, IdleConnTimeout: 30 * time.Second, DialContext: s.dialPublic}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: s.controlCheckRedirect}
}

func (s *privateState) controlCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 0 && (req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme) {
		return http.ErrUseLastResponse
	}
	if len(via) > 3 {
		return errors.New("too many redirects")
	}
	if (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.User != nil || !s.allowedHost(req.URL.Hostname()) {
		return errors.New("redirect host is not allowed")
	}
	return nil
}

func (s *privateState) dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if !s.allowedHost(host) {
		return nil, errors.New("host is not allowed")
	}
	return s.dialPublicHost(ctx, network, host, port)
}

func (s *privateState) dialMediaPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if strings.Contains(host, "%") {
		return nil, errors.New("IPv6 zones are not allowed")
	}
	return s.dialMediaPublicHost(ctx, network, host, port)
}

func (s *privateState) dialPublicHost(ctx context.Context, network, host, port string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return dialPublicHostWithPorts(ctx, network, host, port, s.cfg.ProviderPorts, resolvePublicHost, dialer.DialContext)
}

func dialPublicHostWith(ctx context.Context, network, host, port string, lookup func(context.Context, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	return dialPublicHostWithPorts(ctx, network, host, port, nil, lookup, dial)
}

func dialPublicHostWithPorts(ctx context.Context, network, host, port string, extraPorts []string, lookup func(context.Context, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if port != "80" && port != "443" && !portAllowedIn(port, extraPorts) {
		return nil, errors.New("provider port is not allowed")
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	return dialSelectedIP(ctx, network, host, port, ips, publicIP, dial)
}

func resolvePublicHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func (s *privateState) dialMediaPublicHost(ctx context.Context, network, host, port string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	return dialMediaHostWithPorts(ctx, network, host, port, s.cfg.ProviderPorts, resolveMediaHost, dialer.DialContext)
}

func dialMediaHostWith(ctx context.Context, network, host, port string, lookup func(context.Context, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	return dialMediaHostWithPorts(ctx, network, host, port, nil, lookup, dial)
}

func dialMediaHostWithPorts(ctx context.Context, network, host, port string, extraPorts []string, lookup func(context.Context, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if !mediaDialPortAllowedWithExtras(port, extraPorts) {
		return nil, mediaPolicyError{cause: diagnosticDestinationRejected}
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !publicMediaIP(ip) {
			return nil, mediaPolicyError{cause: diagnosticDestinationRejected}
		}
	}
	if len(ips) == 0 {
		return nil, mediaPolicyError{cause: diagnosticDestinationRejected}
	}
	return dialSelectedPublicIP(ctx, network, host, port, ips, dial)
}

func mediaDialPortAllowed(port string) bool {
	return mediaDialPortAllowedWithExtras(port, nil)
}

func resolveMediaHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func dialSelectedPublicIP(ctx context.Context, network, host, port string, ips []netip.Addr, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	return dialSelectedIP(ctx, network, host, port, ips, publicMediaIP, dial)
}

func dialSelectedIP(ctx context.Context, network, host, port string, ips []netip.Addr, isPublic func(netip.Addr) bool, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	validated := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if !isPublic(ip) {
			return nil, errors.New("host resolves to a non-public address")
		}
		validated = append(validated, ip)
	}
	if len(validated) == 0 {
		return nil, errors.New("host has no public address")
	}
	var lastErr error
	for _, ip := range validated {
		conn, err := dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

func (s *privateState) allowedHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return false
	}
	configured := false
	for _, allowed := range s.cfg.AllowedHosts {
		allowed = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(allowed), "."))
		if allowed == "" {
			continue
		}
		configured = true
		if host == allowed {
			return true
		}
	}
	return !configured
}
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	if ip.Is6() {
		if !netip.MustParsePrefix("2000::/3").Contains(ip) {
			return false
		}
		for _, raw := range []string{"2001:db8::/32", "2001::/23", "2002::/16", "3fff::/20"} {
			if netip.MustParsePrefix(raw).Contains(ip) {
				return false
			}
		}
		return true
	}
	reserved := []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"}
	for _, raw := range reserved {
		if netip.MustParsePrefix(raw).Contains(ip) {
			return false
		}
	}
	return true
}

func publicMediaIP(ip netip.Addr) bool {
	return ip.IsValid() && !ip.Is4In6() && publicIP(ip)
}

func (s *privateState) identityKey(base, username string) string {
	mac := hmac.New(sha256.New, s.cfg.IdentityKey)
	fmt.Fprintf(mac, "%s\x00%s", base, strings.ToLower(strings.TrimSpace(username)))
	return hex.EncodeToString(mac.Sum(nil))
}
func (s *privateState) fingerprint(base, username string) string {
	u, _ := url.Parse(base)
	host := ""
	if u != nil {
		host = strings.ToLower(u.Hostname())
	}
	mac := hmac.New(sha256.New, s.cfg.IdentityKey)
	fmt.Fprintf(mac, "%s\x00%s", host, strings.ToLower(strings.TrimSpace(username)))
	return hex.EncodeToString(mac.Sum(nil))
}

func configuredProviderPlaylist(raw, username, password string) (string, error) {
	return configuredProviderPlaylistWithPorts(raw, username, password, nil)
}

func configuredProviderPlaylistWithPorts(raw, username, password string, extraPorts []string) (string, error) {
	provider, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || provider == nil || provider.Host == "" || (provider.Scheme != "http" && provider.Scheme != "https") || provider.User != nil || provider.RawQuery != "" || provider.Fragment != "" || (provider.Path != "" && provider.Path != "/") {
		return "", errInvalidSource
	}
	provider.Path = "/get.php"
	provider.RawQuery = url.Values{"username": {username}, "password": {password}}.Encode()
	playlist := provider.String()
	if _, _, _, _, err := parsePlaylistURLWithPorts(playlist, extraPorts); err != nil {
		return "", errInvalidSource
	}
	return playlist, nil
}

func parsePlaylistURL(raw string) (base, username, password, host string, err error) {
	return parsePlaylistURLWithPorts(raw, nil)
}

func parsePlaylistURLWithPorts(raw string, extraPorts []string) (base, username, password, host string, err error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u == nil {
		return "", "", "", "", errInvalidSource
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || u.Path != "/get.php" {
		return "", "", "", "", errInvalidSource
	}
	q := u.Query()
	username, password = q.Get("username"), q.Get("password")
	if username == "" || password == "" || len(username) > 256 || len(password) > 512 {
		return "", "", "", "", errInvalidSource
	}
	if u.RawQuery == "" || len(q["username"]) != 1 || len(q["password"]) != 1 || len(q) < 2 || len(q) > 4 {
		return "", "", "", "", errInvalidSource
	}
	for key, values := range q {
		if (key != "username" && key != "password" && key != "type" && key != "output") || len(values) != 1 {
			return "", "", "", "", errInvalidSource
		}
	}
	host = u.Hostname()
	if host == "" || !providerControlPortAllowed(u.Scheme, u.Port(), extraPorts) {
		return "", "", "", "", errInvalidSource
	}
	if u.Scheme == "https" && u.Port() == "80" || u.Scheme == "http" && u.Port() == "443" {
		return "", "", "", "", errInvalidSource
	}
	if strings.ContainsAny(host, "%") {
		return "", "", "", "", errInvalidSource
	}
	canonicalHost := strings.ToLower(u.Host)
	if u.Port() == "80" && u.Scheme == "http" || u.Port() == "443" && u.Scheme == "https" {
		canonicalHost = strings.ToLower(u.Hostname())
		if strings.Contains(canonicalHost, ":") {
			canonicalHost = "[" + canonicalHost + "]"
		}
	}
	return strings.ToLower(u.Scheme) + "://" + canonicalHost, username, password, strings.ToLower(host), nil
}

var (
	errInvalidSource = errors.New("invalid source")
	errProvider      = errors.New("provider error")
	errTooLarge      = errors.New("provider response too large")
	errCatalog       = errors.New("catalog unavailable")
	errSourceRemoved = errors.New("source no longer available")
)

func accountActive(v map[string]any) bool {
	user, ok := v["user_info"].(map[string]any)
	if !ok {
		return false
	}
	auth := asInt(user["auth"])
	status, _ := user["status"].(string)
	return auth == 1 && strings.EqualFold(status, "Active")
}
func validCatalogType(t string) bool { return t == "live" || t == "movie" || t == "series" }
func numericID(v string) bool {
	if v == "" || len(v) > 32 {
		return false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
func positiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 1_000_000 {
		return fallback
	}
	return n
}
func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}
func parseCategories(raw map[string]any) []category {
	list, _ := raw["_list"].([]map[string]any)
	out := make([]category, 0, len(list))
	for _, row := range list {
		id := toString(row["category_id"])
		name := toString(row["category_name"])
		if numericID(id) && name != "" {
			out = append(out, category{ID: id, Name: name})
		}
	}
	return out
}
func parseItems(raw map[string]any, kind, idField, accountKey string, identity []byte) []CatalogItem {
	list, _ := raw["_list"].([]map[string]any)
	out := make([]CatalogItem, 0, len(list))
	for _, row := range list {
		id := toString(row[idField])
		title := toString(row["name"])
		if !numericID(id) || title == "" {
			continue
		}
		ext := validatedExtension(toString(row["container_extension"]))
		item := CatalogItem{ID: id, Title: title, Kind: kind, ContainerExtension: ext, CategoryID: toString(row["category_id"]), URL: toString(row["direct_source"])}
		if kind == "live" {
			item.URL = ""
		}
		item.ContentKey = stableContentKey(identity, accountKey, kind, id)
		out = append(out, item)
	}
	return out
}
func parseEpisodes(raw map[string]any, accountKey string, identity []byte) []Episode {
	series, _ := raw["episodes"].(map[string]any)
	type pair struct {
		season int
		rows   []any
	}
	groups := []pair{}
	for season, anyRows := range series {
		num, err := strconv.Atoi(season)
		if err != nil {
			continue
		}
		rows, _ := anyRows.([]any)
		groups = append(groups, pair{num, rows})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].season < groups[j].season })
	out := []Episode{}
	for _, g := range groups {
		for i, rawRow := range g.rows {
			row, ok := rawRow.(map[string]any)
			if !ok {
				continue
			}
			id := toString(row["id"])
			title := toString(row["title"])
			if !numericID(id) || title == "" {
				continue
			}
			episode := asInt(row["episode_num"])
			if episode < 1 {
				episode = i + 1
			}
			ext := validatedExtension(toString(row["container_extension"]))
			out = append(out, Episode{ID: id, Title: title, Season: g.season, Episode: episode, ContainerExtension: ext, URL: toString(row["direct_source"]), ContentKey: stableContentKey(identity, accountKey, "episode", id)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Season == out[j].Season {
			return out[i].Episode < out[j].Episode
		}
		return out[i].Season < out[j].Season
	})
	return out
}
func validatedExtension(v string) string {
	v = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), ".")
	switch v {
	case "mp4", "mkv", "avi", "ts", "m3u8":
		return v
	}
	return ""
}
func toString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case json.Number:
		return string(x)
	}
	return ""
}
func stableContentKey(key []byte, account, kind, id string) string {
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s\x00%s\x00%s", account, kind, id)
	return hex.EncodeToString(mac.Sum(nil))
}
func providerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errSourceStore):
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudo cargar el catálogo guardado.")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, 504, "UPSTREAM_TIMEOUT", "La solicitud al proveedor agotó el tiempo de espera.")
	case errors.Is(err, errTooLarge):
		writeError(w, 413, "CATALOG_TOO_LARGE", "El catálogo del proveedor es demasiado grande.")
	default:
		writeError(w, 502, "UPSTREAM_ERROR", "La solicitud al proveedor ha fallado.")
	}
}
func (s *privateState) janitor(ctx context.Context) {
	defer close(s.janitorDone)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	sweep := time.NewTicker(30 * time.Second)
	defer sweep.Stop()
	healthFlush := time.NewTicker(liveHealthFlushInterval)
	defer healthFlush.Stop()
	healthCleanup := time.NewTicker(liveHealthCleanupInterval)
	defer healthCleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.mu.Lock()
			for id, src := range s.sources {
				if now.After(src.ExpiresAt) || !src.AbsoluteExpiresAt.IsZero() && now.After(src.AbsoluteExpiresAt) {
					s.dropPlaybackForSourceLocked(id)
					delete(s.sources, id)
					s.forgetSourceLocked(id)
				}
			}
			for id, p := range s.playbacks {
				if now.After(p.ExpiresAt) {
					s.releasePlaybackLocked(id)
				}
			}
			s.mu.Unlock()
		case <-healthFlush.C:
			s.flushLiveHealth(ctx)
		case <-healthCleanup.C:
			s.cleanupLiveHealth(ctx)
		case <-sweep.C:
			s.sweepStaleCatalogGenerations(ctx)
		}
	}
}

var _ = io.EOF
