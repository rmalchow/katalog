package search

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

const testDim = 4

// vecProvider is a fake embeddings endpoint: deterministic vectors of testDim, or status fail.
type vecProvider struct {
	mu     sync.Mutex
	inputs []string
	fail   int
}

func (p *vecProvider) handler(w http.ResponseWriter, r *http.Request) {
	var req struct{ Input []string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	p.mu.Lock()
	p.inputs = append(p.inputs, req.Input...)
	fail := p.fail
	p.mu.Unlock()
	if fail != 0 {
		http.Error(w, "model not found", fail)
		return
	}
	type item struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	}
	out := struct {
		Data []item `json:"data"`
	}{}
	for i, in := range req.Input {
		out.Data = append(out.Data, item{i, []float32{float32(len(in)), 1, 2, 3}})
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (p *vecProvider) taken() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.inputs)
}

type memPoint struct {
	Vector  []float32
	Payload map[string]any
}

type memColl struct {
	size    int
	indexes []string
	points  map[string]memPoint
}

// memQdrant is a fake Qdrant keeping collections and points in memory.
type memQdrant struct {
	mu      sync.Mutex
	colls   map[string]*memColl
	creates int
}

func (q *memQdrant) mux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /collections/{c}", func(w http.ResponseWriter, r *http.Request) {
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.colls[r.PathValue("c")] == nil {
			w.WriteHeader(404)
		}
	})
	m.HandleFunc("PUT /collections/{c}", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Vectors struct{ Size int } }
		_ = json.NewDecoder(r.Body).Decode(&body)
		q.mu.Lock()
		defer q.mu.Unlock()
		q.creates++
		if q.colls[r.PathValue("c")] != nil {
			w.WriteHeader(409)
			return
		}
		q.colls[r.PathValue("c")] = &memColl{size: body.Vectors.Size, points: map[string]memPoint{}}
	})
	m.HandleFunc("PUT /collections/{c}/index", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FieldName string `json:"field_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		q.mu.Lock()
		defer q.mu.Unlock()
		c := q.colls[r.PathValue("c")]
		if c == nil {
			w.WriteHeader(404)
			return
		}
		c.indexes = append(c.indexes, body.FieldName)
	})
	m.HandleFunc("PUT /collections/{c}/points", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Points []struct {
				ID      string
				Vector  []float32
				Payload map[string]any
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		q.mu.Lock()
		defer q.mu.Unlock()
		c := q.colls[r.PathValue("c")]
		if c == nil {
			w.WriteHeader(404)
			return
		}
		for _, p := range body.Points {
			c.points[p.ID] = memPoint{p.Vector, p.Payload}
		}
	})
	return m
}

type indexEnv struct {
	gdb            *gorm.DB
	prov           *vecProvider
	qd             *memQdrant
	ix             *indexer
	provURL, qdURL string
}

func newIndexEnv(t *testing.T) *indexEnv {
	t.Helper()
	e := &indexEnv{gdb: dbtest.New(t), prov: &vecProvider{}, qd: &memQdrant{colls: map[string]*memColl{}}}
	ps := httptest.NewServer(http.HandlerFunc(e.prov.handler))
	qs := httptest.NewServer(e.qd.mux())
	t.Cleanup(ps.Close)
	t.Cleanup(qs.Close)
	e.provURL, e.qdURL = ps.URL, qs.URL
	e.ix = e.indexer("nomic-embed-text", "search_document: ")
	return e
}

func (e *indexEnv) indexer(model, prefix string) *indexer {
	return &indexer{
		db: e.gdb, emb: newEmbedder(e.provURL, model, ""), qd: newQdrant(e.qdURL, ""),
		collection: collectionName(model, prefix), docPrefix: prefix,
		poke: make(chan struct{}, 1), log: slog.New(slog.DiscardHandler),
	}
}

type embRow struct {
	KataID            uuid.UUID
	EmbeddedVersionID *uuid.UUID
	Collection        *string
	Failures          int
	LastError         *string
	RetryIn           *float64 // seconds from now
}

func embRows(t *testing.T, gdb *gorm.DB) map[uuid.UUID]embRow {
	t.Helper()
	var rows []embRow
	if err := gdb.Raw(`SELECT kata_id, embedded_version_id, collection, failures, last_error,
		extract(epoch FROM retry_after - now())::float8 AS retry_in FROM kata_embeddings`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[uuid.UUID]embRow{}
	for _, r := range rows {
		out[r.KataID] = r
	}
	return out
}

func mustPass(t *testing.T, ix *indexer, want int) {
	t.Helper()
	n, err := ix.pass(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Fatalf("pass handled %d katas, want %d", n, want)
	}
}

// newVersion adds a version to an existing kata and makes it the latest.
func newVersion(t *testing.T, gdb *gorm.DB, kataID uuid.UUID) uuid.UUID {
	t.Helper()
	id := newID(t)
	if err := gdb.Exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest,
		learner_instructions, search_text, created_at, updated_at, published_at)
		SELECT ?, kata_id, major, minor + 1, patch, ?, manifest, learner_instructions, search_text || ' more', now(), now(), now()
		FROM kata_versions WHERE id = (SELECT latest_version_id FROM katas WHERE id = ?)`,
		id, fmt.Sprintf("%x%08x", id[:], 1), kataID).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`UPDATE katas SET latest_version_id = ? WHERE id = ?`, id, kataID).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func TestIndexerPass(t *testing.T) {
	t.Parallel()
	e := newIndexEnv(t)
	ids := workedExample(t, e.gdb)
	longID, _ := insertKata(t, e.gdb, fixture{Owner: "erin", Name: "long", Title: "Long", Summary: "Long readme.",
		Languages: []string{"go"}, Topics: []string{"x"}, Difficulty: manifest.Beginner, Minutes: 10,
		Readme: strings.Repeat("ä", 6000)})
	ids["long"] = longID
	insertDraft(t, e.gdb, "erin", "draft")

	mustPass(t, e.ix, 6)

	// Every input is the document prefix plus at most 8000 bytes; the long one is cut.
	inputs := e.prov.taken()
	if len(inputs) != 6 {
		t.Fatalf("embedded %d inputs, want 6", len(inputs))
	}
	cut := false
	for _, in := range inputs {
		if !strings.HasPrefix(in, "search_document: ") || len(in) > len("search_document: ")+8000 {
			t.Errorf("input not prefixed or too long: %d bytes", len(in))
		}
		cut = cut || len(in) > len("search_document: ")+7990
	}
	if !cut {
		t.Error("long search text was not embedded up to the cap")
	}

	// Collection created once, with the discovered size and the payload indexes.
	c := e.qd.colls[e.ix.collection]
	if c == nil || e.qd.creates != 1 || c.size != testDim {
		t.Fatalf("collection %+v, creates %d", c, e.qd.creates)
	}
	if want := []string{"ownerId", "languages", "tools", "topics", "difficulty", "estimatedMinutes"}; !slices.Equal(c.indexes, want) {
		t.Errorf("indexes %v, want %v", c.indexes, want)
	}

	// Points: id = kata id, payload of Decision 5.
	rows := embRows(t, e.gdb)
	if len(c.points) != 6 || len(rows) != 6 {
		t.Fatalf("%d points, %d rows, want 6", len(c.points), len(rows))
	}
	var latest string
	if err := e.gdb.Raw(`SELECT latest_version_id FROM katas WHERE id = ?`, ids["go-worker-pool"]).Scan(&latest).Error; err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(c.points[ids["go-worker-pool"].String()].Payload)
	want := fmt.Sprintf(`{"difficulty":"intermediate","estimatedMinutes":60,"languages":["go"],"ownerId":"katalog",`+
		`"tools":[],"topics":["concurrency","channels","goroutines","context"],"versionId":%q}`, latest)
	if string(got) != want {
		t.Errorf("payload\n got %s\nwant %s", got, want)
	}
	var bob string
	if err := e.gdb.Raw(`SELECT id FROM users WHERE handle = 'bob'`).Scan(&bob).Error; err != nil {
		t.Fatal(err)
	}
	if o := c.points[ids["go-for-pythonistas"].String()].Payload["ownerId"]; o != bob {
		t.Errorf("ownerId %v, want %s", o, bob)
	}
	for name, id := range ids {
		r := rows[id]
		if r.Collection == nil || *r.Collection != e.ix.collection || r.EmbeddedVersionID == nil ||
			r.Failures != 0 || r.RetryIn != nil || r.LastError != nil {
			t.Errorf("%s: row %+v", name, r)
		}
	}

	// A second pass does nothing.
	mustPass(t, e.ix, 0)
	if len(e.prov.taken()) != 6 || e.qd.creates != 1 {
		t.Error("second pass embedded or created again")
	}

	// A new latest version is re-embedded.
	v2 := newVersion(t, e.gdb, ids["rust-threads"])
	mustPass(t, e.ix, 1)
	if r := embRows(t, e.gdb)[ids["rust-threads"]]; r.EmbeddedVersionID == nil || *r.EmbeddedVersionID != v2 {
		t.Errorf("row not on new version: %+v", r)
	}
	if p := c.points[ids["rust-threads"].String()].Payload["versionId"]; p != v2.String() {
		t.Errorf("point versionId %v, want %s", p, v2)
	}

	// A changed model embeds everything into its own new collection.
	ix2 := e.indexer("text-embedding-3-small", "")
	mustPass(t, ix2, 6)
	if c2 := e.qd.colls[ix2.collection]; c2 == nil || len(c2.points) != 6 {
		t.Fatalf("new collection %+v", c2)
	}
	for _, r := range embRows(t, e.gdb) {
		if *r.Collection != ix2.collection {
			t.Errorf("row still on %s", *r.Collection)
		}
	}
}

