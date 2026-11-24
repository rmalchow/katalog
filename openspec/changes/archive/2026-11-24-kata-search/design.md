## Context

What exists when this change starts. F1–F3 and K1 are archived (specs in
`openspec/specs/{platform,identity,profiles,oauth,kata-manifest}`); three kata-library changes land
before this one, in this order: L1 `git-hosting`, L2 `kata-catalogue`, L3 `attempts-and-reviews`.

- **L2 `kata-catalogue`** (`openspec/changes/kata-catalogue/`, code in `backend/internal/katas/`).
  A kata is a repository of kind `kata` (`repositories` row: `owner_id`, NULL for the platform, shown
  as owner `katalog`; `name`; `visibility`) plus a `katas` row with the same id and a
  `latest_version_id`. Each published version is a `kata_versions` row with `major`, `minor`,
  `patch`, `commit_sha`, the manifest as `jsonb` (`manifest->>'title'`, `manifest->'languages'`, …),
  the resolved instructions and **`search_text`**, the output of K1's
  `(*manifest.Manifest).SearchText()`:

  ```
  Worker pool with channels
  Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled.
  Languages: go
  Topics: concurrency, channels, goroutines, context
  Difficulty: intermediate
  Build and run a small Go program with go run
  Start a goroutine and send and receive on a channel
  At most N jobs run at the same time
  Run starts a fixed number of worker goroutines and feeds them jobs over a channel, …
  Run never executes more than workers jobs at the same time, however many jobs it is given.
  …
  # Worker pool            ← the learner instructions (README.md), up to 256 KiB
  …
  ```

  Teacher instructions are not in it (hints and spoilers). Checks *are* in it, and checks are content
  (signed-in only, L2 Decision 9); L2 states that search must never return this text to anonymous
  callers as snippets. A kata without a published version is a private **draft**.
  Versions are synced from the repo's tags by `katas.Service.Sync`, which runs after every push to a
  kata repo (post-receive) and on `POST /api/v1/katas/{owner}/{name}/sync`; step 4 recomputes
  `latest_version_id` by semver precedence. The catalogue listing `GET /api/v1/katas` filters with
  `manifest->'languages' @> to_jsonb($1::text)` and friends, without indexes, and answers items
  ("summaries") of this shape:

  ```json
  {"id":"0193c2d8-…","owner":"katalog","name":"go-worker-pool","draft":false,
   "title":"Worker pool with channels","summary":"Process a batch of jobs …","license":"MIT",
   "languages":["go"],"tools":[],"topics":["concurrency","channels","goroutines","context"],
   "difficulty":"intermediate","estimatedMinutes":60,
   "latestVersion":{"version":"v1.0.0","commit":"d4e5f6a7…","publishedAt":"2026-11-25T09:31:12Z"}}
  ```

- **L3 `attempts-and-reviews`** (`openspec/changes/attempts-and-reviews/`, code in
  `backend/internal/attempts/`, migration `00007_attempts.sql`). An **attempt** is a learner's
  branch in their fork of a kata (an `attempts` row whose id is the fork's repository id, so the
  learner is `repositories.owner_id`), started at a version (`kata_id`, `kata_version_id`); a
  **submission** is an explicitly handed-in commit; **reviews** judge one submission. L3 stores the
  derived `attempts.status`, which is `passed` once the deciding review of any submission passed, and
  stays `passed`. This change does not redefine that; it asks L3's package for one answer
  (Decision 7).
- **API conventions** (`backend/internal/httpx`): JSON, camelCase, envelope
  `{"error":{"code","message"}}`, `httpx.Internal` for 500s. Requests carry an optional user
  (`identity.UserFrom(ctx)`); `identity.RequireUser` answers 401 `unauthorized`,
  `identity.RequireAdmin` 401/403. Bearer tokens need scope `katalog`.
- **Configuration** (`backend/internal/config`): `KATALOG_*` variables, empty means unset, every
  problem reported at once; optional features are on when their variables are set (git hosting:
  `KATALOG_GIT_INTERNAL_URL` + `KATALOG_INTERNAL_SECRET`, "must be set together").
- **Background work today**: none. The api is one `server.Run` call in `backend/cmd/api/main.go`.
- **Migrations**: `00001`–`00005` exist, L2 adds `00006_katas.sql`, L3 is expected to add `00007`.
  This change takes **`00008_search.sql`**; if L3 used a different number, take the next free one.
- **Development stack** (`development/docker-compose.yml`, run through `development/dev`): Postgres,
  Mailpit, Dex, api/mcp/git under air, Traefik. Data that must survive `down` and be easy to inspect
  is bind-mounted under `development/data/` (e.g. `./data/git`), and `dev`'s `prepare` pre-creates
  those directories as the developer so Docker does not create them root-owned.

Vocabulary, explained once (the proposal introduces full text and embeddings):

- **`tsvector` / `tsquery`**: Postgres's full-text types. `to_tsvector('english', 'Channels and
  goroutines')` is `'channel':1 'goroutin':3` (lexemes with positions; "and" is a stop word and
  dropped). A `tsquery` is a boolean expression over lexemes, e.g. `'concurr' | 'python'`. `@@`
  tests whether a vector matches a query. **Weights** A–D can be attached to lexemes
  (`setweight(…, 'A')`); `ts_rank` then scores A matches 1.0, B 0.4, C 0.2, D 0.1 by default.
- **GIN index**: a "generalised inverted index": for each lexeme, the list of rows containing it.
  It makes `search_tsv @@ query` an index lookup instead of a scan.
- **Generated column**: `… GENERATED ALWAYS AS (expression) STORED` makes Postgres compute and store
  the column on every insert and update; no application code and no trigger. The expression must be
  *immutable* (same input, same output, forever), which is why the text-search configuration is
  spelled out (`'english'::regconfig`) instead of taken from a session setting.
- **Qdrant collection, point, payload**: a collection is a set of vectors of one size and one distance
  function (here cosine); a point is one vector with an id (a UUID or an integer) and a payload (a JSON
  object Qdrant can filter on, with optional **payload indexes** to make those filters fast).
- **Cosine similarity**: how aligned two vectors are, from -1 to 1; Qdrant returns it as the score.
- **OpenAI-compatible embeddings endpoint**: `POST <base>/embeddings` with
  `{"model":"…","input":["text", …]}`, answered with `{"data":[{"index":0,"embedding":[0.012, …]}]}`.
  OpenAI defined it; Ollama (`http://ollama:11434/v1`), vLLM, LiteLLM, Mistral, Together and most
  hosted providers speak it.
- **Reciprocal Rank Fusion (RRF)**: a way to merge ranked lists: a document at rank *r* in a list
  gets `1/(k + r)` from that list (with a constant *k*, conventionally 60), and documents are sorted by
  the sum over all lists. Decision 4 computes it on a real example.
- **Outbox / work queue**: a table the request path writes to and a background worker reads from, so
  slow side effects (here: calling the embedding model) happen outside the request.

## Goals / Non-Goals

**Goals:**

- One endpoint that answers an agent's natural-language question with a short, well-ordered list of
  katas, combinable with exact filters and "not what I already passed".
- Full text alone is a complete, useful search: a self-hosted instance without Qdrant and without an
  embedding model loses nothing but the semantic half.
