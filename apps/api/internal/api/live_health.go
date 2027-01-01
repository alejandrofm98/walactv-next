package api

import (
	"context"
	"sort"
	"sync"
	"time"
)

const (
	liveHealthFailureCoalesce    = 15 * time.Second
	liveHealthFailureThreshold   = 2
	liveHealthHiddenDuration     = 6 * time.Hour
	liveHealthOutageWindow       = 2 * time.Minute
	liveHealthOutageDistinct     = 8
	liveHealthRetention          = 30 * 24 * time.Hour
	liveHealthMaxEntries         = 50000
	liveHealthFlushInterval      = 2 * time.Second
	liveHealthFlushBatch         = 100
	liveHealthMaxFlushBatches    = 4
	liveHealthLoadTimeout        = 2 * time.Second
	liveHealthMaxLoadedPerSource = 5000
	liveHealthCleanupInterval    = time.Hour
)

type liveHealthEntry struct {
	SourceID            string
	ChannelID           string
	ConsecutiveFailures int
	LastFailureAt       time.Time
	LastSuccessAt       time.Time
	LastCause           string
	HiddenUntil         time.Time
	UpdatedAt           time.Time
	Dirty               bool
}

type liveHealthRow struct {
	ChannelID           string
	ConsecutiveFailures int
	LastFailureAt       time.Time
	LastSuccessAt       time.Time
	LastCause           string
	HiddenUntil         time.Time
}

type liveHealthTracker struct {
	mu      sync.Mutex
	entries map[string]*liveHealthEntry
	now     func() time.Time
}

func newLiveHealthTracker() *liveHealthTracker {
	return &liveHealthTracker{entries: map[string]*liveHealthEntry{}, now: time.Now}
}

func (h *liveHealthTracker) currentTime() time.Time {
	if h != nil && h.now != nil {
		return h.now()
	}
	return time.Now()
}

func liveHealthKey(sourceID, channelID string) string {
	return sourceID + "\x00" + channelID
}

func (h *liveHealthTracker) recordSuccess(sourceID, channelID string) {
	if h == nil || sourceID == "" || channelID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.currentTime()
	entry := h.entries[liveHealthKey(sourceID, channelID)]
	if entry == nil {
		return
	}
	wasTroubled := entry.ConsecutiveFailures > 0 || entry.HiddenUntil.After(now) || entry.LastCause != ""
	entry.ConsecutiveFailures = 0
	entry.HiddenUntil = time.Time{}
	entry.LastCause = ""
	entry.LastSuccessAt = now
	if wasTroubled {
		entry.UpdatedAt = now
		entry.Dirty = true
	}
}

func (h *liveHealthTracker) recordFailure(sourceID, channelID, cause string) {
	if h == nil || sourceID == "" || channelID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.currentTime()
	key := liveHealthKey(sourceID, channelID)
	entry := h.entries[key]
	if entry == nil {
		h.pruneLocked(now)
		entry = &liveHealthEntry{SourceID: sourceID, ChannelID: channelID}
		h.entries[key] = entry
	}
	wasHidden := entry.HiddenUntil.After(now)
	counted := false
	if entry.LastFailureAt.IsZero() || now.Sub(entry.LastFailureAt) >= liveHealthFailureCoalesce {
		entry.ConsecutiveFailures++
		entry.LastFailureAt = now
		counted = true
	}
	if cause != "" {
		entry.LastCause = cause
	}
	if entry.ConsecutiveFailures >= liveHealthFailureThreshold && !entry.HiddenUntil.After(now) &&
		h.recentFailureChannelsLocked(sourceID, now) < liveHealthOutageDistinct {
		entry.HiddenUntil = now.Add(liveHealthHiddenDuration)
	}
	nowHidden := entry.HiddenUntil.After(now)
	if counted || wasHidden != nowHidden {
		entry.UpdatedAt = now
		entry.Dirty = true
	}
}

func (h *liveHealthTracker) recentFailureChannelsLocked(sourceID string, now time.Time) int {
	count := 0
	for _, entry := range h.entries {
		if entry.SourceID != sourceID || entry.ConsecutiveFailures == 0 || entry.LastFailureAt.IsZero() {
			continue
		}
		if now.Sub(entry.LastFailureAt) <= liveHealthOutageWindow {
			count++
		}
	}
	return count
}

func (h *liveHealthTracker) pruneLocked(now time.Time) {
	if len(h.entries) < liveHealthMaxEntries {
		return
	}
	for key, entry := range h.entries {
		if !entry.Dirty && !entry.HiddenUntil.After(now) && (entry.LastFailureAt.IsZero() || now.Sub(entry.LastFailureAt) > liveHealthRetention) {
			delete(h.entries, key)
		}
	}
}

