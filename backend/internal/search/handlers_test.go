package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// orderQdrant is a fake Qdrant whose query answers a fixed order and records request bodies.
type orderQdrant struct {
	mu        sync.Mutex
	order     []uuid.UUID
	queries   []string
	deleted   []string
	queryCode int // non-zero: query answers this status
	delCode   int // non-zero: delete answers this status
}

func (q *orderQdrant) mux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("POST /collections/{c}/points/query", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		q.mu.Lock()
		defer q.mu.Unlock()
		q.queries = append(q.queries, string(b))
		if q.queryCode != 0 {
			w.WriteHeader(q.queryCode)
			return
		}
		pts := []map[string]any{}
		for i, id := range q.order {
			pts = append(pts, map[string]any{"id": id.String(), "score": 0.9 - float64(i)/20})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"points": pts}, "status": "ok"})
	})
	m.HandleFunc("DELETE /collections/{c}", func(w http.ResponseWriter, r *http.Request) {
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.delCode != 0 {
			w.WriteHeader(q.delCode)
			return
		}
		q.deleted = append(q.deleted, r.PathValue("c"))
	})
	return m
}

type fakePassed map[uuid.UUID][]uuid.UUID

func (f fakePassed) PassedKataIDs(_ context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return f[userID], nil
}

type searchEnv struct {
	gdb    *gorm.DB
	svc    *Service
	mux    *http.ServeMux
	prov   *vecProvider
	qd     *orderQdrant
	sums   *katas.Service
	passed fakePassed
	ids    map[string]uuid.UUID
}

// newSearchEnv loads the worked example; semantic on points at the fake provider and Qdrant, whose
// query answers the worked example's semantic order.
func newSearchEnv(t *testing.T, semantic bool) *searchEnv {
	t.Helper()
	gdb := dbtest.New(t)
	e := &searchEnv{gdb: gdb, prov: &vecProvider{}, qd: &orderQdrant{}, passed: fakePassed{},
		sums: katas.New(gdb, repos.New(gdb, repos.Config{})), ids: workedExample(t, gdb), mux: http.NewServeMux()}
	for _, n := range []string{"goroutines-for-asyncio-users", "go-for-pythonistas", "go-worker-pool", "rust-threads", "python-generators"} {
		e.qd.order = append(e.qd.order, e.ids[n])
	}
	var cfg config.Search
	if semantic {
		ps := httptest.NewServer(http.HandlerFunc(e.prov.handler))
		qs := httptest.NewServer(e.qd.mux())
		t.Cleanup(ps.Close)
		t.Cleanup(qs.Close)
		cfg = config.Search{EmbeddingsURL: ps.URL, EmbeddingsModel: "nomic-embed-text", QdrantURL: qs.URL,
			QueryPrefix: "search_query: ", DocumentPrefix: "search_document: "}
	}
	e.svc = New(gdb, cfg, e.sums, e.passed)
	Mount(e.mux, e.svc)
	return e
}

