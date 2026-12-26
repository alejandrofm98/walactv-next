package api

import (
	"context"
	"time"
)

// backfillEpisodeContentKeys fills the stable content key for episode
// resolution rows created before the column existed. It runs in bounded keyset
// batches so progress reads can stop scanning unkeyed rows once migration 027
// has been applied.
func (a *API) backfillEpisodeContentKeys(ctx context.Context) {
	if a.cfg.DB == nil || len(a.cfg.IdentityKey) == 0 {
		return
	}
	const batchSize = 1000
	lastUser, lastSource, lastSeries, lastEpisode := "", "", "", ""
	for ctx.Err() == nil {
		rows, err := a.cfg.DB.Query(ctx, `SELECT er.user_id,er.source_id,er.series_item_id,er.episode_item_id,s.account_key
			FROM tmdb_episode_resolutions er
			JOIN sources s ON s.id=er.source_id AND s.user_id=er.user_id
			WHERE er.content_key=''
				AND (er.user_id,er.source_id,er.series_item_id,er.episode_item_id) > ($1,$2,$3,$4)
			ORDER BY er.user_id,er.source_id,er.series_item_id,er.episode_item_id
			LIMIT $5`, lastUser, lastSource, lastSeries, lastEpisode, batchSize)
		if err != nil {
			if !waitAutomaticWorker(ctx, 5*time.Second) {
				return
			}
			continue
		}
		userIDs := make([]string, 0, batchSize)
		sourceIDs := make([]string, 0, batchSize)
		seriesIDs := make([]string, 0, batchSize)
		episodeIDs := make([]string, 0, batchSize)
		contentKeys := make([]string, 0, batchSize)
		selected := 0
		nextUser, nextSource, nextSeries, nextEpisode := lastUser, lastSource, lastSeries, lastEpisode
		for rows.Next() {
			var userID, sourceID, seriesID, episodeID, accountKey string
			if err := rows.Scan(&userID, &sourceID, &seriesID, &episodeID, &accountKey); err != nil {
				rows.Close()
				selected = -1
				break
			}
			selected++
			nextUser, nextSource, nextSeries, nextEpisode = userID, sourceID, seriesID, episodeID
			if accountKey == "" || !numericID(episodeID) {
				continue
			}
			userIDs = append(userIDs, userID)
			sourceIDs = append(sourceIDs, sourceID)
			seriesIDs = append(seriesIDs, seriesID)
			episodeIDs = append(episodeIDs, episodeID)
			contentKeys = append(contentKeys, stableContentKey(a.cfg.IdentityKey, accountKey, "episode", episodeID))
		}
		if selected >= 0 {
			if err := rows.Err(); err != nil {
				selected = -1
			}
		}
		rows.Close()
		if selected < 0 {
			if !waitAutomaticWorker(ctx, 5*time.Second) {
				return
			}
			continue
		}
		if len(userIDs) > 0 {
			_, err = a.cfg.DB.Exec(ctx, `UPDATE tmdb_episode_resolutions er SET content_key=u.content_key
				FROM unnest($1::text[],$2::text[],$3::text[],$4::text[],$5::text[])
					AS u(user_id,source_id,series_item_id,episode_item_id,content_key)
				WHERE er.user_id=u.user_id AND er.source_id=u.source_id
					AND er.series_item_id=u.series_item_id AND er.episode_item_id=u.episode_item_id
					AND er.content_key=''`,
				userIDs, sourceIDs, seriesIDs, episodeIDs, contentKeys)
			if err != nil {
				if !waitAutomaticWorker(ctx, 5*time.Second) {
					return
				}
				continue
			}
		}
		lastUser, lastSource, lastSeries, lastEpisode = nextUser, nextSource, nextSeries, nextEpisode
		if selected < batchSize {
			return
		}
	}
}
