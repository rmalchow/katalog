## Why

Katalog deliberately has no series or learning paths. Whoever teaches, which is usually the
learner's own AI tool (Claude Code, Codex, opencode) talking to Katalog through the CLI or the MCP
server, decides what the learner does next. So it needs a search that answers the kind of question
an agent actually asks: *"something on concurrency for someone coming from Python, under an hour,
that I haven't done yet"*.

After L2 (`kata-catalogue`) the catalogue exists, but all it offers is `GET /api/v1/katas` with
**exact-match filters** (`language=go`, `difficulty=intermediate`): no text query at all. L2 already
stores, for every published version, a **search text** (`kata_versions.search_text`, built by the
manifest's `SearchText()`: title, summary, classification, prerequisites, objectives with their
checks, and the learner instructions; teacher notes are left out because they hold hints) and
explicitly left "full-text indexes, embeddings" to this change.

The kata-library proposal (`docs/proposals/kata-library/index.html`, section "Search: rich, and
built for agents") fixed the shape: **hybrid search**, full text in Postgres plus semantic search in
Qdrant, combined with filters, aware of what the learner has already done, and still working when no
embedding provider is configured. The foundation proposal chose **Qdrant over pgvector**, kept
**Postgres the source of truth** (Qdrant can always be rebuilt from it) and made the **embedding
provider optional and configurable**. This is change L4 of the kata-library split
(`docs/proposals/kata-library/changes.html`).

Two terms used throughout, explained once here:

- **Full-text search**: Postgres splits text into normalised words (*lexemes*: "channels",
  "channel's" and "Channel" all become `channel`; "concurrency" becomes `concurr`) and finds rows that
  contain the query's words. Fast with an index, exact about words, blind to meaning: a kata titled
  "Goroutines for asyncio users" does not match the word "concurrency" or "Python" even though it is
  exactly about that.
- **Semantic search** over **embeddings**: an embedding model turns a text into a list of numbers
  (a *vector*, here 768 of them for `nomic-embed-text`) such that texts with similar meaning get
  nearby vectors. Searching means embedding the query and asking a vector database (Qdrant) for the
  nearest kata vectors. It finds "Goroutines for asyncio users" for "concurrency for someone coming
  from Python", but it is fuzzy: it will also happily rank a Rust threading kata highly.

Each covers the other's weakness, which is why the proposal asks for both.

## What Changes

- **New endpoint `GET /api/v1/search/katas`**, open to anonymous callers like the catalogue:
  `q` (free text), the filters `language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner`,
  plus `forMe=true` and `limit`. It answers published katas only, each with the same public metadata
  as a catalogue item, a **score**, how it matched (**`matchedBy`**: `fulltext`, `semantic` or
  `both`; `filters` when `q` is empty) and its rank in each list. Content (instructions, checks, author emails) is never returned,
  and no text snippets are returned either, because the search text contains gated content.
- **Full text in Postgres**: a generated `tsvector` column on `kata_versions` (a pre-processed list
  of lexemes with positions and weights) over title (weight A), summary and classification (B) and
  the rest of the search text (D), with a GIN index (Postgres's inverted index for such columns).
  A query matches when *any* of its words matches; more and better-placed matches rank higher.
- **Semantic search in Qdrant** (optional): one Qdrant collection per embedding model, one point per
  kata (point id = kata id) holding the vector of its latest version's search text and a payload of
  filterable fields (languages, tools, topics, difficulty, estimated minutes, owner). Embeddings come
  from any **OpenAI-compatible `/v1/embeddings` endpoint**: Ollama in development, a hosted provider
  in the SaaS, purely by configuration.
- **Merging with Reciprocal Rank Fusion (RRF)**: each list contributes `1 / (60 + rank)` per kata;
  the sums decide the order. Rank-based, so the incomparable scales of Postgres's `ts_rank` and
  Qdrant's cosine similarity never have to be reconciled.
- **Works without embeddings**: with `KATALOG_EMBEDDINGS_URL` unset (or the provider down at query
  time) search is full text plus filters, and the response says so (`"semantic":"off"` or
  `"unavailable"`).
- **"For me"**: `forMe=true` (signed-in only) leaves out katas the requester has already passed,
  as defined by L3 `attempts-and-reviews`.
- **Asynchronous indexing that never slows a push**: when a kata gets a new latest version, L2's sync
  pokes a background worker inside the api. The worker finds, in Postgres, every published kata
  whose vector is missing, outdated or from another model (table `kata_embeddings`), embeds it and
  upserts it into Qdrant, with retries and back-off. The push itself only ever writes Postgres.
- **Re-embedding on model change is automatic**: the collection name is derived from the model (and
  its document prefix), so a new model means a new, empty collection that the worker fills; until it
  is filled the old katas simply lack semantic hits.
- **Admin reindex**: `POST /api/v1/admin/search/reindex` drops the current collection and re-embeds
  every published kata (for a wiped Qdrant volume or a changed document prefix).
- **Configuration**: `KATALOG_EMBEDDINGS_URL`, `KATALOG_EMBEDDINGS_MODEL`,
  `KATALOG_EMBEDDINGS_API_KEY`, `KATALOG_EMBEDDINGS_QUERY_PREFIX`,
  `KATALOG_EMBEDDINGS_DOCUMENT_PREFIX`, `KATALOG_QDRANT_URL`, `KATALOG_QDRANT_API_KEY`. Vector
  dimensions are discovered from the model's first answer, not configured.
- **Development stack**: `qdrant` and `ollama` services in `development/docker-compose.yml`, a one-shot
  `ollama-pull` service that downloads `nomic-embed-text`, data bind-mounted under
  `development/data/{qdrant,ollama}/` and owned by the developer's user, no Traefik routes.

## Capabilities

### New Capabilities

- `search`: the kata search endpoint, full-text and semantic matching, rank fusion, filters,
  "for me", background indexing, the reindex endpoint and the search configuration.

### Modified Capabilities

None. L2's `katas` requirements are unchanged (the catalogue listing keeps its exact filters); the
hook that wakes the indexer is an internal extension point, not behaviour of `katas`.

## Impact

- **New package** `backend/internal/search/` (endpoint, full-text query, Qdrant and embeddings
  clients over `net/http`, rank fusion, indexer worker).
- **`backend/internal/katas/`** (from L2): a registration point `OnVersionsAdded` called by `Sync`,
  and the catalogue summary builder exported so search returns identical items.
- **`backend/internal/attempts/`** (from L3): search calls one function, "ids of the katas this user
  has passed"; it is added there if L3 does not already offer it.
- **`backend/internal/config/`**: the seven search variables on `config.API`.
- **`backend/cmd/api/main.go`**: wiring and the worker's lifetime.
- **Migration `00008_search.sql`** (L2 takes `00006`, L3 is expected to take `00007`; use the next
  free number at implementation time).
- **No new Go dependencies**: Qdrant and the embeddings endpoint are spoken to with plain JSON over
  `net/http`.
- **Development stack**: two long-running services and one one-shot service, two host ports
  (`DEV_QDRANT_PORT=8283`, `DEV_OLLAMA_PORT=8284`), about 300 MB of model download on first `up`.
- **Outside this repo**: for the SaaS, a hosted embeddings provider and a Qdrant instance (both
  optional; self-hosters may leave them out). Nothing for DNS or Traefik.
- **Later consumers**: the MCP search tool and `katalog search` (L6) call this endpoint; the web UI's
  search box too.
