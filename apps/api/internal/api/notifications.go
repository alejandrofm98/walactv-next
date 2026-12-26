package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var reminderKeyPattern = regexp.MustCompile(`^[A-Za-z0-9:_-]{1,100}$`)

type reminderRecord struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type notificationView struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	ActionLabel string    `json:"actionLabel"`
	TargetKind  string    `json:"targetKind"`
	TargetKey   string    `json:"targetKey"`
	Read        bool      `json:"read"`
	CreatedAt   time.Time `json:"createdAt"`
}

func validReminderKind(kind string) bool { return kind == "series" || kind == "event" }

func trimmedLimited(value string, max int) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > max || strings.ContainsRune(trimmed, '\x00') {
		return "", false
	}
	return trimmed, true
}

func (a *API) listNotifications(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron cargar los avisos.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT id,type,title,body,action_label,target_kind,target_key,read_at IS NOT NULL,created_at
		FROM user_notifications WHERE user_id=$1 ORDER BY created_at DESC, id DESC LIMIT 100`, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron cargar los avisos.")
		return
	}
	defer rows.Close()
	items := make([]notificationView, 0)
	unread := 0
	for rows.Next() {
		var item notificationView
		if err := rows.Scan(&item.ID, &item.Type, &item.Title, &item.Body, &item.ActionLabel, &item.TargetKind, &item.TargetKey, &item.Read, &item.CreatedAt); err != nil {
			writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron cargar los avisos.")
			return
		}
		if !item.Read {
			unread++
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron cargar los avisos.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": items, "unread": unread})
}

func (a *API) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudo actualizar el aviso.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	tag, err := a.cfg.DB.Exec(ctx, `UPDATE user_notifications SET read_at=COALESCE(read_at,now()) WHERE id=$1 AND user_id=$2`, r.PathValue("id"), requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudo actualizar el aviso.")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el aviso.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) markAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron actualizar los avisos.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	if _, err := a.cfg.DB.Exec(ctx, `UPDATE user_notifications SET read_at=COALESCE(read_at,now()) WHERE user_id=$1 AND read_at IS NULL`, requestSession(r).User.ID); err != nil {
		writeError(w, http.StatusServiceUnavailable, "NOTIFICATIONS_UNAVAILABLE", "No se pudieron actualizar los avisos.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listReminders(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudieron cargar los recordatorios.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT kind,reminder_key,title,detail FROM user_reminders WHERE user_id=$1 ORDER BY created_at DESC LIMIT 500`, requestSession(r).User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudieron cargar los recordatorios.")
		return
	}
	defer rows.Close()
	items := make([]reminderRecord, 0)
	for rows.Next() {
		var item reminderRecord
		if err := rows.Scan(&item.Kind, &item.Key, &item.Title, &item.Detail); err != nil {
			writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudieron cargar los recordatorios.")
			return
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudieron cargar los recordatorios.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": items})
}

func (a *API) putReminder(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo guardar el recordatorio.")
		return
	}
	kind := r.PathValue("kind")
	key := r.PathValue("key")
	if !validReminderKind(kind) || !reminderKeyPattern.MatchString(key) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Recordatorio no válido.")
		return
	}
	var input struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Recordatorio no válido.")
		return
	}
	title, titleOK := trimmedLimited(input.Title, 160)
	detail, detailOK := trimmedLimited(input.Detail, 320)
	if !titleOK || !detailOK {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Recordatorio no válido.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 6*time.Second)
	defer cancel()
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()
	tx, err := a.cfg.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo guardar el recordatorio.")
		return
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `INSERT INTO user_reminders(user_id,kind,reminder_key,title,detail) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT (user_id,kind,reminder_key) DO UPDATE SET title=EXCLUDED.title,detail=EXCLUDED.detail,created_at=now()`,
		sess.User.ID, kind, key, title, detail); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo guardar el recordatorio.")
		return
	}
	notificationID, err := randomToken(18)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo guardar el recordatorio.")
		return
	}
	actionLabel := "Ver evento"
	if kind == "series" {
		actionLabel = "Ver ficha"
	}
	body := title
	if detail != "" {
		body = title + " · " + detail
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_notifications(id,user_id,type,title,body,action_label,target_kind,target_key,dedupe_key)
		VALUES($1,$2,$3,'Recordatorio guardado',$4,$5,$3,$6,$7)
		ON CONFLICT (user_id,dedupe_key) DO UPDATE SET title='Recordatorio guardado',body=EXCLUDED.body,read_at=NULL,created_at=now()`,
		notificationID, sess.User.ID, kind, body, actionLabel, key, "reminder:"+kind+":"+key)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo guardar el recordatorio.")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo guardar el recordatorio.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "key": key, "title": title, "detail": detail})
}

func (a *API) deleteReminder(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo quitar el recordatorio.")
		return
	}
	kind := r.PathValue("kind")
	key := r.PathValue("key")
	if !validReminderKind(kind) || !reminderKeyPattern.MatchString(key) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Recordatorio no válido.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	sess := requestSession(r)
	if _, err := a.cfg.DB.Exec(ctx, `DELETE FROM user_reminders WHERE user_id=$1 AND kind=$2 AND reminder_key=$3`, sess.User.ID, kind, key); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo quitar el recordatorio.")
		return
	}
	if _, err := a.cfg.DB.Exec(ctx, `DELETE FROM user_notifications WHERE user_id=$1 AND dedupe_key=$2`, sess.User.ID, "reminder:"+kind+":"+key); err != nil {
		writeError(w, http.StatusServiceUnavailable, "REMINDERS_UNAVAILABLE", "No se pudo quitar el recordatorio.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
