package api

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type adminUserSummary struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	CreatedAt string `json:"createdAt"`
}

func (a *API) listAdminUsers(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	if sess.User.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Se requiere acceso de administrador")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT id,username,created_at FROM users ORDER BY username,id`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las cuentas")
		return
	}
	defer rows.Close()
	users := make([]adminUserSummary, 0)
	for rows.Next() {
		var item adminUserSummary
		var createdAt time.Time
		if err := rows.Scan(&item.ID, &item.Username, &createdAt); err != nil {
			writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las cuentas")
			return
		}
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		users = append(users, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron cargar las cuentas")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (a *API) resetAdminUserPassword(w http.ResponseWriter, r *http.Request) {
	sess := requestSession(r)
	if sess.User.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Se requiere acceso de administrador")
		return
	}
	targetID := strings.TrimSpace(r.PathValue("userId"))
	var input struct {
		Password        string `json:"password"`
		PasswordConfirm string `json:"passwordConfirm"`
	}
	if targetID == "" || decodeJSON(w, r, &input) != nil || !validAdminPassword(input.Password) || input.Password != input.PasswordConfirm {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "La contraseña debe tener entre 12 y 72 bytes y coincidir con la confirmación.")
		return
	}
	// Check the target account before the expensive bcrypt hash so unknown
	// ids fail fast and cannot be used to burn CPU.
	checkCtx, checkCancel := requestContext(r, 5*time.Second)
	var targetExists bool
	err := a.cfg.DB.QueryRow(checkCtx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, targetID).Scan(&targetExists)
	checkCancel()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo comprobar la cuenta")
		return
	}
	if !targetExists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Cuenta no encontrada")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo actualizar la contraseña")
		return
	}
	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo actualizar la contraseña")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, targetID, string(passwordHash))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo actualizar la contraseña")
		return
	}
	if tag.RowsAffected() != 1 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Cuenta no encontrada")
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, targetID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudieron revocar las sesiones de la cuenta")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "No se pudo actualizar la contraseña")
		return
	}
	a.revokeUserRuntimeState(targetID)
	w.WriteHeader(http.StatusNoContent)
}

func validAdminPassword(value string) bool {
	return utf8.ValidString(value) && len([]byte(value)) >= 12 && len([]byte(value)) <= 72
}

// Password resets invalidate all browser sessions and any in-memory work that
// was authorized by them, while keeping the encrypted source and its catalog.
func (a *API) revokeUserRuntimeState(userID string) {
	a.private.storeMu.Lock()
	defer a.private.storeMu.Unlock()
	a.private.guide.purgeUser(userID)
	a.private.mu.Lock()
	a.private.generation[userID]++
	for id, src := range a.private.sources {
		if src.UserID != userID {
			continue
		}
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
	a.private.mu.Unlock()
	a.discovery.invalidateUser(userID)
	a.versions.invalidateUser(userID)
}
