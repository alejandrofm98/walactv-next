package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxUserListsPerAccount = 50
	maxListItemsPerList    = 200
	maxListTitleRunes      = 80
	maxListNoteRunes       = 160
)

type userList struct {
	ID        string
	UserID    string
	Title     string
	Note      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type userListItem struct {
	ID         string
	ListID     string
	ContentKey string
	Kind       string
	Title      string
	AddedAt    time.Time
}

func validListKind(kind string) bool {
	return kind == "live" || kind == "movie" || kind == "series" || kind == "episode"
}

func normalizedListText(value string, maxRunes int) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > maxRunes || strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", false
	}
	return trimmed, true
}

func normalizedListNote(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > maxListNoteRunes || strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", false
	}
	return trimmed, true
}

// resolveListItems matches the same exact-destination rules as favorites:
// private references are resolved only against the active published catalog.
func (a *API) resolveListItems(ctx context.Context, userID string, items []userListItem) ([]map[string]any, error) {
	if len(items) == 0 {
		return []map[string]any{}, nil
	}
	episodeKeys := make([]string, 0)
	otherLookups := make([]favoriteLookup, 0)
	episodeSet := make(map[string]struct{})
	for _, item := range items {
		if item.Kind == "episode" {
			if _, seen := episodeSet[item.ContentKey]; !seen {
				episodeSet[item.ContentKey] = struct{}{}
				episodeKeys = append(episodeKeys, item.ContentKey)
			}
		} else {
			otherLookups = append(otherLookups, favoriteLookup{contentKey: item.ContentKey, kind: item.Kind})
		}
	}
	episodeDestinations, err := a.resolveEpisodeDestinations(ctx, userID, episodeKeys)
	if err != nil {
		return nil, err
	}
	entryDestinations, err := a.resolveEntryDestinations(ctx, userID, otherLookups)
	if err != nil {
		return nil, err
	}
	artRefs := make([]mediaArtworkRef, 0, len(items))
	itemRefs := make([]mediaArtworkRef, len(items))
	for index, item := range items {
		var destination map[string]any
		var found bool
		if item.Kind == "episode" {
			destination, found = episodeDestinations[item.ContentKey]
		} else {
			destination, found = entryDestinations[item.Kind+"\x00"+item.ContentKey]
		}
		if found {
			if ref, ok := artworkRefForDestination(item.Kind, destination); ok {
				itemRefs[index] = ref
				artRefs = append(artRefs, ref)
			}
		}
	}
	artwork := a.lookupMediaArtwork(ctx, userID, artRefs)
	result := make([]map[string]any, 0, len(items))
	for index, item := range items {
		out := map[string]any{"id": item.ID, "contentKey": item.ContentKey, "kind": item.Kind, "title": item.Title, "addedAt": item.AddedAt}
		var destination map[string]any
		var found bool
		if item.Kind == "episode" {
			destination, found = episodeDestinations[item.ContentKey]
		} else {
			destination, found = entryDestinations[item.Kind+"\x00"+item.ContentKey]
		}
		if found {
			for field, value := range destination {
				out[field] = value
			}
		}
		if ref := itemRefs[index]; ref.sourceID != "" {
			if art, exists := artwork[mediaArtworkKey(ref.sourceID, ref.kind, ref.itemID)]; exists {
				applyArtworkFields(out, art)
			}
		}
		result = append(result, out)
	}
	return result, nil
}