func (e *searchEnv) user(t *testing.T, handle string, role identity.Role) *identity.User {
	t.Helper()
	u := &identity.User{Handle: handle, Role: role, Status: identity.StatusActive}
	if err := e.gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

type searchBody struct {
	Results []struct {
		Kata      json.RawMessage `json:"kata"`
		Score     float64         `json:"score"`
		MatchedBy string          `json:"matchedBy"`
		Ranks     map[string]int  `json:"ranks"`
	} `json:"results"`
	Semantic   string `json:"semantic"`
	Total      int    `json:"total"`
	NextOffset *int   `json:"nextOffset"`
	Error      struct{ Code, Message string }
}

func (e *searchEnv) do(t *testing.T, u *identity.User, method, path string) (int, searchBody, string) {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	var b searchBody
	_ = json.Unmarshal(w.Body.Bytes(), &b)
	return w.Code, b, w.Body.String()
}

// line renders a result as "name matchedBy score ft/sem" for comparison with the design's tables.
func (e *searchEnv) lines(t *testing.T, b searchBody) []string {
	t.Helper()
	byID := map[string]string{}
	for n, id := range e.ids {
		byID[id.String()] = n
	}
	out := []string{}
	for _, r := range b.Results {
		var k struct{ ID string }
		_ = json.Unmarshal(r.Kata, &k)
		out = append(out, fmt.Sprintf("%s %s %.6f %d/%d", byID[k.ID], r.MatchedBy, r.Score, r.Ranks["fulltext"], r.Ranks["semantic"]))
	}
	return out
}

const erikQ = "/api/v1/search/katas?q=concurrency%20for%20someone%20coming%20from%20Python"

func TestSearchWorkedExample(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	code, b, raw := e.do(t, nil, "GET", erikQ)
	if code != 200 || b.Semantic != "used" {
		t.Fatalf("%d %s", code, raw)
	}
	// The fixtures' READMEs differ from the design's, so Postgres ranks rust-threads above
	// go-worker-pool (the design calls its ts_rank values illustrative). Their RRF scores then tie
	// and break by id descending: rust-threads was inserted later.
	want := []string{
		"go-for-pythonistas both 0.032522 1/2",
		"python-generators both 0.031514 2/5",
		"rust-threads both 0.031498 3/4",
		"go-worker-pool both 0.031498 4/3",
		"goroutines-for-asyncio-users semantic 0.016393 0/1",
	}
	if got := e.lines(t, b); !slices.Equal(got, want) {
		t.Fatalf("results\n got %q\nwant %q", got, want)
	}
	if !strings.Contains(raw, `"ranks":{"semantic":1}`) {
		t.Error("absent rank not omitted")
	}
	if in := e.prov.taken(); len(in) != 1 || in[0] != "search_query: concurrency for someone coming from Python" {
		t.Errorf("embedded %q", in)
	}

	// The kata object is the catalogue summary.
	sums, err := e.sums.Summaries(t.Context(), []uuid.UUID{e.ids["go-for-pythonistas"]})
	if err != nil {
		t.Fatal(err)
	}
	wantKata, _ := json.Marshal(sums[e.ids["go-for-pythonistas"]])
	if string(b.Results[0].Kata) != string(wantKata) {
		t.Errorf("kata\n got %s\nwant %s", b.Results[0].Kata, wantKata)
	}
}

func TestSearchForMe(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	if code, b, _ := e.do(t, nil, "GET", erikQ+"&forMe=true"); code != 401 || b.Error.Code != "unauthorized" {
		t.Fatalf("anonymous forMe: %d %+v", code, b.Error)
	}
	erik := e.user(t, "erik", identity.RoleUser)
	e.passed[erik.ID] = []uuid.UUID{e.ids["go-worker-pool"]}

	code, b, raw := e.do(t, erik, "GET", erikQ+"&forMe=true")
	if code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	for _, l := range e.lines(t, b) {
		if strings.HasPrefix(l, "go-worker-pool ") {
			t.Errorf("passed kata returned: %s", l)
		}
	}
	if len(b.Results) != 4 {
		t.Errorf("results %q", e.lines(t, b))
	}
	if q := e.qd.queries[0]; !strings.Contains(q, `"must_not":[{"has_id":["`+e.ids["go-worker-pool"].String()+`"]}]`) {
		t.Errorf("qdrant request without has_id: %s", q)
	}

	// Narrowed as in the worked example's step 4.
	_, b, _ = e.do(t, erik, "GET", erikQ+"&forMe=true&language=go&maxMinutes=50")
	want := []string{"go-for-pythonistas both 0.032522 1/2", "goroutines-for-asyncio-users semantic 0.016393 0/1"}
	if got := e.lines(t, b); !slices.Equal(got, want) {
		t.Errorf("narrowed\n got %q\nwant %q", got, want)
	}
}

func TestSearchSemanticOffAndUnavailable(t *testing.T) {
	t.Parallel()
	off := newSearchEnv(t, false)
	_, b, _ := off.do(t, nil, "GET", erikQ)
	if b.Semantic != "off" || len(b.Results) != 4 {
		t.Fatalf("off: %+v", b)
	}
	for i, r := range b.Results {
		if r.MatchedBy != "fulltext" || r.Ranks["fulltext"] != i+1 || math.Abs(r.Score-1/float64(61+i)) > 1e-9 {
			t.Errorf("off result %d: %s", i, off.lines(t, b)[i])
		}
	}

	e := newSearchEnv(t, true)
	e.prov.fail = 500
	code, b, _ := e.do(t, nil, "GET", erikQ)
	if code != 200 || b.Semantic != "unavailable" || len(b.Results) != 4 || b.Results[0].MatchedBy != "fulltext" {
		t.Fatalf("provider down: %d %+v", code, b)
	}

	// A missing collection is zero semantic hits, not a failure.
	e.prov.fail = 0
	e.qd.queryCode = 404
	if _, b, _ = e.do(t, nil, "GET", erikQ); b.Semantic != "used" || len(b.Results) != 4 {
		t.Fatalf("no collection: %+v", b)
	}
}

func TestSearchRecheckDropsStaleHits(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	draft := insertDraft(t, e.gdb, "erik", "secret")
	e.qd.order = append([]uuid.UUID{draft, newID(t)}, e.qd.order...)
	_, b, _ := e.do(t, nil, "GET", erikQ)
	if got := e.lines(t, b); len(got) != 5 || got[4] != "goroutines-for-asyncio-users semantic 0.016393 0/1" {
		t.Fatalf("stale hits not dropped before ranking: %q", got)
	}

	// Owner filter: unknown handle matches nothing (and skips Qdrant); handles are case-insensitive.
	n := len(e.qd.queries)
	if _, b, _ = e.do(t, nil, "GET", erikQ+"&owner=nobody"); len(b.Results) != 0 || len(e.qd.queries) != n {
		t.Errorf("unknown owner: %q, %d queries", e.lines(t, b), len(e.qd.queries)-n)
	}
	if _, b, _ = e.do(t, nil, "GET", erikQ+"&owner=BOB"); len(b.Results) != 1 {
		t.Errorf("owner BOB: %q", e.lines(t, b))
	}
	if _, b, _ = e.do(t, nil, "GET", erikQ+"&owner=katalog"); len(b.Results) != 1 {
		t.Errorf("owner katalog: %q", e.lines(t, b))
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	code, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?language=go&limit=2")
	if code != 200 || b.Semantic != "off" || len(b.Results) != 2 || strings.Contains(raw, "ranks") {
		t.Fatalf("%d %s", code, raw)
	}
	// newest first: the last two go katas inserted
	want := []string{"goroutines-for-asyncio-users filters 0.000000 0/0", "go-worker-pool filters 0.000000 0/0"}
	if got := e.lines(t, b); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, b, raw = e.do(t, nil, "GET", "/api/v1/search/katas?owner=nobody"); !strings.Contains(raw, `"results":[]`) {
		t.Errorf("results not []: %s", raw)
	}
}

func TestSearchBadRequest(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	for _, q := range []string{
		"q=" + strings.Repeat("x", 501), "difficulty=easy", "maxMinutes=0", "maxMinutes=x",
		"forMe=yes", "limit=51", "limit=0", "offset=501", "offset=-1", "offset=x", "sort=rating",
		"sort=title&q=x",
	} {
		if code, b, _ := e.do(t, nil, "GET", "/api/v1/search/katas?"+q); code != 400 || b.Error.Code != "bad_request" || b.Error.Message == "" {
			t.Errorf("%s: %d %+v", q[:min(len(q), 20)], code, b.Error)
		}
	}
}

func TestReindex(t *testing.T) {
	t.Parallel()
	const path = "/api/v1/admin/search/reindex"
	off := newSearchEnv(t, false)
	admin := off.user(t, "root", identity.RoleAdmin)
	if code, b, _ := off.do(t, admin, "POST", path); code != 409 || b.Error.Code != "semantic_search_off" {
		t.Errorf("off: %d %+v", code, b.Error)
	}

	e := newSearchEnv(t, true)
	admin = e.user(t, "root", identity.RoleAdmin)
	if code, _, _ := e.do(t, e.user(t, "erik", identity.RoleUser), "POST", path); code != 403 {
		t.Errorf("non-admin: %d", code)
	}
	if code, _, _ := e.do(t, nil, "POST", path); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
	if err := e.gdb.Exec(`INSERT INTO kata_embeddings (kata_id, collection, created_at, updated_at)
		VALUES (?, ?, now(), now())`, e.ids["go-worker-pool"], e.svc.Collection()).Error; err != nil {
		t.Fatal(err)
	}
	e.svc.ix.ensured.Store(true)

	// Qdrant failing: 503 and nothing deleted in Postgres.
	e.qd.delCode = 500
	if code, b, _ := e.do(t, admin, "POST", path); code != 503 || b.Error.Code != "search_unavailable" {
		t.Errorf("qdrant down: %d %+v", code, b.Error)
	}
	if len(embRows(t, e.gdb)) != 1 {
		t.Error("rows deleted although qdrant failed")
	}

	e.qd.delCode = 0
	code, _, raw := e.do(t, admin, "POST", path)
	if want := fmt.Sprintf(`{"collection":%q,"queued":5}`, e.svc.Collection()); code != 202 || strings.TrimSpace(raw) != want {
		t.Fatalf("%d %s, want %s", code, raw, want)
	}
	if !slices.Equal(e.qd.deleted, []string{e.svc.Collection()}) || len(embRows(t, e.gdb)) != 0 ||
		e.svc.ix.ensured.Load() || len(e.svc.ix.poke) != 1 {
		t.Errorf("deleted %v, rows %d, ensured %v, poked %d", e.qd.deleted, len(embRows(t, e.gdb)),
			e.svc.ix.ensured.Load(), len(e.svc.ix.poke))
	}
}

func TestSearchPagingWithSemantic(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	_, whole, raw := e.do(t, nil, "GET", erikQ+"&limit=6")
	// Full text matches 4 katas; the semantic list adds goroutines-for-asyncio-users.
	if whole.Total != 5 || len(whole.Results) != 5 || !strings.HasSuffix(strings.TrimSpace(raw), `"total":5,"nextOffset":null}`) {
		t.Fatalf("unpaged: %s", raw)
	}
	var paged []string
	for _, c := range []struct {
		offset string
		next   *int
	}{{"0", ptr(2)}, {"2", ptr(4)}, {"4", nil}, {"6", nil}} {
		code, b, raw := e.do(t, nil, "GET", erikQ+"&limit=2&offset="+c.offset)
		if code != 200 || b.Total != 5 || !intPtrEq(b.NextOffset, c.next) {
			t.Fatalf("offset %s: %d %s", c.offset, code, raw)
		}
		paged = append(paged, e.lines(t, b)...)
	}
	if want := e.lines(t, whole); !slices.Equal(paged, want) {
		t.Errorf("pages\n got %q\nwant %q", paged, want)
	}

	// Semantic unavailable: total is the full-text count.
	e.prov.fail = 500
	if _, b, raw := e.do(t, nil, "GET", erikQ+"&limit=2"); b.Semantic != "unavailable" || b.Total != 4 || !intPtrEq(b.NextOffset, ptr(2)) {
		t.Errorf("unavailable: %s", raw)
	}
}

func TestNextOffset(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		offset, limit, total int
		want                 *int
	}{
		{0, 20, 61, ptr(20)}, {40, 20, 61, ptr(60)}, {60, 20, 61, nil}, {200, 20, 61, nil},
		{480, 20, 700, ptr(500)}, {500, 50, 700, nil}, {460, 50, 700, nil}, {0, 5, 5, nil},
	} {
		if got := nextOffset(c.offset, c.limit, c.total); !intPtrEq(got, c.want) {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func ptr(n int) *int { return &n }

func intPtrEq(a, b *int) bool { return a == b || a != nil && b != nil && *a == *b }