- The push path never waits for an embedding model or Qdrant, and nothing is lost when either is down:
  the index converges once they are back.
- Postgres is the source of truth; Qdrant can be dropped and rebuilt at any time.
- Swapping the embedding model (Ollama in development, a hosted model in the SaaS, another model next
  year) is configuration plus automatic re-embedding, not a migration.
- No new Go dependency.

**Non-Goals:**

- The MCP search tool and `katalog search` (L6 and the MCP change call this endpoint), the web UI's
  search page.
- Searching drafts, personas, workspaces or users. Search covers published katas.
- Snippets or highlighting (the search text contains gated content; see Decision 9).
- Ranking by stars, popularity, "official" marks or the learner's skill: those signals do not exist
  yet. "Build on open attempts" from the proposal (prefer katas that follow what the learner is doing)
  is deferred; this change only *excludes* passed katas.
- Paging through results. An agent asks again with other words or filters; Decision 8.
- Multilingual full text (per-kata text-search configuration). Decision 2.
- Deleting points for removed katas: katas cannot be deleted yet (L2); stale points are harmless
  anyway (Decision 5).

## Worked example: "concurrency for someone coming from Python"

The library holds five published katas (manifest excerpts):

| Kata | Title | Languages | Topics | Minutes |
|---|---|---|---|---|
| `bob/go-for-pythonistas` | Go for Python developers | go | syntax, errors, slices | 45 |
| `katalog/go-worker-pool` | Worker pool with channels | go | concurrency, channels, goroutines, context | 60 |
| `dave/python-generators` | Lazy pipelines with Python generators | python | generators, iterators | 30 |
| `carol/rust-threads` | Share work between threads in Rust | rust | concurrency, threads, ownership | 90 |
| `alice/goroutines-for-asyncio-users` | Goroutines for asyncio users | go | goroutines, select | 40 |

The last one's summary is "You know async/await and the event loop; build the same crawler with
goroutines and select." It never says "concurrency" or "Python".

Erik's AI tool, which knows Erik writes Python for a living, calls:

```
GET /api/v1/search/katas?q=concurrency%20for%20someone%20coming%20from%20Python
Authorization: Bearer katalog_oat_…
```

**1. Full text (Postgres).** The api turns `q` into an *any word* query (Decision 2): it keeps the
words, joins them with `|` and lets Postgres normalise them:

```sql
to_tsquery('english', 'concurrency | for | someone | coming | from | Python')
  -- = 'concurr' | 'someon' | 'come' | 'python'      ("for", "from" are stop words)
```

```sql
SELECT k.id, ts_rank(v.search_tsv, $1) AS rank
FROM katas k
JOIN kata_versions v ON v.id = k.latest_version_id
JOIN repositories r ON r.id = k.id
WHERE v.search_tsv @@ $1
ORDER BY rank DESC, k.id DESC
LIMIT 50;
```

| FT rank | Kata | `ts_rank` | Why |
|---|---|---|---|
| 1 | go-for-pythonistas | 0.61 | "Python" in the title (A) and summary (B) |
| 2 | python-generators | 0.55 | "Python" in the title (A) and languages (B) |
| 3 | go-worker-pool | 0.42 | "concurrency" in topics (B) and the README (D) |
| 4 | rust-threads | 0.30 | "concurrency" in topics (B) |
| – | goroutines-for-asyncio-users | – | none of the four lexemes |

(The `ts_rank` values are illustrative; only the order is used.)

**2. Semantic (Ollama + Qdrant).** The api embeds `search_query: concurrency for someone coming from
Python` (the `search_query: ` prefix is what `nomic-embed-text` expects, configured by
`KATALOG_EMBEDDINGS_QUERY_PREFIX`):

```
POST http://ollama:11434/v1/embeddings
{"model":"nomic-embed-text","input":["search_query: concurrency for someone coming from Python"]}
→ {"data":[{"index":0,"embedding":[0.0213,-0.0871, … 768 numbers …]}],"model":"nomic-embed-text"}
```

and asks Qdrant for the nearest katas in the model's collection (Decision 5 explains the name):

```
POST http://qdrant:6333/collections/katas_nomic_embed_text_5c1f0e2a/points/query
{"query":[0.0213,-0.0871,…],"limit":50}
→ {"result":{"points":[
     {"id":"0193d1aa-…","score":0.83},     goroutines-for-asyncio-users
     {"id":"0193c9f0-…","score":0.78},     go-for-pythonistas
     {"id":"0193c2d8-…","score":0.74},     go-worker-pool
     {"id":"0193cc31-…","score":0.69},     rust-threads
     {"id":"0193ca02-…","score":0.62}]},   python-generators
   "status":"ok"}
```

The ids are re-checked in Postgres (still published, still matching the filters; Decision 5), which
here keeps all five.

**3. Fusion (RRF, k = 60).**

| Kata | FT rank | Semantic rank | RRF score | `matchedBy` |
|---|---|---|---|---|
| go-for-pythonistas | 1 | 2 | 1/61 + 1/62 = 0.016393 + 0.016129 = **0.032522** | both |
| go-worker-pool | 3 | 3 | 1/63 + 1/63 = 0.015873 + 0.015873 = **0.031746** | both |
| python-generators | 2 | 5 | 1/62 + 1/65 = 0.016129 + 0.015385 = **0.031514** | both |
| rust-threads | 4 | 4 | 1/64 + 1/64 = 0.015625 + 0.015625 = **0.031250** | both |
| goroutines-for-asyncio-users | – | 1 | 1/61 = **0.016393** | semantic |

```json
{"results":[
  {"kata":{"id":"0193c9f0-…","owner":"bob","name":"go-for-pythonistas","draft":false,
           "title":"Go for Python developers","summary":"…","license":"MIT","languages":["go"],
           "tools":[],"topics":["syntax","errors","slices"],"difficulty":"beginner",
           "estimatedMinutes":45,"latestVersion":{"version":"v1.1.0","commit":"…","publishedAt":"…"}},
   "score":0.032522,"matchedBy":"both","ranks":{"fulltext":1,"semantic":2}},
  {"kata":{… "name":"go-worker-pool" …},"score":0.031746,"matchedBy":"both","ranks":{"fulltext":3,"semantic":3}},
  {"kata":{… "name":"python-generators" …},"score":0.031514,"matchedBy":"both","ranks":{"fulltext":2,"semantic":5}},
  {"kata":{… "name":"rust-threads" …},"score":0.03125,"matchedBy":"both","ranks":{"fulltext":4,"semantic":4}},
  {"kata":{… "name":"goroutines-for-asyncio-users" …},"score":0.016393,"matchedBy":"semantic","ranks":{"semantic":1}}],
 "semantic":"used"}
```

Two things to notice. Full text alone would never have shown the asyncio kata; semantic alone would
have put the Rust kata above the Python generators one. And RRF rewards agreement: the semantic
favourite, found by one list only, ends last of five (it is still in the answer, labelled
`semantic`, and the agent can read the summaries). Decision 4 discusses whether that is right.

**4. The same, narrowed and "for me".** Erik has passed `go-worker-pool` (per L3). His tool asks:

