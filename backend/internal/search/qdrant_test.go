package search

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

type qreq struct {
	method, uri, key string
	body             map[string]any
}

// fakeQdrant answers every request with status/resp and records all of them.
func fakeQdrant(status int, resp string, got *[]qreq) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		x := qreq{method: r.Method, uri: r.URL.RequestURI(), key: r.Header.Get("api-key")}
		_ = json.Unmarshal(b, &x.body)
		*got = append(*got, x)
		w.WriteHeader(status)
		io.WriteString(w, resp)
	}))
}

func TestQdrantCreateCollection(t *testing.T) {
	t.Parallel()
	var got []qreq
	s := fakeQdrant(200, `{}`, &got)
	defer s.Close()
	if err := newQdrant(s.URL, "").createCollection(context.Background(), "c1", 768); err != nil {
		t.Fatal(err)
	}
	if len(got) != 7 {
		t.Fatalf("%d requests", len(got))
	}
	if got[0].method != "PUT" || got[0].uri != "/collections/c1" || got[0].key != "" {
		t.Fatalf("%+v", got[0])
	}
	want := map[string]any{"size": 768.0, "distance": "Cosine"}
	if !reflect.DeepEqual(got[0].body["vectors"], want) {
		t.Fatalf("%v", got[0].body)
	}
	fields := map[string]string{}
	for _, r := range got[1:] {
		if r.method != "PUT" || r.uri != "/collections/c1/index?wait=true" {
			t.Fatalf("%+v", r)
		}
		fields[r.body["field_name"].(string)] = r.body["field_schema"].(string)
	}
	wantF := map[string]string{"ownerId": "keyword", "languages": "keyword", "tools": "keyword",
		"topics": "keyword", "difficulty": "keyword", "estimatedMinutes": "integer"}
	if !reflect.DeepEqual(fields, wantF) {
		t.Fatalf("%v", fields)
	}

	// 409 on create is success (indexes still ensured); api-key sent when set.
	got = nil
	s2 := fakeQdrant(409, `{}`, &got)
	defer s2.Close()
	// 409 for the index calls too would fail, so only check create's tolerance via first request.
	_ = newQdrant(s2.URL, "k").createCollection(context.Background(), "c1", 3)
	if len(got) < 2 || got[0].key != "k" {
		t.Fatalf("409 on create must continue to indexes: %+v", got)
	}
}

func TestQdrantExistsUpsertQueryDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	id := uuid.New()
	var got []qreq

	s := fakeQdrant(200, `{}`, &got)
	ok, err := newQdrant(s.URL, "k").collectionExists(ctx, "c")
	s.Close()
	if err != nil || !ok || got[0].method != "GET" || got[0].uri != "/collections/c" || got[0].key != "k" {
		t.Fatalf("%v %v %+v", ok, err, got)
	}
	s = fakeQdrant(404, `{}`, &got)
	ok, err = newQdrant(s.URL, "").collectionExists(ctx, "c")
	s.Close()
	if err != nil || ok {
		t.Fatalf("%v %v", ok, err)
	}

	got = nil
	s = fakeQdrant(200, `{}`, &got)
	err = newQdrant(s.URL, "").upsert(ctx, "c", id, []float32{1, 2}, map[string]any{"ownerId": "katalog"})
	s.Close()
	if err != nil || got[0].method != "PUT" || got[0].uri != "/collections/c/points?wait=true" || got[0].key != "" {
		t.Fatalf("%v %+v", err, got)
	}
	p := got[0].body["points"].([]any)[0].(map[string]any)
	if p["id"] != id.String() || !reflect.DeepEqual(p["vector"], []any{1.0, 2.0}) ||
		p["payload"].(map[string]any)["ownerId"] != "katalog" {
		t.Fatalf("%v", p)
	}
	s = fakeQdrant(404, `{}`, &got)
	err = newQdrant(s.URL, "").upsert(ctx, "c", id, []float32{1}, nil)
	_, err2 := newQdrant(s.URL, "").query(ctx, "c", []float32{1}, nil, 5)
	s.Close()
	if !errors.Is(err, errNoCollection) || !errors.Is(err2, errNoCollection) {
		t.Fatalf("%v %v", err, err2)
	}

	// query: ids in Qdrant's order, filter verbatim, omitted when nil.
	a, b := uuid.New(), uuid.New()
	resp := `{"result":{"points":[{"id":"` + b.String() + `","score":0.9},{"id":"` + a.String() + `","score":0.5}]}}`
	got = nil
	s = fakeQdrant(200, resp, &got)
	defer s.Close()
	filter := map[string]any{"must": []any{map[string]any{"key": "languages", "match": map[string]any{"value": "go"}}}}
	ids, err := newQdrant(s.URL, "").query(ctx, "c", []float32{1}, filter, 50)
	if err != nil || !reflect.DeepEqual(ids, []uuid.UUID{b, a}) {
		t.Fatalf("%v %v", ids, err)
	}
	if got[0].method != "POST" || got[0].uri != "/collections/c/points/query" ||
		got[0].body["limit"] != 50.0 || !reflect.DeepEqual(got[0].body["filter"], filter) {
		t.Fatalf("%+v", got[0])
	}
	if _, err = newQdrant(s.URL, "").query(ctx, "c", []float32{1}, nil, 5); err != nil {
		t.Fatal(err)
	}
	if _, has := got[1].body["filter"]; has {
		t.Fatalf("nil filter must be omitted: %v", got[1].body)
	}

	// delete: 404 is success, 500 is an error.
	got = nil
	s404 := fakeQdrant(404, `{}`, &got)
	err = newQdrant(s404.URL, "").deleteCollection(ctx, "c")
	s404.Close()
	if err != nil || got[0].method != "DELETE" || got[0].uri != "/collections/c" {
		t.Fatalf("%v %+v", err, got)
	}
	s500 := fakeQdrant(500, `boom`, &got)
	defer s500.Close()
	if err := newQdrant(s500.URL, "").deleteCollection(ctx, "c"); err == nil {
		t.Fatal("want error")
	}
}
