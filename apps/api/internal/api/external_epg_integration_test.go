package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestExternalEPGSyncAndGuideIntegration(t *testing.T) {
	dsn := os.Getenv("WALACTV_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture via WALACTV_QUEUE_TEST_DSN")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	suffix, err := randomToken(8)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "epg_test_" + suffix
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := admin.Exec(ctx, "SET search_path TO "+schema+", public"); err != nil {
		t.Fatal(err)
	}
	migrations, err := filepath.Glob("../../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(migrations)
	for _, migrationPath := range migrations {
		sql, readErr := os.ReadFile(migrationPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if _, err := admin.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(migrationPath), err)
		}
	}
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schemaName + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	userID, err := randomToken(12)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,username,password_hash,role) VALUES($1,$2,'unused','admin')`, userID, "epg-test-"+userID); err != nil {
		t.Fatal(err)
	}
	sourceID, err := randomToken(18)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext)
		VALUES($1,$2,'Lista privada','acct-fixture','fp-fixture',1,'\x00'::bytea)`, sourceID, userID); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	start := now.Add(-30 * time.Minute).Truncate(time.Minute)
	end := start.Add(time.Hour)
	nextEnd := end.Add(time.Hour)
	feedURL := "https://epg.example/guide.xml.gz"

	var feedMu sync.Mutex
	feedStatus := http.StatusOK
	feedBody := func() []byte {
		xml := `<?xml version="1.0" encoding="utf-8"?><tv>` +
			`<channel id="LA1.es"><display-name>ES - LA 1</display-name></channel>` +
			`<channel id="M+Accion.es"><display-name>ES - M+ Acción</display-name></channel>` +
			xmlTVProgramme("LA1.es", "Ahora La 1", start, end) +
			xmlTVProgramme("LA1.es", "Siguiente La 1", end, nextEnd) +
			xmlTVProgramme("M+Accion.es", "Ahora Accion", start, end) +
			xmlTVProgramme("M+Accion.es", "Siguiente Accion", end, nextEnd) +
			`</tv>`
		return gzipFixture(t, xml)
	}()
	var providerCalls atomic.Int32
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "epg.example":
			if r.URL.Path != "/guide.xml.gz" {
				return nil, fmt.Errorf("unexpected EPG request path %q", r.URL.Path)
			}
			feedMu.Lock()
			status, body := feedStatus, feedBody
			feedMu.Unlock()
			if status != http.StatusOK {
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: http.NoBody, Request: r}, nil
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/gzip"}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
		case "provider.example":
			switch r.URL.Query().Get("action") {
			case "get_live_categories":
				return jsonResponse(http.StatusOK, `[{"category_id":"1","category_name":"ES| TDT"}]`), nil
			case "get_live_streams":
				return jsonResponse(http.StatusOK, `[{"stream_id":"840257","name":"La 1","category_id":"1","epg_channel_id":"LA1.es"},{"stream_id":"840255","name":"M+ Acción","category_id":"1","epg_channel_id":"MPlusAccion.es"},{"stream_id":"840072","name":"Mega","category_id":"1","epg_channel_id":"Mega.es"}]`), nil
			case "get_vod_categories", "get_vod_streams", "get_series_categories", "get_series":
				return jsonResponse(http.StatusOK, `[]`), nil
			case "get_short_epg":
				providerCalls.Add(1)
				return jsonResponse(http.StatusOK, fmt.Sprintf(`{"epg_listings":[{"title":"Proveedor Mega","start_timestamp":"%d","stop_timestamp":"%d"}]}`, start.Unix(), end.Unix())), nil
			default:
				return jsonResponse(http.StatusBadGateway, `{}`), nil
			}
		default:
			return nil, fmt.Errorf("unexpected host %q", r.URL.Host)
		}
	})}

	a := New(Config{
		DB: pool, Origin: "https://app.example",
		SessionSecret: []byte(strings.Repeat("s", 32)),
		IdentityKey:   []byte(strings.Repeat("k", 32)),
		EncryptionKey: []byte(strings.Repeat("e", 32)),
		AllowedHosts:  []string{"provider.example"},
		EPGURLs:       []string{feedURL},
		HTTPClient:    client, DisableBackgroundWorkers: true,
	})
	registerTestAPIShutdown(t, a)
	if err := a.syncExternalEPGFeed(ctx, feedURL); err != nil {
		t.Fatalf("initial feed sync failed: %v", err)
	}
	if providerCalls.Load() != 0 {
		t.Fatalf("feed sync contacted the provider %d times", providerCalls.Load())
	}
	var succeeded *time.Time
	var errorCode string
	var channelCount, programCount int
	if err := pool.QueryRow(ctx, `SELECT succeeded_at,error_code,channel_count,program_count FROM external_epg_feeds WHERE feed_key=$1`, externalEPGFeedKey(feedURL)).Scan(&succeeded, &errorCode, &channelCount, &programCount); err != nil {
		t.Fatal(err)
	}
	if succeeded == nil || errorCode != "" || channelCount != 2 || programCount != 4 {
		t.Fatalf("unexpected feed state: succeeded=%v code=%q channels=%d programs=%d", succeeded, errorCode, channelCount, programCount)
	}
	var cannedKeys int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM external_epg_programs WHERE feed_key=$1 AND channel_key IN ('la1es','macciones')`, externalEPGFeedKey(feedURL)).Scan(&cannedKeys); err != nil || cannedKeys != 4 {
		t.Fatalf("programmes were not stored under canonical keys: count=%d err=%v", cannedKeys, err)
	}

	src := &source{ID: sourceID, UserID: userID, Kind: sourceKindXtream, AccountKey: "acct-fixture", Base: "https://provider.example", Username: "fixture-user", Password: "fixture-pass", MaxConnections: 1, ExpiresAt: time.Now().Add(time.Hour), AbsoluteExpiresAt: time.Now().Add(time.Hour)}
	src.workContext = context.Background()
	a.private.sources[src.ID] = src
	if err := a.private.syncCatalog(ctx, src); err != nil {
		t.Fatalf("catalog sync failed: %v", err)
	}
	var mappingCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM source_live_epg_ids WHERE source_id=$1 AND generation=1 AND epg_channel_id IN ('LA1.es','MPlusAccion.es','Mega.es')`, sourceID).Scan(&mappingCount); err != nil || mappingCount != 3 {
		t.Fatalf("catalog sync did not persist epg_channel_id mappings: count=%d err=%v", mappingCount, err)
	}

	requestGuide := func(channelID string) liveGuide {
		r := sessionRequest(http.MethodGet, "/api/v1/sources/"+sourceID+"/live/"+channelID+"/guide", userID, nil)
		r.SetPathValue("id", sourceID)
		r.SetPathValue("itemId", channelID)
		w := httptest.NewRecorder()
		a.getLiveGuide(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("guide %s status=%d body=%s", channelID, w.Code, w.Body.String())
		}
		var payload liveGuide
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	batchReq := sessionRequest(http.MethodGet, "/api/v1/sources/"+sourceID+"/live/guides?ids=840257,840255,840072", userID, nil)
	batchReq.SetPathValue("id", sourceID)
	batchW := httptest.NewRecorder()
	a.getLiveGuidesBatch(batchW, batchReq)
	if batchW.Code != http.StatusOK {
		t.Fatalf("batch status=%d body=%s", batchW.Code, batchW.Body.String())
	}
	var batch liveGuideBatch
	if err := json.Unmarshal(batchW.Body.Bytes(), &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Guides) != 3 || batch.Guides["840257"].Current == nil || batch.Guides["840255"].Current == nil || batch.Guides["840072"].Current == nil || batch.Guides["840072"].Current.Title != "Proveedor Mega" {
		t.Fatalf("unexpected batch guides: %+v", batch)
	}
	if providerCalls.Load() != 1 {
		t.Fatalf("only the unmapped channel should use the provider, calls=%d", providerCalls.Load())
	}

	la1 := requestGuide("840257")
	if la1.Status != "ready" || la1.Current == nil || la1.Current.Title != "Ahora La 1" || la1.Next == nil || la1.Next.Title != "Siguiente La 1" || len(la1.Programs) != 2 {
		t.Fatalf("unexpected La 1 guide: %+v", la1)
	}
	accion := requestGuide("840255")
	if accion.Status != "ready" || accion.Current == nil || accion.Current.Title != "Ahora Accion" {
		t.Fatalf("alias guide failed: %+v", accion)
	}
	if providerCalls.Load() != 1 {
		t.Fatalf("cached/external guides consumed extra provider calls: %d", providerCalls.Load())
	}

	// Replace the feed: old programmes are removed atomically.
	feedMu.Lock()
	feedBody = gzipFixture(t, `<?xml version="1.0"?><tv>`+
		`<channel id="LA1.es"><display-name>ES - LA 1</display-name></channel>`+
		xmlTVProgramme("LA1.es", "Nueva La 1", start, end)+
		`</tv>`)
	feedMu.Unlock()
	if err := a.syncExternalEPGFeed(ctx, feedURL); err != nil {
		t.Fatalf("replacement sync failed: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT channel_count,program_count FROM external_epg_feeds WHERE feed_key=$1`, externalEPGFeedKey(feedURL)).Scan(&channelCount, &programCount); err != nil || channelCount != 1 || programCount != 1 {
		t.Fatalf("replacement counts wrong: channels=%d programs=%d err=%v", channelCount, programCount, err)
	}
	var title string
	if err := pool.QueryRow(ctx, `SELECT title FROM external_epg_programs WHERE feed_key=$1 AND channel_key='la1es'`, externalEPGFeedKey(feedURL)).Scan(&title); err != nil || title != "Nueva La 1" {
		t.Fatalf("replacement programme wrong: title=%q err=%v", title, err)
	}

	// A failed refresh records the error but preserves the last good guide.
	feedMu.Lock()
	feedStatus = http.StatusBadGateway
	feedMu.Unlock()
	if err := a.syncExternalEPGFeed(ctx, feedURL); err == nil {
		t.Fatal("failed refresh unexpectedly succeeded")
	}
	if err := pool.QueryRow(ctx, `SELECT succeeded_at,error_code,program_count FROM external_epg_feeds WHERE feed_key=$1`, externalEPGFeedKey(feedURL)).Scan(&succeeded, &errorCode, &programCount); err != nil {
		t.Fatal(err)
	}
	if succeeded == nil || errorCode != "upstream_http" || programCount != 1 {
		t.Fatalf("failed refresh state wrong: succeeded=%v code=%q programs=%d", succeeded, errorCode, programCount)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM external_epg_programs WHERE feed_key=$1`, externalEPGFeedKey(feedURL)).Scan(&programCount); err != nil || programCount != 1 {
		t.Fatalf("failed refresh removed previous programmes: count=%d err=%v", programCount, err)
	}
}
