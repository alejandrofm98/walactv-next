package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestRetiredAceStreamChannelsEndpointIsGone(t *testing.T) {
	a := testAPI(nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/acestream/channels", nil)
	response := httptest.NewRecorder()
	a.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("retired endpoint status = %d, want 404", response.Code)
	}
}

func TestMultiRowInsertBuildsBoundedParameterizedQuery(t *testing.T) {
	query, args := multiRowInsert("source_catalog_entries", []string{"source_id", "id"}, 2, func(row int) []any {
		return []any{"source", row}
	})
	want := "INSERT INTO source_catalog_entries(source_id,id) VALUES ($1,$2),($3,$4)"
	if query != want {
		t.Fatalf("query = %q, want %q", query, want)
	}
	if !reflect.DeepEqual(args, []any{"source", 0, "source", 1}) {
		t.Fatalf("args = %#v", args)
	}
	if emptyQuery, emptyArgs := multiRowInsert("t", []string{"a"}, 0, nil); emptyQuery != "" || emptyArgs != nil {
		t.Fatalf("zero rows must return no query, got %q %#v", emptyQuery, emptyArgs)
	}
}
