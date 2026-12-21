package api

import (
	"context"
	"testing"
)

func TestMetadataCachesAcceptSupportedAccountLanguages(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	for index, language := range []string{"es-ES", "es-MX", "en-US"} {
		id := int64(100 + index)
		if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_metadata_cache(kind,canonical_id,language,payload,fetched_at,expires_at)
			VALUES('series',$1,$2,'{}'::jsonb,now(),now()+interval '1 day')`, id, language); err != nil {
			t.Fatalf("metadata cache %s: %v", language, err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_season_cache(kind,canonical_id,language,season_number,payload,fetched_at,expires_at)
			VALUES('series',$1,$2,1,'{}'::jsonb,now(),now()+interval '1 day')`, id, language); err != nil {
			t.Fatalf("season cache %s: %v", language, err)
		}
	}
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM tmdb_season_cache WHERE language IN ('es-ES','es-MX','en-US')`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("season cache count=%d err=%v", count, err)
	}
}
