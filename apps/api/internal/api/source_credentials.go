package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (a *API) updateSourceCredentials(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	sess := requestSession(r)
	sourceID := r.PathValue("id")
	src, ok, err := a.private.sourceFor(r.Context(), sess, sourceID)
	if err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cargar las credenciales guardadas.")
		}
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	if src.isM3U() {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La fuente M3U se sustituye eliminándola y conectando otra lista.")
		return
	}
	var input struct {
		PlaylistURL string `json:"playlistUrl"`
		ServerURL   string `json:"serverUrl"`
		Username    string `json:"username"`
		Password    string `json:"password"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Datos de credenciales no válidos.")
		return
	}
	if input.ServerURL != "" || input.Username != "" || input.Password != "" {
		if input.PlaylistURL != "" || input.Username == "" || input.Password == "" || len(input.Username) > 256 || len(input.Password) > 512 || len(input.ServerURL) > 2048 {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Datos de credenciales no válidos.")
			return
		}
		if strings.TrimSpace(input.ServerURL) != "" {
			input.PlaylistURL, err = configuredProviderPlaylistWithPorts(input.ServerURL, input.Username, input.Password, a.cfg.ProviderPorts)
			if err != nil {
				writeError(w, http.StatusBadRequest, "INVALID_SOURCE", "El servidor indicado no es válido.")
				return
			}
		} else if input.ServerURL != "" {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Datos de credenciales no válidos.")
			return
		} else {
			input.PlaylistURL, err = configuredProviderPlaylistWithPorts(a.cfg.ProviderURL, input.Username, input.Password, a.cfg.ProviderPorts)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "El proveedor IPTV no está configurado.")
				return
			}
		}
	}
	base, username, password, host, err := parsePlaylistURLWithPorts(input.PlaylistURL, a.cfg.ProviderPorts)
	if err != nil || !a.private.allowedHost(host) {
		writeError(w, http.StatusBadRequest, "INVALID_SOURCE", "La fuente indicada no está permitida.")
		return
	}
	if base != src.Base || username != src.Username {
		writeError(w, http.StatusConflict, "SOURCE_ACCOUNT_CHANGED", "La cuenta es distinta. Para evitar mezclar catálogos, sustitúyela de forma explícita.")
		return
	}
	validateCtx, validateCancel := requestContext(r, 16*time.Second)
	info, err := a.private.providerCall(validateCtx, base, username, password, "", nil)
	validateCancel()
	if err != nil || !accountActive(info) {
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, "UPSTREAM_TIMEOUT", "No se pudo validar la nueva contraseña a tiempo. La fuente guardada no se modificó.")
		} else {
			writeError(w, http.StatusBadGateway, "SOURCE_REJECTED", "El proveedor no aceptó las nuevas credenciales. La fuente guardada no se modificó.")
		}
		return
	}
	userInfo, _ := info["user_info"].(map[string]any)
	maxConn := asInt(userInfo["max_connections"])
	if maxConn < 1 || maxConn > 64 {
		maxConn = 1
	}

	// Serialize with source replacement, deletion, and logout before cancelling
	// old provider work. The catalog generation is not touched by this endpoint.
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	ctx, cancel := requestContext(r, 30*time.Second)
	defer cancel()
	if err := a.private.checkSourceSession(ctx, sess); err != nil {
		if errors.Is(err, errSourceSessionRevoked) {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		} else {
			writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		}
		return
	}
	a.private.mu.Lock()
	current := a.private.sources[sourceID]
	a.private.mu.Unlock()
	if current == nil || current.UserID != sess.User.ID || time.Now().After(current.ExpiresAt) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	if current != src {
		writeError(w, http.StatusConflict, "SOURCE_CHANGED_RETRY", "La fuente cambió durante la validación. Vuelve a intentarlo.")
		return
	}
	releaseCatalog, err := a.private.reserveCatalogSyncForCredentialChange(ctx, sourceID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_SYNC_BUSY", "No se pudo detener una sincronización anterior. La fuente guardada no se modificó.")
		return
	}
	defer releaseCatalog()
	if err := a.cancelAutomaticSourceAndWait(ctx, sourceID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_WORK_BUSY", "No se pudo detener el trabajo anterior. La fuente guardada no se modificó.")
		return
	}
	a.cancelIdentitySource(sourceID)
	a.private.mu.Lock()
	if a.private.sources[sourceID] != src {
		a.private.mu.Unlock()
		writeError(w, http.StatusConflict, "SOURCE_CHANGED_RETRY", "La fuente cambió durante la validación. Vuelve a intentarlo.")
		return
	}
	a.private.blockSourceWorkContextLocked(sourceID)
	old := *src
	a.private.mu.Unlock()
	restoreSource := func() {
		a.private.mu.Lock()
		if a.private.sources[sourceID] == src {
			restored := old
			restored.workContext = a.private.rotateSourceWorkContextLocked(sourceID)
			a.private.sources[sourceID] = &restored
		}
		a.private.mu.Unlock()
	}
	committed := false
	defer func() {
		if !committed {
			restoreSource()
		}
	}()

	ciphertext, err := encryptSourceSecret(a.cfg.EncryptionKey, sess.User.ID, sourceID, sourceSecret{
		OriginalURL: strings.TrimSpace(input.PlaylistURL), Base: base, Username: username, Password: password,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron cifrar las nuevas credenciales.")
		return
	}
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var lockedUser string
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, sess.User.ID).Scan(&lockedUser); err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	var activeSession string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM sessions WHERE token_hash=$1 AND user_id=$2 AND idle_expires_at>now() AND absolute_expires_at>now() FOR SHARE`, hashToken(sess.Token), sess.User.ID).Scan(&activeSession); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Se requiere iniciar sesión.")
		return
	} else if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	var storedAccount, storedFingerprint string
	var storedCiphertext []byte
	err = tx.QueryRow(ctx, `SELECT account_key,fingerprint,secret_ciphertext FROM sources WHERE id=$1 AND user_id=$2 FOR UPDATE`, sourceID, sess.User.ID).
		Scan(&storedAccount, &storedFingerprint, &storedCiphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la fuente.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	storedSecret, err := decryptSourceSecret(a.cfg.EncryptionKey, sess.User.ID, sourceID, storedCiphertext)
	if err != nil || storedSecret.Base != src.Base || storedSecret.Username != src.Username || storedAccount != src.AccountKey || storedFingerprint != src.Fingerprint {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron verificar las credenciales guardadas.")
		return
	}
	tag, err := tx.Exec(ctx, `UPDATE sources SET max_connections=$3,secret_ciphertext=$4,updated_at=now()
		WHERE id=$1 AND user_id=$2 AND account_key=$5 AND fingerprint=$6`, sourceID, sess.User.ID, maxConn, ciphertext, storedAccount, storedFingerprint)
	if err != nil || tag.RowsAffected() != 1 {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "SOURCE_STORE_UNAVAILABLE", "No se pudieron actualizar las credenciales.")
		return
	}
	committed = true
	now := time.Now().UTC()
	updated := old
	updated.PlaylistURL, updated.Base, updated.Username, updated.Password = strings.TrimSpace(input.PlaylistURL), base, username, password
	updated.MaxConnections, updated.VerifiedAt, updated.Saved = maxConn, now, true
	a.private.mu.Lock()
	a.private.dropPlaybackForSourceLocked(sourceID)
	a.private.forgetSourceLocked(sourceID)
	updated.workContext = a.private.sourceWorkContextLocked(sourceID)
	a.private.sources[sourceID] = &updated
	view := updated.view()
	a.private.mu.Unlock()
	a.discovery.invalidateSource(sourceID)
	a.versions.invalidateSource(sourceID)
	releaseCatalog()
	a.private.startCatalogSync(&updated)
	writeJSON(w, http.StatusOK, view)
}