func (a *API) listUserLists(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 8*time.Second)
	defer cancel()
	rows, err := a.cfg.DB.Query(ctx, `SELECT id,user_id,title,note,created_at,updated_at FROM user_lists WHERE user_id=$1 ORDER BY created_at DESC, id`, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
		return
	}
	lists := make([]userList, 0)
	listIndex := map[string]int{}
	for rows.Next() {
		var list userList
		if err := rows.Scan(&list.ID, &list.UserID, &list.Title, &list.Note, &list.CreatedAt, &list.UpdatedAt); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
			return
		}
		listIndex[list.ID] = len(lists)
		lists = append(lists, list)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
		return
	}
	rows.Close()
	if len(lists) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"lists": []map[string]any{}})
		return
	}
	itemRows, err := a.cfg.DB.Query(ctx, `SELECT i.id,i.list_id,i.content_key,i.kind,i.title,i.added_at
		FROM user_list_items i JOIN user_lists l ON l.id=i.list_id
		WHERE l.user_id=$1 ORDER BY i.added_at DESC, i.id`, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
		return
	}
	items := make([]userListItem, 0)
	for itemRows.Next() {
		var item userListItem
		if err := itemRows.Scan(&item.ID, &item.ListID, &item.ContentKey, &item.Kind, &item.Title, &item.AddedAt); err != nil {
			itemRows.Close()
			writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
			return
		}
		items = append(items, item)
	}
	if err := itemRows.Err(); err != nil {
		itemRows.Close()
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron cargar las listas.")
		return
	}
	itemRows.Close()
	resolved, err := a.resolveListItems(ctx, sess.User.ID, items)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudieron resolver los títulos de las listas.")
		return
	}
	itemList := make(map[string]string, len(items))
	for _, item := range items {
		itemList[item.ID] = item.ListID
	}
	byList := make(map[string][]map[string]any, len(lists))
	for _, item := range resolved {
		id, _ := item["id"].(string)
		if listID := itemList[id]; listID != "" {
			byList[listID] = append(byList[listID], item)
		}
	}
	out := make([]map[string]any, 0, len(lists))
	for _, list := range lists {
		listItems := byList[list.ID]
		if listItems == nil {
			listItems = []map[string]any{}
		}
		out = append(out, map[string]any{
			"id": list.ID, "title": list.Title, "note": list.Note,
			"createdAt": list.CreatedAt, "updatedAt": list.UpdatedAt, "items": listItems,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"lists": out})
}