```
GET /api/v1/search/katas?q=concurrency%20for%20someone%20coming%20from%20Python&language=go&maxMinutes=50&forMe=true
```

Excluded before ranking: `go-worker-pool` (passed; also over 50 minutes), `python-generators` and
`rust-threads` (language). Postgres applies the filters in SQL; Qdrant gets them as a payload filter:

```json
{"query":[…],"limit":50,
 "filter":{"must":[{"key":"languages","match":{"value":"go"}},
                   {"key":"estimatedMinutes","range":{"lte":50}}],
           "must_not":[{"has_id":["0193c2d8-…"]}]}}
```

| Kata | FT rank | Semantic rank | RRF | `matchedBy` |
|---|---|---|---|---|
| go-for-pythonistas | 1 | 2 | 0.032522 | both |
| goroutines-for-asyncio-users | – | 1 | 0.016393 | semantic |

Ranks are positions *after* filtering, so a filtered-out kata never pushes the others down.

**5. Without embeddings.** On an instance with `KATALOG_EMBEDDINGS_URL` unset, the first request
answers the four full-text hits in FT order, each with `"matchedBy":"fulltext"`,
`"score"` = `1/(60+rank)` and `"ranks":{"fulltext":n}`, and `"semantic":"off"`. If Ollama is merely
down, the same comes back with `"semantic":"unavailable"` and a warning in the api log.

**6. How the asyncio kata got into Qdrant.** When Alice pushed its tag `v1.0.0`, the post-receive
sync (L2) inserted the version and moved `latest_version_id`; that is where the push path ends. Sync
then poked the indexer, a goroutine in the api, which found the kata in its work query (no
`kata_embeddings` row for the current collection), embedded `search_document: <search text>` and
upserted the point:

```
PUT http://qdrant:6333/collections/katas_nomic_embed_text_5c1f0e2a/points?wait=true
{"points":[{"id":"0193d1aa-…","vector":[…],
            "payload":{"versionId":"0193d1ab-…","ownerId":"0193a6f2-…","languages":["go"],"tools":[],
                       "topics":["goroutines","select"],"difficulty":"beginner","estimatedMinutes":40}}]}
```

then recorded `kata_embeddings(kata_id=0193d1aa-…, embedded_version_id=0193d1ab-…,
collection='katas_nomic_embed_text_5c1f0e2a')`. Had Ollama been down, the row would have recorded the
failure and a retry time instead, and Alice's push would not have noticed either way.

## Decisions

### 1. One endpoint, public, published katas only

`GET /api/v1/search/katas` in package `backend/internal/search`, mounted without `RequireUser`.

| Parameter | Meaning | Invalid → 400 `bad_request` |
|---|---|---|
| `q` | free text, trimmed; may be empty | more than 500 characters |
| `language`, `tool`, `topic` | the latest version's list contains the value (exact, like the catalogue) | – |
| `difficulty` | `beginner`, `intermediate`, `advanced` | anything else |
| `maxMinutes` | `estimatedMinutes` ≤ value | not an integer 1–10000 |
| `owner` | a handle (case-insensitive) or `katalog`; unknown → no results | – |
| `forMe` | `true` / `false` (default false); `true` needs a signed-in user, else 401 `unauthorized` | anything else |
| `limit` | 1–50, default 20 | out of range or not an integer |

Answer: `{"results":[{"kata":<catalogue summary>,"score":<float>,"matchedBy":"fulltext|semantic|both","ranks":{"fulltext":<n>,"semantic":<n>}}],"semantic":"used|off|unavailable"}`.
`results` is never `null`; `ranks` contains only the lists that found the kata.

- **Published only.** Drafts are invisible to everyone but their writers (L2), and a writer looking
  for their own draft uses the catalogue listing. Search never has to evaluate per-row permissions,
  which keeps both halves (SQL and Qdrant) simple.
- **Anonymous allowed**, like the catalogue: the results are exactly the catalogue's public metadata.
  `forMe` needs a user because it needs *whose* attempts.
- **Empty `q`.** Valid: the answer is the filter matches, newest kata first (the catalogue's order),
  with `"matchedBy":"filters"`, `"score":0`, no `ranks` and `"semantic":"off"`. This is the
  agent's "what next for me" without words: `?forMe=true&language=go&difficulty=beginner`. (A fourth
  `matchedBy` value instead of making `q` required: an agent should not have to invent words to use
  `forMe`, and the catalogue listing has no `forMe`.)
- **The `kata` object is the catalogue summary**, built by the same code (L2's builder, exported:
  task 4.2), so a client that renders catalogue cards renders search results unchanged.
- **`ranks` beside `score`.** The RRF score alone is opaque (0.0317 says nothing). The ranks say *why*
  a kata is where it is; an agent can, for instance, prefer `fulltext` hits when the user named a
  concrete technology.

Rejected: **a `q` parameter on `GET /api/v1/katas`.** The listing pages by key (`after`), orders by
newness and answers drafts to their writers; relevance ranking breaks all three. Two endpoints with
one summary type is cleaner. Rejected: **`POST` with a JSON body** (as some search APIs do for complex
filters): every parameter here is a scalar, GET is cacheable and easy to type into `curl`, and the
MCP tool maps parameters one to one. Rejected: **repeatable filters** (`language=go&language=rust`
meaning OR): nobody needs it yet; one value per filter, combined with AND, as in the catalogue.

### 2. Full text: a generated, weighted `tsvector` on `kata_versions`, queried as "any word"

```sql
ALTER TABLE kata_versions ADD COLUMN search_tsv tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, coalesce(manifest->>'title', '')), 'A') ||
    setweight(to_tsvector('english'::regconfig, coalesce(manifest->>'summary', '')), 'B') ||
    setweight(jsonb_to_tsvector('english'::regconfig,
        coalesce(manifest->'languages', '[]') || coalesce(manifest->'tools', '[]') || coalesce(manifest->'topics', '[]'),
        '["string"]'), 'B') ||
    setweight(to_tsvector('english'::regconfig, search_text), 'D')
) STORED;
CREATE INDEX kata_versions_search_tsv_idx ON kata_versions USING gin (search_tsv);
```

- **Weights.** Title A, summary and classification (languages, tools, topics) B, everything else
  (the whole search text, which repeats title and summary at D) D. A word in the title counts ten
  times a word deep in the README (`ts_rank` defaults: A 1.0, B 0.4, D 0.1).
- **Generated, not maintained.** Versions are immutable (L2), so the column is computed once on
  insert and never again; there is no code path that could forget to update it. `jsonb_to_tsvector`
  with the `["string"]` filter indexes the string values of the three arrays; it and `to_tsvector`
  with an explicit `regconfig` are immutable, which generated columns require. If a Postgres version
  ever refuses the expression, the fallback is the same expression in a `BEFORE INSERT` trigger.
- **On every version, index on all.** The GIN index covers old versions too; search joins through
  `katas.latest_version_id`, so only latest versions match. Indexing only latest versions (a partial
  index, or a column on `katas`) would need maintenance when the latest moves, for no measurable gain.