func TestIndexerFailureBacksOff(t *testing.T) {
	t.Parallel()
	e := newIndexEnv(t)
	id, _ := insertKata(t, e.gdb, fixture{Owner: "katalog", Name: "k", Title: "K", Summary: "S",
		Languages: []string{"go"}, Topics: []string{"t"}, Difficulty: manifest.Beginner, Minutes: 5})
	e.prov.fail = 500

	mustPass(t, e.ix, 1)
	r := embRows(t, e.gdb)[id]
	if r.Failures != 1 || r.LastError == nil || !strings.Contains(*r.LastError, "model not found") ||
		r.RetryIn == nil || *r.RetryIn < 25 || *r.RetryIn > 35 || r.EmbeddedVersionID != nil {
		t.Fatalf("row %+v", r)
	}
	mustPass(t, e.ix, 0) // not picked again before retry_after
	if len(e.qd.colls) != 0 {
		t.Error("collection created despite failure")
	}

	// Due again and still failing: the back-off doubles.
	e.gdb.Exec(`UPDATE kata_embeddings SET retry_after = now()`)
	mustPass(t, e.ix, 1)
	if r := embRows(t, e.gdb)[id]; r.Failures != 2 || *r.RetryIn < 55 || *r.RetryIn > 65 {
		t.Fatalf("row %+v", r)
	}
}

