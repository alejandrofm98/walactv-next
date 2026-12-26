package api

import (
	"context"
	"strings"
	"testing"
)

func TestDeferUnresolvedSeriesEpisodeScansOnlySkipsUnresolvedIdentities(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	sourceID := "source-series-scan"
	seedProgressTestCatalog(t, f, sourceID)
	for _, item := range []struct {
		id, status string
		tmdb       any
	}{
		{"resolved-series", "resolved", 1405},
		{"unresolved-series", "unresolved", nil},
	} {
		title := "Series " + item.id
		if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key,release_year)
			VALUES($1,1,'series',$2,$3,$4,'cat','es-es','',$5,2024)`, sourceID, item.id, title, normalizeCatalogSearch(title), strings.Repeat("a", 64)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO source_automatic_identity_queue(source_id,kind,item_id,generation,title,release_year,state,next_attempt_at,episode_scan_next_at)
			VALUES($1,'series',$2,1,$3,2024,'complete',now()+interval '1 hour',now()-interval '1 hour')`, sourceID, item.id, title); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO tmdb_item_resolutions(user_id,source_id,kind,item_id,fingerprint,status,canonical_id,checked_at,expires_at,search_key,external_ids_checked)
			VALUES($1,$2,'series',$3,'fixture-fingerprint',$4,$5,now(),now()+interval '1 hour','',$6)`,
			f.userID, sourceID, item.id, item.status, item.tmdb, item.status == "resolved"); err != nil {
			t.Fatal(err)
		}
	}
	f.api.deferUnresolvedSeriesEpisodeScans(ctx)
	var unresolvedFuture, resolvedDue bool
	if err := f.pool.QueryRow(ctx, `SELECT
		(SELECT episode_scan_next_at > now()+interval '23 hours' FROM source_automatic_identity_queue WHERE source_id=$1 AND kind='series' AND item_id='unresolved-series'),
		(SELECT episode_scan_next_at <= now() FROM source_automatic_identity_queue WHERE source_id=$1 AND kind='series' AND item_id='resolved-series')`, sourceID).Scan(&unresolvedFuture, &resolvedDue); err != nil {
		t.Fatal(err)
	}
	if !unresolvedFuture || !resolvedDue {
		t.Fatalf("unexpected deferred scan schedule: unresolvedFuture=%t resolvedDue=%t", unresolvedFuture, resolvedDue)
	}
	claim, err := f.api.claimAutomaticSeries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if claim.seriesID != "resolved-series" || claim.userID != f.userID {
		t.Fatalf("claim selected wrong series: %+v", claim)
	}
	var unresolvedToken string
	if err := f.pool.QueryRow(ctx, `SELECT COALESCE(episode_scan_token,'') FROM source_automatic_identity_queue WHERE source_id=$1 AND kind='series' AND item_id='unresolved-series'`, sourceID).Scan(&unresolvedToken); err != nil {
		t.Fatal(err)
	}
	if unresolvedToken != "" {
		t.Fatalf("unresolved series received a scan lease: %q", unresolvedToken)
	}
}