- **"Any word" queries.** `websearch_to_tsquery('english', q)`, the obvious choice, ANDs the words:
  `'concurr' & 'someon' & 'come' & 'python'`, which matches nothing in the worked example, and agents
  write exactly such sentences. So the api builds the query itself: split `q` into runs of Unicode
  letters and digits (`[\p{L}\p{N}]+`), keep at most 32, join with ` | `, and pass that string as a
  bound parameter to `to_tsquery('english', $1)`. Only letters, digits, spaces and `|` reach the
  parser, so no query syntax can be injected and no input can make `to_tsquery` fail; stop words
  become empty operands that Postgres drops. `ts_rank` still rewards katas matching *more* of the
  words, so "AND-like" results rise to the top anyway. A `q` with no letters or digits (`"!!"`) gives
  no full-text hits.
- **`english` for everyone.** Kata texts are mostly English, and stemming ("channels" = "channel")
  matters more than perfect handling of the odd German kata, which still matches on exact words.
  `// ponytail:` one text-search configuration; a manifest field for the text's language and a
  per-row `regconfig` is the upgrade if non-English katas become common.
- **Filters in the same SQL**, with L2's expressions: `v.manifest->'languages' @> to_jsonb($n::text)`
  (and `tools`, `topics`), `v.manifest->>'difficulty' = $n`,
  `(v.manifest->>'estimatedMinutes')::int <= $n`, `r.owner_id = $n` or `r.owner_id IS NULL` for
  `katalog`, `NOT (k.id = ANY($n))` for `forMe`. `// ponytail:` no jsonb index for the filters;
  they apply to the rows the GIN lookup found (or, with empty `q`, scan the published katas). Add a
  `jsonb_path_ops` GIN index on `manifest` when the catalogue reaches tens of thousands of katas.

Deviations (implementation):

- `filterSQL` also requires `r.visibility = 'signed_in'` besides `k.latest_version_id IS NOT NULL`,
  the same rule `katas.Service.Summaries` applies. Without it a kata could be ranked by full text
  and then dropped because it has no summary, leaving a shorter result list than `limit` allows.
- The exclusion and the recheck are written `k.id NOT IN ?` / `k.id IN ?` instead of `= ANY(?)`:
  gorm expands a slice bound to `?` into a list, so `ANY(?)` would not parse. An empty exclusion
  list adds no condition, because gorm would render `NOT IN (NULL)`, which matches nothing.
- The query is bound once, as `to_tsquery('english', ?) query` in the `FROM` clause, and reused by
  `@@` and `ts_rank`. `recheck` and `byFilters` return empty without querying when `NoMatch` is set,
  as `fullText` does.

Rejected: **`websearch_to_tsquery`** (AND semantics, above). Rejected: **trigram similarity**
(`pg_trgm`): good for typos in short strings, poor for ranking documents, and an extension to
install. Rejected: **BM25 in Qdrant** (sparse vectors, so Qdrant does both halves and its own
fusion): moves full text out of Postgres, makes Qdrant mandatory for the half that must work
without it, and needs a sparse model. Rejected: **`ts_rank_cd`** (cover density, rewards matched
words being close together): our queries are bags of words, not phrases.

### 3. Semantic: OpenAI-compatible embeddings, Qdrant over its REST API with `net/http`

**Embeddings client** (`backend/internal/search/embed.go`):
`Embed(ctx, inputs []string) ([][]float32, error)` posts `{"model":<KATALOG_EMBEDDINGS_MODEL>,"input":inputs}`
to `<KATALOG_EMBEDDINGS_URL>/embeddings`, with `Authorization: Bearer <KATALOG_EMBEDDINGS_API_KEY>`
when set, and returns `data[i].embedding` ordered by `data[i].index`. Errors: non-2xx (message
includes the status and at most 300 bytes of the body, so "model not found" from Ollama reaches the
log), wrong number of vectors, empty or differently sized vectors.

- **Prefixes.** Some models are trained with task prefixes and are measurably worse without them:
  `nomic-embed-text` wants `search_query: ` before queries and `search_document: ` before documents;
  OpenAI's models want none. Two optional variables, `KATALOG_EMBEDDINGS_QUERY_PREFIX` and
  `KATALOG_EMBEDDINGS_DOCUMENT_PREFIX` (default empty), are prepended verbatim. The development
  compose sets both for nomic.
- **Document length.** The document is the prefix plus the search text cut to its first 8000 bytes
  (at a UTF-8 boundary). Title and summary come first in `SearchText()`, so they always survive.
  `// ponytail:` a byte cap instead of a tokenizer; 8000 bytes ≈ 2000 tokens fits Ollama's default
  context and every hosted model. Chunking long READMEs into several vectors per kata is the upgrade
  if long katas turn out under-ranked.
- **Dimensions are discovered**: the length of the first vector the model returns becomes the
  collection's size. Rejected: `KATALOG_EMBEDDINGS_DIMENSIONS`. A wrong value would only cause
  errors; the model knows its size. OpenAI's optional `dimensions` request field (shortened vectors)
  is model-specific and nobody needs it.

**Qdrant client** (`backend/internal/search/qdrant.go`), five calls, JSON over `net/http`, header
`api-key: <KATALOG_QDRANT_API_KEY>` when set, 10 s timeout:

| Call | Request | Used by |
|---|---|---|
| collection exists | `GET /collections/{c}` → 200 / 404 | indexer start |
| create collection | `PUT /collections/{c}` `{"vectors":{"size":768,"distance":"Cosine"}}` (409 "already exists" counts as success), then `PUT /collections/{c}/index?wait=true` `{"field_name":…,"field_schema":"keyword"\|"integer"}` for `ownerId`, `languages`, `tools`, `topics`, `difficulty` (keyword) and `estimatedMinutes` (integer) | indexer, first upsert |
| upsert | `PUT /collections/{c}/points?wait=true` `{"points":[{"id","vector","payload"}]}` | indexer |
| query | `POST /collections/{c}/points/query` `{"query":[…],"limit":50,"filter":{…}}` → `result.points[].{id,score}` | search |
| delete collection | `DELETE /collections/{c}` (404 counts as success) | reindex |

Why REST with `net/http` rather than the official Go client (`github.com/qdrant/go-client`):

- The official client is **gRPC only**: it brings `google.golang.org/grpc`, `protobuf` and their
  transitive tree (a dozen modules) into a module that today has nine direct dependencies, for five
  calls with small JSON bodies.
- REST is what `curl` and Qdrant's web UI speak, so a failing call can be reproduced by hand, and the
  test fake is an `httptest.Server` with five handlers. A gRPC fake needs generated stubs or a real
  Qdrant.
- Performance is irrelevant at this size: one query per search, one upsert per published version.
- The REST API is versioned and stable (`/points/query` since v1.10; the older `/points/search`
  remains). If the JSON shapes ever drift, there are five structs to fix.