func (a *API) createUserList(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar la lista.")
		return
	}
	var input struct {
		Title string `json:"title"`
		Note  string `json:"note"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_LIST", "La lista no es válida.")
		return
	}
	title, titleOK := normalizedListText(input.Title, maxListTitleRunes)
	note, noteOK := normalizedListNote(input.Note)
	if !titleOK || !noteOK {
		writeError(w, http.StatusBadRequest, "INVALID_LIST", "Revisa el nombre y la nota de la lista.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()
	var count int
	if err := a.cfg.DB.QueryRow(ctx, `SELECT count(*) FROM user_lists WHERE user_id=$1`, sess.User.ID).Scan(&count); err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar la lista.")
		return
	}
	if count >= maxUserListsPerAccount {
		writeError(w, http.StatusConflict, "LIST_LIMIT", "Has alcanzado el máximo de listas de esta cuenta.")
		return
	}
	id, err := randomToken(18)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo guardar la lista.")
		return
	}
	var created userList
	err = a.cfg.DB.QueryRow(ctx, `INSERT INTO user_lists(id,user_id,title,note) VALUES($1,$2,$3,$4)
		RETURNING id,user_id,title,note,created_at,updated_at`, id, sess.User.ID, title, note).Scan(
		&created.ID, &created.UserID, &created.Title, &created.Note, &created.CreatedAt, &created.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar la lista.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": created.ID, "title": created.Title, "note": created.Note, "createdAt": created.CreatedAt, "updatedAt": created.UpdatedAt, "items": []map[string]any{}})
}

func (a *API) updateUserList(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar la lista.")
		return
	}
	sess := requestSession(r)
	listID := r.PathValue("id")
	var input struct {
		Title string `json:"title"`
		Note  string `json:"note"`
	}
	if decodeJSON(w, r, &input) != nil {
		writeError(w, http.StatusBadRequest, "INVALID_LIST", "La lista no es válida.")
		return
	}
	title, titleOK := normalizedListText(input.Title, maxListTitleRunes)
	note, noteOK := normalizedListNote(input.Note)
	if !titleOK || !noteOK {
		writeError(w, http.StatusBadRequest, "INVALID_LIST", "Revisa el nombre y la nota de la lista.")
		return
	}
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	var updated userList
	err := a.cfg.DB.QueryRow(ctx, `UPDATE user_lists SET title=$3,note=$4,updated_at=now() WHERE id=$1 AND user_id=$2
		RETURNING id,user_id,title,note,created_at,updated_at`, listID, sess.User.ID, title, note).Scan(
		&updated.ID, &updated.UserID, &updated.Title, &updated.Note, &updated.CreatedAt, &updated.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la lista.")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar la lista.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": updated.ID, "title": updated.Title, "note": updated.Note, "createdAt": updated.CreatedAt, "updatedAt": updated.UpdatedAt})
}

func (a *API) deleteUserList(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo eliminar la lista.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	tag, err := a.cfg.DB.Exec(ctx, `DELETE FROM user_lists WHERE id=$1 AND user_id=$2`, r.PathValue("id"), sess.User.ID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo eliminar la lista.")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la lista.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) addUserListItem(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar el título.")
		return
	}
	sess := requestSession(r)
	listID := r.PathValue("id")
	var input struct {
		ContentKey string `json:"contentKey"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
	}
	if decodeJSON(w, r, &input) != nil || len(input.ContentKey) != 64 || !validLibraryContentKey(input.ContentKey) || strings.TrimSpace(input.Title) == "" || len(input.Title) > 500 || !validListKind(input.Kind) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "Título de lista no válido.")
		return
	}
	ctx, cancel := requestContext(r, 6*time.Second)
	defer cancel()
	var title string
	if ownedTitle, ok := a.private.knownContent(sess.User.ID, input.ContentKey, input.Kind); ok {
		title = ownedTitle
	} else {
		var ok bool
		var err error
		title, ok, err = a.favoriteContentTitle(ctx, sess.User.ID, input.ContentKey, input.Kind)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo comprobar el elemento del catálogo.")
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el elemento del catálogo.")
			return
		}
	}
	if title != "" {
		input.Title = title
	}
	lock := a.traktUserLock(sess.User.ID)
	lock.Lock()
	defer lock.Unlock()
	var listExists bool
	if err := a.cfg.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_lists WHERE id=$1 AND user_id=$2)`, listID, sess.User.ID).Scan(&listExists); err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar el título.")
		return
	}
	if !listExists {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró la lista.")
		return
	}
	var existingID string
	err := a.cfg.DB.QueryRow(ctx, `SELECT id FROM user_list_items WHERE list_id=$1 AND content_key=$2`, listID, input.ContentKey).Scan(&existingID)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": existingID, "contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar el título.")
		return
	}
	var count int
	if err := a.cfg.DB.QueryRow(ctx, `SELECT count(*) FROM user_list_items WHERE list_id=$1`, listID).Scan(&count); err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar el título.")
		return
	}
	if count >= maxListItemsPerList {
		writeError(w, http.StatusConflict, "LIST_ITEM_LIMIT", "Esta lista ha alcanzado el máximo de títulos.")
		return
	}
	id, err := randomToken(18)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "No se pudo guardar el título.")
		return
	}
	if _, err := a.cfg.DB.Exec(ctx, `INSERT INTO user_list_items(id,list_id,content_key,kind,title) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT (list_id,content_key) DO NOTHING`, id, listID, input.ContentKey, input.Kind, input.Title); err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo guardar el título.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "contentKey": input.ContentKey, "title": input.Title, "kind": input.Kind})
}

func (a *API) deleteUserListItem(w http.ResponseWriter, r *http.Request) {
	if a.cfg.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo quitar el título.")
		return
	}
	sess := requestSession(r)
	ctx, cancel := requestContext(r, 5*time.Second)
	defer cancel()
	tag, err := a.cfg.DB.Exec(ctx, `DELETE FROM user_list_items i USING user_lists l
		WHERE i.list_id=l.id AND l.user_id=$1 AND l.id=$2 AND i.id=$3`, sess.User.ID, r.PathValue("id"), r.PathValue("itemId"))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LIST_STORE_UNAVAILABLE", "No se pudo quitar el título.")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "No se encontró el título en la lista.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