func (s *privateState) reserveCatalogSyncForCredentialChange(ctx context.Context, sourceID string) (func(), error) {
	reservation := &catalogSyncJob{cancel: func() {}}
	s.mu.Lock()
	if s.shuttingDown {
		s.mu.Unlock()
		return nil, context.Canceled
	}
	previous := s.catalogSync[sourceID]
	s.catalogSync[sourceID] = reservation
	if previous != nil {
		previous.cancel()
	}
	s.mu.Unlock()
	if previous != nil && previous.done != nil {
		select {
		case <-previous.done:
		case <-ctx.Done():
			s.mu.Lock()
			if s.catalogSync[sourceID] == reservation {
				delete(s.catalogSync, sourceID)
			}
			s.mu.Unlock()
			return nil, ctx.Err()
		}
	}
	released := false
	return func() {
		s.mu.Lock()
		if !released && s.catalogSync[sourceID] == reservation {
			delete(s.catalogSync, sourceID)
		}
		released = true
		s.mu.Unlock()
	}, nil
}

func (a *API) cancelIdentitySource(sourceID string) {
	a.identityMu.Lock()
	defer a.identityMu.Unlock()
	for key, worker := range a.identityCancel {
		if strings.HasPrefix(key, sourceID+"/") || strings.HasPrefix(key, "episode/"+sourceID+"/") {
			worker.cancel()
			delete(a.identityCancel, key)
		}
	}
	for key := range a.identitySessions {
		if strings.HasPrefix(key, sourceID+"/") || strings.HasPrefix(key, "episode/"+sourceID+"/") {
			delete(a.identitySessions, key)
		}
	}
}