Rejected: **pgvector** (vectors in a Postgres column). The foundation proposal chose Qdrant and
recorded no reason; one that holds here: semantic search is *optional*, and keeping it in a separate
service means a self-hosted instance without embeddings needs no extension in its Postgres, and an
operator can size, back up and drop the vector store independently. The cost is one more service when
semantic search is on. Rejected: **running the embedding model in the api** (ONNX runtime or similar
in Go): cgo, large binaries, and the SaaS wants a hosted model anyway. Rejected: **provider-specific
clients** (Ollama's native `/api/embed`, OpenAI SDK): one protocol covers both and everything else.

### 4. Merging: Reciprocal Rank Fusion with k = 60

`score(kata) = Σ over lists containing it of 1 / (60 + rank)`; sort by score descending, ties by kata
id descending (newer first). Each list contributes at most 50 candidates; the top `limit` are
returned. `matchedBy` is `both` when both lists contain the kata, else the one that does. Pure
function in `backend/internal/search/fusion.go`, tested on the worked example's numbers.

Why rank-based: `ts_rank` (0 to unbounded, depends on document length and weights) and cosine
similarity (here 0.6–0.85 for anything vaguely related, model-dependent) live on scales that cannot
be compared, and both drift with the corpus and the model. RRF only uses order, needs no tuning per
model, and is what Elasticsearch, OpenSearch, Azure AI Search and Qdrant's own hybrid queries use by
default. `k = 60` is the value from the original paper (Cormack et al., 2009) and the common default;
it damps the difference between rank 1 and rank 2 so that agreement between lists matters more than
one list's favourite.

That damping is visible in the worked example: the semantic favourite found by one list only lands
below four katas both lists found. For agent-facing search this is acceptable: the agent sees all
of them with their summaries and `matchedBy`, and katas both methods agree on are the safer
suggestions. `// ponytail:` fixed k and equal weight for both lists; per-list weights
(`w / (k + rank)`) are the knob if real queries show semantic hits buried too deep.

Without semantic results (embeddings off, unavailable, or no Qdrant hits), RRF over one list keeps
that list's order, so the full-text-only answer is simply the full-text order, with scores
`1/(60+rank)`. One code path for every case.

Rejected: **score normalisation** (min-max scale each list to 0–1, then a weighted sum): depends on
the score distribution of each query, so the same kata scores differently depending on what else
matched; needs a weight tuned per model. Rejected: **semantic first, full text as tie-breaker** or
the reverse: either loses the other method's unique finds. Rejected: **re-ranking with a
cross-encoder or an LLM**: another model, latency and cost; the agent calling us *is* an LLM and
re-ranks five summaries for free.

### 5. Qdrant layout: one collection per embedding model, one point per kata

- **Collection name** `katas_<slug>_<hash>`: `<slug>` is the model name lowercased with every run
  of characters outside `[a-z0-9]` replaced by `_` and cut to 40 characters (`nomic-embed-text` →
  `nomic_embed_text`, `text-embedding-3-small` → `text_embedding_3_small`); `<hash>` is the first
  8 hex characters of SHA-256 of `model + "\n" + documentPrefix`. The slug makes the name readable in
  Qdrant's UI; the hash keeps `nomic-embed-text` and `nomic-embed-text:latest` apart and changes when
  the document prefix changes (which changes every vector). The query prefix is not part of it: it
  does not change stored vectors.
- **Model change re-embeds by itself.** A new model gives a new name, the new collection is empty,
  and the indexer's work query (Decision 6) finds every published kata not yet embedded *into that
  collection*. Search uses the new collection immediately; katas not yet re-embedded have no semantic
  hits for a while and are still found by full text. The old collection stays in Qdrant untouched
  (switching back is instant); `// ponytail:` old collections are not garbage-collected; an operator
  deletes them by name in Qdrant's UI.
- **Point id = kata id** (a UUID, which Qdrant accepts as a point id). One point per kata, holding its
  *latest* version: search results are katas, and an upsert of a new version replaces the old point.
- **Payload**: `versionId` (which version the vector is of, for debugging), `ownerId` (the owner's
  user id, or `katalog` for the platform: ids, not handles, because handles can be renamed),
  `languages`, `tools`, `topics`, `difficulty`, `estimatedMinutes`, all from the latest version's
  manifest. Filters translate one to one: `language=go` → `{"key":"languages","match":{"value":"go"}}`
  (matches when the array contains the value), `maxMinutes=50` →
  `{"key":"estimatedMinutes","range":{"lte":50}}`, `forMe` → `"must_not":[{"has_id":[…]}]`.
- **Postgres has the last word.** The semantic candidate ids are re-checked with the same filter SQL
  as full text (`k.id = ANY($ids)` instead of `@@`), and only survivors are ranked. A payload that is
  momentarily stale (version just published, not yet re-embedded), a point of a kata that no longer
  qualifies, or a point left over from anything else can therefore never produce a wrong result; at
  worst a kata misses its semantic hit until the indexer catches up. The payload filters exist so that
  a selective filter (`language=rust` in a library that is 90 % Go) still yields 50 relevant
  candidates instead of 50 Go katas that Postgres then discards.

Rejected: **one point per version**: search answers katas, so the query would need grouping, and old
versions' vectors are dead weight. Rejected: **a fixed collection name plus a stored "model" field
per point**: a model change would mix vectors from two models in one collection (meaningless
distances) until the re-embed finished, and a different vector size would not even fit. Rejected:
**storing the vector in Postgres too** (to rebuild Qdrant without calling the model): doubles storage
for a rebuild that costs a few seconds per hundred katas with a local model.

### 6. Indexing: a level-triggered worker in the api, `kata_embeddings` as its queue

```sql
CREATE TABLE kata_embeddings (
    kata_id             uuid        PRIMARY KEY REFERENCES katas (id) ON DELETE CASCADE,
    embedded_version_id uuid        REFERENCES kata_versions (id) ON DELETE SET NULL,
    collection          text,
    failures            integer     NOT NULL DEFAULT 0,
    retry_after         timestamptz,
    last_error          text,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL
);
```

One row per kata that the worker has touched: which version is embedded into which collection, and
the retry state. The **work** is not stored as events; it is *computed*: every published kata whose
row is missing, or whose embedded version is not the latest, or whose collection is not the current
one, and that is not waiting for a retry:

```sql
SELECT k.id AS kata_id, k.latest_version_id AS version_id
FROM katas k
LEFT JOIN kata_embeddings e ON e.kata_id = k.id
WHERE k.latest_version_id IS NOT NULL
  AND (e.kata_id IS NULL
       OR e.embedded_version_id IS DISTINCT FROM k.latest_version_id
       OR e.collection IS DISTINCT FROM $1)
  AND (e.retry_after IS NULL OR e.retry_after <= now())
ORDER BY k.id
LIMIT 16;
```

For each candidate the worker **claims** it with a lease (so two api replicas never embed the same
kata at once, and a crashed worker's claim expires):

```sql
INSERT INTO kata_embeddings (kata_id, retry_after, created_at, updated_at)
VALUES ($1, now() + interval '5 minutes', now(), now())
ON CONFLICT (kata_id) DO UPDATE SET retry_after = EXCLUDED.retry_after, updated_at = now()
  WHERE kata_embeddings.retry_after IS NULL OR kata_embeddings.retry_after <= now()
RETURNING kata_id;          -- no row: another worker holds it, skip
```

then loads the version's `search_text`, manifest and the repo's owner, embeds, ensures the
collection exists (creating it with the discovered size and the payload indexes on first use;
remembered in memory, forgotten on a 404 from Qdrant), upserts the point, and records the outcome:

```sql
-- success
UPDATE kata_embeddings SET embedded_version_id = $2, collection = $3, failures = 0,
       retry_after = NULL, last_error = NULL, updated_at = now() WHERE kata_id = $1;
-- failure: back-off 30 s, 1 min, 2 min, … capped at 1 h
UPDATE kata_embeddings SET failures = failures + 1,
       retry_after = now() + least(interval '1 hour', interval '30 seconds' * power(2, failures)),
       last_error = left($2, 1000), updated_at = now() WHERE kata_id = $1;
```

If the latest version moved while the worker was embedding, it records the version it embedded; the
next pass sees the mismatch and embeds again. Correct without any locking of `katas`.

**When it runs.** One goroutine, started in `main.go` when semantic search is configured:

1. At start: if the current collection does not exist in Qdrant (fresh Qdrant, wiped volume),
   `DELETE FROM kata_embeddings WHERE collection = $1`, so the work query re-embeds everything. If
   Qdrant is unreachable, log and carry on (the passes will fail and back off).
2. A pass: run the work query, process the batch one kata at a time; if the batch was full, run
   another pass immediately.
3. Then wait for a **poke** or 30 seconds, whichever comes first.

The poke is a non-blocking send on a channel of capacity 1 (`Poke()`), called through a new L2 hook:
`katas.Service.OnVersionsAdded(func(ctx context.Context, kataID uuid.UUID))`, invoked by `Sync` after
step 4 when it inserted at least one version. On the push path that costs one channel send. The
30-second tick covers everything a poke cannot: retries coming due, a push handled by another api
replica, a poke lost while a pass was running.

**What "never waits" means here.** The post-receive request ends after Postgres writes and a channel
send. The embedding call (tens of milliseconds with a warm local model, seconds on a cold start or a
remote provider) happens in the worker. If Ollama is down for an hour, pushes, catalogue and full-text
search work normally; the new katas' rows accumulate failures and back off; within a minute of
Ollama coming back the next due retry succeeds.

`// ponytail:` one kata per embeddings request and one goroutine. Batching inputs (the endpoint
accepts arrays) is the upgrade if a reindex of thousands of katas against a remote provider is too
slow.

Rejected: **an event outbox** (`search_outbox(id, kata_id, created_at)` rows written by `Sync`, deleted
when processed). It looks simpler but is not: duplicate events need deduplication; a model change
needs a backfill job that writes an event per kata; a lost or failed event needs its own retry
columns; and "is the index complete?" cannot be answered from it. The level-triggered query answers
all of those from state that must exist anyway. Rejected: **embedding inside `Sync`** (synchronously
on post-receive): couples push latency and success to the model provider, exactly what the goal
forbids. Rejected: **a separate indexer binary**: another deployment and another set of credentials
for one goroutine's worth of work; the api already has the database and the config. Rejected:
**Postgres `LISTEN/NOTIFY` for the poke**: needs a dedicated connection outside GORM's pool and only
helps multi-replica setups, where the 30-second tick is good enough. Rejected: **advisory locks or
`SELECT … FOR UPDATE SKIP LOCKED` on `katas`**: a row lock held during an HTTP call to the model would
block `Sync`'s `UPDATE katas` and so the push path; the lease touches only `kata_embeddings`.

Deviations (implementation): the start check is its own method `start(ctx)`, called first by
`run`, so it can be tested without the loop. `ensured` is an `atomic.Bool`, not a plain `bool`:
`Reindex` resets it from a request goroutine while the worker goroutine reads it, which the race
detector reports as a data race. The indexer has no constructor; `search.New` builds it.

### 7. "For me": exclude passed katas, through one function from L3

`forMe=true` needs the ids of the katas the requester has passed. *Passed* is L3's concept (which
reviews count, whether at any version, what a human review overrides), so search does not query L3's
tables. It depends on one method:

```go
// in backend/internal/search
type PassedKatas interface {
    PassedKataIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}
```

satisfied by L3's attempts service (`backend/internal/attempts`). If L3 does not already have it,
task 9.1 adds it there, one query over L3's stored status plus a test:

```sql
SELECT DISTINCT a.kata_id FROM attempts a JOIN repositories r ON r.id = a.id
WHERE r.owner_id = $1 AND a.status = 'passed';
``` The list is
passed to SQL as `NOT (k.id = ANY($n))` and to Qdrant as `must_not` / `has_id`, so excluded katas
never take a rank.

- **At any version.** Having passed `v1.0.0` excludes the kata even when `v1.1.0` exists. A patch
  release is not a new lesson; an agent that wants re-takes can omit `forMe`.
- **Open attempts are not excluded.** The proposal also says search "can build on" open attempts;
  excluding them would hide the kata a learner is stuck on, and preferring follow-ups needs a notion of
  "follows" that does not exist yet. Deferred.

Why an interface and not a join on L3's tables: L3's schema is not written yet, and this way the
rule for "passed" lives in exactly one package. Why not a `forMe`-specific endpoint in L3 that search
calls over HTTP: same process, same database; a Go interface is the seam.

### 8. No paging; a `limit` up to 50

Agents read the first handful of results; a person scanning the web UI reads a page. RRF scores
change whenever a kata is published or re-embedded, so offset paging would duplicate and skip, and
key paging over a fused score needs the whole fused list per page. Each source contributes at most 50
candidates, so `limit` is capped at 50 and the answer is complete for that request. `// ponytail:`
no paging; if the web UI needs "more results", raise the candidate depth and page within one fused
list by offset, accepting drift.

### 9. What is returned, and the search text's gated content

Results contain only the catalogue summary (public metadata, L2 Decision 9), the score, `matchedBy`
and ranks. No snippets, highlights or matched words: the search text includes checks and learner
instructions, which anonymous callers may not read.

A residual leak is accepted and recorded: an anonymous caller can learn *that* a kata's gated text
contains a word (the kata matches `q=mutex` while its public metadata never says "mutex"). This
reveals vocabulary, not content, and the same text is one free sign-up away. Rejected: **indexing
only public fields for anonymous callers** (two `tsvector` columns and two Qdrant vectors per kata):
doubles the index for a leak of single words. Rejected: **search for signed-in users only**: the
catalogue is public by design, and a search box that only works after sign-in hides the library from
the people deciding whether to join.

### 10. Configuration

On `config.API`, a `Search` struct:

| Variable | Field | Rule |
|---|---|---|
| `KATALOG_EMBEDDINGS_URL` | `EmbeddingsURL` | http(s) URL, trailing `/` trimmed; the base, e.g. `http://ollama:11434/v1` or `https://api.openai.com/v1`; **set → semantic search on** |
| `KATALOG_EMBEDDINGS_MODEL` | `EmbeddingsModel` | required when the URL is set |
| `KATALOG_EMBEDDINGS_API_KEY` | `EmbeddingsAPIKey` | optional; sent as `Authorization: Bearer` |
| `KATALOG_EMBEDDINGS_QUERY_PREFIX` | `QueryPrefix` | optional, verbatim (keep trailing spaces) |
| `KATALOG_EMBEDDINGS_DOCUMENT_PREFIX` | `DocumentPrefix` | optional, verbatim |
| `KATALOG_QDRANT_URL` | `QdrantURL` | http(s) URL, trailing `/` trimmed; required when the embeddings URL is set |
| `KATALOG_QDRANT_API_KEY` | `QdrantAPIKey` | optional; sent as `api-key` header (Qdrant Cloud) |

Errors (collected like every other): `KATALOG_EMBEDDINGS_MODEL is required when KATALOG_EMBEDDINGS_URL is set`,
`KATALOG_QDRANT_URL is required when KATALOG_EMBEDDINGS_URL is set`, and
`KATALOG_QDRANT_URL is set but KATALOG_EMBEDDINGS_URL is not` (a Qdrant without embeddings is a
misconfiguration, not a feature). `Search.Enabled()` is `EmbeddingsURL != ""`. Startup logs
`semantic search enabled=… model=… collection=…`, or a warning when off, like git hosting.

There is no profile default: neither profile implies a provider. The SaaS sets the variables in its
deployment; a self-hosted instance runs full text only unless the operator adds Ollama and Qdrant.

**Readiness** (`/readyz`) stays database-only: semantic search degrades, it does not make the api
unready. Rejected: Qdrant in `/readyz`: an orchestrator would restart a healthy api because an
optional dependency is down.

### 11. Admin reindex

`POST /api/v1/admin/search/reindex` (`identity.RequireAdmin`, no body): delete the current collection
in Qdrant (404 is fine), `DELETE FROM kata_embeddings`, forget the "collection exists" memory, poke
the worker, answer **202** `{"queued":<number of published katas>,"collection":"katas_…"}`. With
semantic search off: **409** `semantic_search_off`. Qdrant unreachable: **503**
`search_unavailable` and nothing deleted in Postgres.

For: a Qdrant restored from an old snapshot (state says "embedded", Qdrant disagrees), a suspicion
of drift, or after changing something the collection name does not capture (a provider silently
updating a model behind the same name). A wiped Qdrant is already handled at start (Decision 6).

Rejected: **per-kata reindex**: the worker already heals single katas. Rejected: **a status endpoint**
(pending count, last errors) in this change: the log has each failure, and `development/dev psql`
shows `kata_embeddings`; add it when the admin UI wants a search page.

### 12. Code layout

```
backend/internal/search/
  params.go      query parameters → Params, validation (400 messages); resolved filter → Qdrant filter JSON
  fulltext.go    anyWordQuery(q), filter SQL, fullText(...), recheck(...), byFilters(...)
  embed.go       embeddings client
  qdrant.go      Qdrant client (5 calls)
  collection.go  collection name from model + document prefix
  fusion.go      RRF merge
  indexer.go     worker: Run(ctx), Poke(), pass, claim, record
  service.go     Service{...}, New, Search(ctx, user, Params) (Response, error), Reindex
  handlers.go    HTTP handlers
  routes.go      Mount(api, s)
```

`Service` holds the DB, an optional semantic part (`nil` when off: embedder, Qdrant client,
collection name, prefixes), the `PassedKatas` dependency and the indexer. The query path is
sequential: resolve owner and exclusions → full text → semantic (3 s budget for embed plus query; on
error log a warning and continue with `"semantic":"unavailable"`) → recheck → fuse → load summaries
for the top `limit` ids in one query → answer in fused order. `// ponytail:` full text and semantic
run one after the other; full text takes milliseconds, so running them concurrently would save almost
nothing.

Deviations (implementation):

- `searchKatas` and `reindex` are unexported methods on `*search.Service` (identity's style), not on a
  separate `Handlers` struct as in L2: the exported `Search` and `Reindex` don't clash with them.
- The recheck of semantic hits runs inside the 3-second semantic budget, so a recheck failure marks
  `semantic` `unavailable` like any other semantic error, instead of failing the request with 500.
- With an unknown `owner` handle (`NoMatch`) Qdrant is not queried at all; nothing can match, and
  `semantic` still reports `used`.

### 13. Development stack

```yaml
  # Vector database for semantic search; data in development/data/qdrant/.
  qdrant:
    image: qdrant/qdrant:v1.15.5            # verify the tag; any v1.10+ has /points/query
    user: "${DEV_UID}:${DEV_GID}"
    environment:
      QDRANT__STORAGE__STORAGE_PATH: /qdrant/storage
      QDRANT__STORAGE__SNAPSHOTS_PATH: /qdrant/storage/snapshots
      QDRANT__TELEMETRY_DISABLED: "true"
    ports: ["127.0.0.1:${DEV_QDRANT_PORT:-8283}:6333"]
    volumes: ["./data/qdrant:/qdrant/storage"]
    restart: unless-stopped

  # Embedding model server (OpenAI-compatible /v1/embeddings); models in development/data/ollama/.
  ollama:
    image: ollama/ollama:0.12.6             # verify the tag
    user: "${DEV_UID}:${DEV_GID}"
    environment:
      HOME: /tmp
      OLLAMA_MODELS: /models
    ports: ["127.0.0.1:${DEV_OLLAMA_PORT:-8284}:11434"]
    volumes: ["./data/ollama:/models"]
    healthcheck: {test: ["CMD", "ollama", "list"], interval: 10s, timeout: 5s, retries: 30}
    restart: unless-stopped

  # Downloads the embedding model once; a no-op when it is already in data/ollama.
  ollama-pull:
    image: ollama/ollama:0.12.6
    user: "${DEV_UID}:${DEV_GID}"
    environment: {HOME: /tmp, OLLAMA_HOST: "http://ollama:11434"}
    entrypoint: ["ollama", "pull", "nomic-embed-text"]
    restart: "no"
    depends_on: {ollama: {condition: service_healthy}}
```

and the api gains:

```yaml
      KATALOG_EMBEDDINGS_URL: http://ollama:11434/v1
      KATALOG_EMBEDDINGS_MODEL: nomic-embed-text
      KATALOG_EMBEDDINGS_QUERY_PREFIX: "search_query: "
      KATALOG_EMBEDDINGS_DOCUMENT_PREFIX: "search_document: "
      KATALOG_QDRANT_URL: http://qdrant:6333
```

with no `depends_on` on either (the api must start and serve without them; the worker retries).

- **Bind mounts owned by the developer.** `dev`'s `prepare` creates `development/data/qdrant` and
  `development/data/ollama` like `data/git`; the containers run as `DEV_UID:DEV_GID`, so nothing
  root-owned appears in the working tree. Qdrant's snapshot path is moved into the mounted storage
  because the image's default (`/qdrant/snapshots`) is not writable for that user; Ollama's `HOME`
  points at `/tmp` for the same reason (it writes a key pair there) and `OLLAMA_MODELS` at the mount.
- **The model is pulled by a one-shot service**, so `dev up` downloads it the first time (≈ 274 MB)
  and finds it on disk afterwards. Until the pull completes, embedding calls fail with "model not
  found" and the worker backs off, which is exactly the production failure path.
- **No Traefik routes and no `.env` secrets**: both are internal; the host ports are for poking at
  them (`curl 127.0.0.1:8283/collections`, Qdrant's UI at `http://127.0.0.1:8283/dashboard`).
- **`dev test` uses neither**: tests use `httptest` fakes for both (Decision 14). CI needs no Qdrant
  and no model.

`nomic-embed-text` because it is small (137 M parameters, 768 dimensions), fast on a laptop CPU,
English-first with good retrieval benchmarks, Apache-2.0, and in Ollama's library. Rejected:
`mxbai-embed-large` (1024 dimensions, 3× the size, marginally better), `all-minilm` (tiny, noticeably
worse on longer texts). The choice is one line of compose.

Rejected: **Qdrant and Ollama under a compose profile** (started only on demand): semantic search is
part of what this stack is for, and a developer should see the real thing by default. Someone short on
disk or CPU can `dev up` with a subset of services; the api copes.

Deviation (implementation): the pinned tags, checked by pulling them, are `qdrant/qdrant:v1.20.2`
and `ollama/ollama:0.40.18` (the newest stable tags on Docker Hub), not the placeholders above. The
host ports default in compose (`${DEV_QDRANT_PORT:-8283}`, `${DEV_OLLAMA_PORT:-8284}`) like the others.

### 14. Testing

- **`fusion_test.go`** (pure): the worked example's lists produce the table's order, scores (to 6
  decimals), `matchedBy` and ranks; one list only keeps its order; empty inputs give an empty list
  (not `nil`); ties break by id descending; truncation to `limit`.
- **`params_test.go`** (pure): defaults; every 400 case of Decision 1; `forMe` parsing; the Qdrant
  filter built from `language=go&maxMinutes=50`, an owner id and one excluded id equals the JSON of the
  worked example (no filter at all when nothing is set; `katalog` as `ownerId` for the platform).
- **`collection_test.go`**: `nomic-embed-text` → `katas_nomic_embed_text_<8 hex>`; a different
  document prefix changes the hash; the query prefix does not exist as an input; long names cut at 40.
- **`fulltext_test.go`** (pure part): `anyWordQuery("concurrency for someone coming from Python")` =
  `concurrency | for | someone | coming | from | Python`; punctuation, quotes, `&`, `!`, `:*` and
  backslashes never survive; 40 words → 32; `"!!"` → empty.
- **`embed_test.go`** (`httptest` fake provider): request body and path, bearer only when a key is set,
  vectors ordered by `index` even when the fake answers out of order, non-2xx error carries status and
  body excerpt, count mismatch and ragged vectors are errors.
- **`qdrant_test.go`** (`httptest` fake Qdrant): each call's method, path and body; `api-key` header
  only when set; 409 on create and 404 on delete are success; query decodes ids and scores and sends
  the filter it is given verbatim.
- **`fulltext_integration_test.go`** (`dbtest`; inserts `repositories`, `katas`, `kata_versions` rows
  directly with manifests modelled on the five worked-example katas): the any-word query finds the four
  full-text hits and not the asyncio kata; a title match outranks a README-only match; only latest
  versions match (an old version mentioning "python" does not make its kata match); drafts never match;
  each filter; owner `katalog` and by handle; exclusion list; empty `q` orders newest first; the
  migration's generated column is filled on insert.
- **`indexer_test.go`** (`dbtest` + fake provider + fake Qdrant): one pass embeds every published kata
  with the document prefix and an 8000-byte cap, creates the collection with the discovered size and the
  payload indexes once, upserts points with id = kata id and the payload of Decision 5, and records rows;
  a second pass does nothing; a new latest version is re-embedded; a changed model embeds everything into
  the new collection; provider failure records `failures = 1`, `last_error` and `retry_after` ≈ now + 30 s,
  and the kata is not picked again before then; a held lease is skipped; a missing collection at start
  clears that collection's rows; `Poke` never blocks.
- **`handlers_test.go`** (`dbtest` + fakes, the handler wrapped with `identity.WithUser` where needed):
  the worked example end to end with the fake Qdrant returning the table's order: response order,
  scores, `matchedBy`, ranks, `"semantic":"used"`, summary fields equal L2's builder's; semantic off →
  `"semantic":"off"` and `fulltext` only; fake provider failing → `"unavailable"`, still 200; a semantic
  hit failing the Postgres recheck is dropped; `forMe` anonymous → 401; `forMe` with a fake
  `PassedKatas` excludes that kata from both sources (and the Qdrant request carries `has_id`);
  every 400; reindex: non-admin 403, off 409, success 202 with the count, the collection deleted and
  `kata_embeddings` empty.
- **`config_test.go`**: the three error cases of Decision 10; all set → fields filled, URLs trimmed,
  prefixes kept verbatim; nothing set → `Enabled()` false.
- **`katas` hook**: `Sync` calls registered `OnVersionsAdded` functions once when it inserted versions
  and not at all on an idempotent second run.

Deviation (implementation, tests): the worked-example test in `handlers_test.go` asserts the order
Postgres actually produces with the fixtures' READMEs (`pythonistas`, `generators`, then
`rust-threads` and `go-worker-pool` tied and broken by id, `asyncio` last via semantic only), not the
illustrative `ts_rank` order of the table above. The narrowed step (language and minutes) matches the
table exactly.

## Risks / Trade-offs

- **[Semantic quality depends on the model]** → the model is configuration; RRF limits damage
  because a kata ranked high by semantics alone still competes with full-text agreement. Prefixes are
  configurable because nomic-style models need them.
- **[Index lag after a publish]** → seconds normally (poke); up to the back-off while the provider is
  down. Full text is synchronous (generated column), so a new kata is always findable by its words
  immediately.
- **[Model change leaves semantic search thin for a while]** → full text still finds everything;
  the worker processes 16 katas per pass back to back, so a few hundred katas re-embed in minutes with
  a local model.
- **[Stale or orphan points in Qdrant]** → harmless by construction: every semantic hit is re-checked
  in Postgres (Decision 5).
- **[Gated words are discoverable by search]** → accepted (Decision 9); no snippets.
- **[Qdrant query or embedding latency]** → 3 s budget at query time, then degrade to full text.
- **[A hosted provider gets every kata's search text]** → it is text authors publish to all
  signed-in users anyway; operators choose the provider, and self-hosters can stay local or off.
- **[Generated column expression rejected by a Postgres build]** → fallback trigger (Decision 2); the
  integration test catches it in CI.
- **[Two replicas, one model provider]** → the lease prevents double work; the tick bounds the delay
  for pushes handled by the other replica.

## Migration Plan

Additive. `00008_search.sql` adds the generated column (a one-time rewrite of `kata_versions`, small
at this stage), its GIN index and `kata_embeddings`. Deploy the api; with no search variables set,
full text works at once. To turn on semantic search, set the embeddings and Qdrant variables and
restart: the worker finds every published kata missing from the new collection and embeds them.
Rollback: unset the variables (semantic off), or goose down `00008` (drops the column, index and table;
the Qdrant collection can be deleted by hand).

## Open Questions

None blocking. Decided here for the owner's review: any-word full-text queries; RRF with k = 60 and
equal weights; one Qdrant collection per model + document prefix, re-embedding automatically; Qdrant
over REST with `net/http`; dimensions discovered; `forMe` excludes passed katas at any version and
keeps open attempts; empty `q` allowed (`matchedBy: "filters"`); no paging, `limit` ≤ 50; search open to
anonymous callers with no snippets; Qdrant and Ollama always on in the development stack. The image
tags in Decision 13 are placeholders to verify when the compose file is written.
