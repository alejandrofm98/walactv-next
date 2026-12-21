package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateFavoriteResolvesActiveCatalogWithoutRAMEntry(t *testing.T) {
	f := newTraktPreferencesFixture(t)
	ctx := context.Background()
	contentKey := strings.Repeat("f", 64)
	if _, err := f.pool.Exec(ctx, `INSERT INTO sources(id,user_id,label,account_key,fingerprint,max_connections,secret_ciphertext)
		VALUES('source-fav',$1,'Fixture source','fixture-account','fixture-fingerprint',1,'\\x00'::bytea)`, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_state(source_id,status,counts,active_generation)
		VALUES('source-fav','ready','{"live":0,"movie":1,"series":0}'::jsonb,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO source_catalog_entries(source_id,generation,kind,id,title,title_search,category_id,language,extension,content_key)
		VALUES('source-fav',1,'movie','42','Catálogo directo','catalogo directo','cat','es-es','mkv',$1)`, contentKey); err != nil {
		t.Fatal(err)
	}
	request := sessionRequest(http.MethodPost, "/api/v1/favorites", f.userID, strings.NewReader(`{"contentKey":"`+contentKey+`","title":"Título del cliente","kind":"movie"}`))
	response := httptest.NewRecorder()
	f.api.createFavorite(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create favorite returned %d: %s", response.Code, response.Body.String())
	}
	var created struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil || created.Title != "Catálogo directo" {
		t.Fatalf("favorite title=%q err=%v body=%s", created.Title, err, response.Body.String())
	}
	missing := sessionRequest(http.MethodPost, "/api/v1/favorites", f.userID, strings.NewReader(`{"contentKey":"`+strings.Repeat("0", 64)+`","title":"Unknown","kind":"movie"}`))
	missingResponse := httptest.NewRecorder()
	f.api.createFavorite(missingResponse, missing)
	if missingResponse.Code != http.StatusNotFound {
		t.Fatalf("unknown favorite returned %d: %s", missingResponse.Code, missingResponse.Body.String())
	}
}