func TestIndexerSkipsHeldLease(t *testing.T) {
	t.Parallel()
	e := newIndexEnv(t)
	id, v := insertKata(t, e.gdb, fixture{Owner: "katalog", Name: "k", Title: "K", Summary: "S",
		Languages: []string{"go"}, Topics: []string{"t"}, Difficulty: manifest.Beginner, Minutes: 5})
	if err := e.gdb.Exec(`INSERT INTO kata_embeddings (kata_id, retry_after, created_at, updated_at)
		VALUES (?, now() + interval '5 minutes', now(), now())`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := e.ix.one(t.Context(), id, v); err != nil {
		t.Fatal(err)
	}
	if len(e.prov.taken()) != 0 {
		t.Error("held lease was embedded")
	}
	mustPass(t, e.ix, 0)
}

func TestIndexerLostCollection(t *testing.T) {
	t.Parallel()
	e := newIndexEnv(t)
	k := fixture{Owner: "katalog", Name: "a", Title: "A", Summary: "S",
		Languages: []string{"go"}, Topics: []string{"t"}, Difficulty: manifest.Beginner, Minutes: 5}
	a, _ := insertKata(t, e.gdb, k)
	mustPass(t, e.ix, 1)
	other := "katas_other_00000000"
	b := insertKataNamed(t, e.gdb, k, "b")
	if err := e.gdb.Exec(`UPDATE kata_embeddings SET collection = ? WHERE kata_id = ?`, other, a).Error; err != nil {
		t.Fatal(err)
	}
	mustPass(t, e.ix, 2) // a (other collection) and b

	// Qdrant wiped: an upsert hits 404, is a failure and forgets the collection.
	delete(e.qd.colls, e.ix.collection)
	newVersion(t, e.gdb, a)
	mustPass(t, e.ix, 1)
	if e.ix.ensured.Load() || embRows(t, e.gdb)[a].Failures != 1 {
		t.Fatalf("ensured %v, row %+v", e.ix.ensured.Load(), embRows(t, e.gdb)[a])
	}

	// At start a missing collection clears exactly that collection's rows.
	e.gdb.Exec(`UPDATE kata_embeddings SET collection = ? WHERE kata_id = ?`, other, a)
	e.ix.start(t.Context())
	rows := embRows(t, e.gdb)
	if _, ok := rows[b]; ok || len(rows) != 1 {
		t.Fatalf("rows after start: %+v", rows)
	}
	e.qd.colls[e.ix.collection] = &memColl{points: map[string]memPoint{}}
	e.gdb.Exec(`UPDATE kata_embeddings SET collection = ?`, e.ix.collection)
	e.ix.start(t.Context())
	if len(embRows(t, e.gdb)) != 1 {
		t.Error("start cleared rows of an existing collection")
	}
}

func insertKataNamed(t *testing.T, gdb *gorm.DB, f fixture, name string) uuid.UUID {
	t.Helper()
	f.Name = name
	id, _ := insertKata(t, gdb, f)
	return id
}

func TestIndexerRunAndPoke(t *testing.T) {
	t.Parallel()
	e := newIndexEnv(t)
	for range 3 {
		e.ix.Poke() // never blocks
	}
	if len(e.ix.poke) != 1 {
		t.Fatalf("poke channel holds %d", len(e.ix.poke))
	}
	<-e.ix.poke

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { e.ix.run(ctx); close(done) }()

	// A kata added while run waits is indexed after a poke, long before the 30 s tick.
	time.Sleep(50 * time.Millisecond)
	id, _ := insertKata(t, e.gdb, fixture{Owner: "katalog", Name: "k", Title: "K", Summary: "S",
		Languages: []string{"go"}, Topics: []string{"t"}, Difficulty: manifest.Beginner, Minutes: 5})
	e.ix.Poke()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int64
		e.gdb.Raw(`SELECT count(*) FROM kata_embeddings WHERE kata_id = ? AND failures = 0 AND retry_after IS NULL`, id).Scan(&n)
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kata not indexed after poke")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after cancel")
	}
}