func (h *liveHealthTracker) hiddenSet(sourceID string) map[string]struct{} {
	if h == nil || sourceID == "" {
		return map[string]struct{}{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.currentTime()
	out := map[string]struct{}{}
	for _, entry := range h.entries {
		if entry.SourceID == sourceID && entry.HiddenUntil.After(now) {
			out[entry.ChannelID] = struct{}{}
		}
	}
	return out
}

func (h *liveHealthTracker) hydrate(sourceID string, rows []liveHealthRow) {
	if h == nil || sourceID == "" || len(rows) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, row := range rows {
		if row.ChannelID == "" {
			continue
		}
		key := liveHealthKey(sourceID, row.ChannelID)
		if _, exists := h.entries[key]; exists {
			continue
		}
		h.entries[key] = &liveHealthEntry{
			SourceID: sourceID, ChannelID: row.ChannelID,
			ConsecutiveFailures: row.ConsecutiveFailures,
			LastFailureAt:       row.LastFailureAt,
			LastSuccessAt:       row.LastSuccessAt,
			LastCause:           row.LastCause,
			HiddenUntil:         row.HiddenUntil,
			UpdatedAt:           row.LastFailureAt,
		}
	}
}

func (h *liveHealthTracker) forgetSource(sourceID string) {
	if h == nil || sourceID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, entry := range h.entries {
		if entry.SourceID == sourceID {
			delete(h.entries, key)
		}
	}
}

func (h *liveHealthTracker) pending(limit int) []liveHealthEntry {
	if h == nil || limit <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]liveHealthEntry, 0, limit)
	for _, entry := range h.entries {
		if !entry.Dirty {
			continue
		}
		out = append(out, *entry)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (h *liveHealthTracker) markPersisted(entries []liveHealthEntry) {
	if h == nil || len(entries) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, persisted := range entries {
		entry := h.entries[liveHealthKey(persisted.SourceID, persisted.ChannelID)]
		if entry != nil && entry.Dirty && entry.UpdatedAt.Equal(persisted.UpdatedAt) {
			entry.Dirty = false
		}
	}
}

func nullableHealthTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

// hydrateLiveHealth loads persisted failure/quarantine state for one source so a
// restart still blocks hidden channels and a later success can clear them.
func (s *privateState) hydrateLiveHealth(ctx context.Context, sourceID string) {
	if s == nil || s.cfg.DB == nil || s.liveHealth == nil || sourceID == "" {
		return
	}
	s.liveHealthHydrateMu.Lock()
	if s.liveHealthHydrated == nil {
		s.liveHealthHydrated = map[string]time.Time{}
	}
	if loadedAt := s.liveHealthHydrated[sourceID]; time.Since(loadedAt) < liveHealthLoadTimeout*15 {
		s.liveHealthHydrateMu.Unlock()
		return
	}
	s.liveHealthHydrated[sourceID] = time.Now()
	s.liveHealthHydrateMu.Unlock()
	loadCtx, cancel := context.WithTimeout(ctx, liveHealthLoadTimeout)
	defer cancel()
	rows, err := s.cfg.DB.Query(loadCtx, `SELECT channel_id,consecutive_failures,last_failure_at,last_success_at,last_cause,hidden_until
		FROM source_live_channel_health
		WHERE source_id=$1 AND (consecutive_failures > 0 OR hidden_until > now())
		ORDER BY updated_at DESC LIMIT $2`, sourceID, liveHealthMaxLoadedPerSource)
	if err != nil {
		return
	}
	defer rows.Close()
	loaded := make([]liveHealthRow, 0, 32)
	for rows.Next() {
		var row liveHealthRow
		var lastFailure, lastSuccess, hidden *time.Time
		if rows.Scan(&row.ChannelID, &row.ConsecutiveFailures, &lastFailure, &lastSuccess, &row.LastCause, &hidden) != nil {
			continue
		}
		if lastFailure != nil {
			row.LastFailureAt = *lastFailure
		}
		if lastSuccess != nil {
			row.LastSuccessAt = *lastSuccess
		}
		if hidden != nil {
			row.HiddenUntil = *hidden
		}
		loaded = append(loaded, row)
	}
	if rows.Err() == nil {
		s.liveHealth.hydrate(sourceID, loaded)
	}
}

func (s *privateState) flushLiveHealth(ctx context.Context) {
	if s == nil || s.cfg.DB == nil || s.liveHealth == nil {
		return
	}
	flushCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for batch := 0; batch < liveHealthMaxFlushBatches; batch++ {
		entries := s.liveHealth.pending(liveHealthFlushBatch)
		if len(entries) == 0 {
			return
		}
		tx, err := s.cfg.DB.Begin(flushCtx)
		if err != nil {
			return
		}
		ok := true
		for _, entry := range entries {
			_, err = tx.Exec(flushCtx, `INSERT INTO source_live_channel_health(
				source_id,channel_id,consecutive_failures,last_failure_at,last_success_at,last_cause,hidden_until,updated_at)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8)
				ON CONFLICT (source_id,channel_id) DO UPDATE SET
					consecutive_failures=EXCLUDED.consecutive_failures,
					last_failure_at=EXCLUDED.last_failure_at,
					last_success_at=EXCLUDED.last_success_at,
					last_cause=EXCLUDED.last_cause,
					hidden_until=EXCLUDED.hidden_until,
					updated_at=EXCLUDED.updated_at`,
				entry.SourceID, entry.ChannelID, entry.ConsecutiveFailures,
				nullableHealthTime(entry.LastFailureAt), nullableHealthTime(entry.LastSuccessAt),
				entry.LastCause, nullableHealthTime(entry.HiddenUntil), entry.UpdatedAt.UTC())
			if err != nil {
				ok = false
				break
			}
		}
		if !ok {
			_ = tx.Rollback(context.Background())
			return
		}
		if err := tx.Commit(flushCtx); err != nil {
			return
		}
		s.liveHealth.markPersisted(entries)
		if len(entries) < liveHealthFlushBatch {
			return
		}
	}
}

func (s *privateState) cleanupLiveHealth(ctx context.Context) {
	if s == nil || s.cfg.DB == nil || s.liveHealth == nil {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _ = s.cfg.DB.Exec(cleanupCtx, `DELETE FROM source_live_channel_health
		WHERE updated_at < now() - interval '30 days'
		  AND (hidden_until IS NULL OR hidden_until < now())`)
	now := s.liveHealth.currentTime()
	s.liveHealth.mu.Lock()
	for key, entry := range s.liveHealth.entries {
		if !entry.Dirty && !entry.HiddenUntil.After(now) && (entry.LastFailureAt.IsZero() || now.Sub(entry.LastFailureAt) > liveHealthRetention) {
			delete(s.liveHealth.entries, key)
		}
	}
	s.liveHealth.mu.Unlock()
}

// hiddenLiveChannels merges memory state with persisted quarantine IDs. Query
// errors fail open so a partially initialized fixture never breaks the catalog.
func (a *API) hiddenLiveChannels(ctx context.Context, sourceID string) map[string]struct{} {
	out := map[string]struct{}{}
	if sourceID == "" {
		return out
	}
	if a.private != nil && a.private.liveHealth != nil {
		for id := range a.private.liveHealth.hiddenSet(sourceID) {
			out[id] = struct{}{}
		}
	}
	if a.cfg.DB == nil {
		return out
	}
	loadCtx, cancel := context.WithTimeout(ctx, liveHealthLoadTimeout)
	defer cancel()
	rows, err := a.cfg.DB.Query(loadCtx, `SELECT channel_id FROM source_live_channel_health
		WHERE source_id=$1 AND hidden_until > now() LIMIT $2`, sourceID, liveHealthMaxLoadedPerSource)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			out[id] = struct{}{}
		}
	}
	return out
}

func sortedStringSet(set map[string]struct{}) []string {
	if len(set) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func markDegradedLiveItem(item *CatalogItem, hidden map[string]struct{}) {
	if item == nil || len(hidden) == 0 {
		return
	}
	if _, ok := hidden[item.ID]; ok {
		item.Health = "degraded"
	}
}

func applyLiveItemHealth(items []CatalogItem, hidden map[string]struct{}, includeHidden bool) []CatalogItem {
	if len(items) == 0 || len(hidden) == 0 {
		return items
	}
	if includeHidden {
		for i := range items {
			if len(items[i].Variants) > 0 {
				items[i].Variants = append([]CatalogItem(nil), items[i].Variants...)
			}
			markDegradedLiveItem(&items[i], hidden)
			for j := range items[i].Variants {
				markDegradedLiveItem(&items[i].Variants[j], hidden)
			}
		}
		return items
	}
	filtered := items[:0]
	for _, item := range items {
		if _, hiddenItem := hidden[item.ID]; hiddenItem {
			continue
		}
		if len(item.Variants) > 0 {
			variants := item.Variants[:0]
			for _, variant := range item.Variants {
				if _, hiddenVariant := hidden[variant.ID]; !hiddenVariant {
					variants = append(variants, variant)
				}
			}
			item.Variants = variants
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func (a *API) recordLiveMediaSuccess(p *playback) {
	if a == nil || p == nil || p.Kind != "live" || p.ItemID == "" || a.private == nil || a.private.liveHealth == nil {
		return
	}
	a.private.liveHealth.recordSuccess(p.SourceID, p.ItemID)
}

func (a *API) recordLiveMediaFailure(p *playback, cause string) {
	if a == nil || p == nil || p.Kind != "live" || p.ItemID == "" || a.private == nil || a.private.liveHealth == nil {
		return
	}
	a.private.liveHealth.recordFailure(p.SourceID, p.ItemID, cause)
}
