package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
)

const (
	candidates     = 50 // semantic list depth; the full-text list is complete (design Decision 4)
	semanticBudget = 3 * time.Second
)

var (
	errSemanticOff = errors.New("semantic search is off")
	errUnavailable = errors.New("search backend unavailable")
)

// PassedKatas lists the katas a user has passed (L3's rule, satisfied by *attempts.Service).
type PassedKatas interface {
	PassedKataIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

// Summaries loads catalogue summaries of published katas (satisfied by *katas.Service).
type Summaries interface {
	Summaries(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]katas.Summary, error)
}

// Ranks are a result's positions in the lists that found it; 0 = absent (omitted).
type Ranks struct {
	Fulltext int `json:"fulltext,omitempty"`
	Semantic int `json:"semantic,omitempty"`
}

type Result struct {
	Kata      katas.Summary `json:"kata"`
	Score     float64       `json:"score"`
	MatchedBy string        `json:"matchedBy"`
	Ranks     *Ranks        `json:"ranks,omitempty"`
}

type Response struct {
	Results    []Result `json:"results"`
	Semantic   string   `json:"semantic"` // used, off, unavailable
	Total      int      `json:"total"`
	NextOffset *int     `json:"nextOffset"` // null, not omitted, on the last reachable page
}

// Service answers searches and owns the indexer. The semantic fields are nil when it is off.
type Service struct {
	db     *gorm.DB
	sums   Summaries
	passed PassedKatas
	log    *slog.Logger

	emb         *embedder
	qd          *qdrant
	ix          *indexer
	collection  string
	queryPrefix string
}

func New(gdb *gorm.DB, cfg config.Search, sums Summaries, passed PassedKatas) *Service {
	s := &Service{db: gdb, sums: sums, passed: passed, log: slog.Default()}
	if cfg.Enabled() {
		s.emb = newEmbedder(cfg.EmbeddingsURL, cfg.EmbeddingsModel, cfg.EmbeddingsAPIKey)
		s.qd = newQdrant(cfg.QdrantURL, cfg.QdrantAPIKey)
		s.collection = collectionName(cfg.EmbeddingsModel, cfg.DocumentPrefix)
		s.queryPrefix = cfg.QueryPrefix
		s.ix = &indexer{db: gdb, emb: s.emb, qd: s.qd, collection: s.collection, docPrefix: cfg.DocumentPrefix,
			poke: make(chan struct{}, 1), log: s.log}
	}
	return s
}

// Collection is the Qdrant collection in use; empty when semantic search is off.
func (s *Service) Collection() string { return s.collection }

// Run runs the indexer until ctx is done; it returns at once when semantic search is off.
func (s *Service) Run(ctx context.Context) {
	if s.ix != nil {
		s.ix.run(ctx)
	}
}

// Poke asks the indexer for a pass soon; it never blocks.
func (s *Service) Poke() {
	if s.ix != nil {
		s.ix.Poke()
	}
}

// Search runs one query (design Decision 12). p.ForMe needs a user; the handler checks that.
func (s *Service) Search(ctx context.Context, user *identity.User, p Params) (Response, error) {
	f, err := s.resolve(ctx, user, p)
	if err != nil {
		return Response{}, err
	}

	if p.Q == "" {
		ids, total, err := byFilters(ctx, s.db, f, p.Sort, p.Offset, p.Limit)
		if err != nil {
			return Response{}, err
		}
		fused := make([]ranked, len(ids))
		for i, id := range ids {
			fused[i] = ranked{ID: id}
		}
		return s.respond(ctx, p, fused, total, "off", true)
	}

	// Semantic first: the full-text query needs its ids to return their exact full-text ranks.
	state, sem := "off", []uuid.UUID(nil)
	if s.ix != nil {
		state = "used"
		if !f.NoMatch { // NoMatch is not in the Qdrant filter
			if sem, err = s.semantic(ctx, f, p.Q); err != nil {
				s.log.Warn("semantic search unavailable", "err", err)
				state, sem = "unavailable", nil
			}
		}
	}
	ft, matches, err := fullText(ctx, s.db, f, p.Q, p.Offset+p.Limit, sem)
	if err != nil {
		return Response{}, err
	}
	fused := fuse(ft, positions(sem))
	// Every semantic candidate that is a full-text match is in ft, so the rest are the extra ones.
	total := matches + len(fused) - len(ft)
	fused = fused[min(p.Offset, len(fused)):min(p.Offset+p.Limit, len(fused))]
	return s.respond(ctx, p, fused, total, state, false)
}

// resolve turns Params into a filter: owner id and the forMe exclusion list.
func (s *Service) resolve(ctx context.Context, user *identity.User, p Params) (filter, error) {
	f := filter{Params: p}
	if p.Owner != "" {
		if identity.NormalizeHandle(p.Owner) == "katalog" {
			f.Platform = true
		} else {
			var ids []uuid.UUID
			if err := s.db.WithContext(ctx).Raw(`SELECT id FROM users WHERE lower(handle) = lower(?)`,
				p.Owner).Scan(&ids).Error; err != nil {
				return f, err
			}
			if len(ids) == 0 {
				f.NoMatch = true
			} else {
				f.OwnerID = &ids[0]
			}
		}
	}
	if p.ForMe {
		if user == nil {
			return f, errors.New("search: forMe without a user")
		}
		var err error
		if f.Exclude, err = s.passed.PassedKataIDs(ctx, user.ID); err != nil {
			return f, err
		}
	}
	return f, nil
}

// semantic returns the Qdrant hits for q that still pass f in Postgres, in Qdrant's order.
func (s *Service) semantic(ctx context.Context, f filter, q string) ([]uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, semanticBudget)
	defer cancel()
	vecs, err := s.emb.embed(ctx, []string{s.queryPrefix + q})
	if err != nil {
		return nil, err
	}
	hits, err := s.qd.query(ctx, s.collection, vecs[0], qdrantFilter(f), candidates)
	if errors.Is(err, errNoCollection) {
		return nil, nil // nothing indexed yet
	}
	if err != nil {
		return nil, err
	}
	ok, err := recheck(ctx, s.db, f, hits)
	if err != nil {
		return nil, err
	}
	out := hits[:0]
	for _, id := range hits {
		if ok[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// respond loads the summaries and builds the results in fused order (one page), skipping ids that
// are gone. nextOffset follows from the requested limit, not len(results): a skipped kata must not
// make the next page repeat one.
func (s *Service) respond(ctx context.Context, p Params, fused []ranked, total int, state string, byFilter bool) (Response, error) {
	ids := make([]uuid.UUID, len(fused))
	for i, r := range fused {
		ids[i] = r.ID
	}
	sums, err := s.sums.Summaries(ctx, ids)
	if err != nil {
		return Response{}, err
	}
	resp := Response{Results: []Result{}, Semantic: state, Total: total}
	resp.NextOffset = nextOffset(p.Offset, p.Limit, total)
	for _, r := range fused {
		sum, ok := sums[r.ID]
		if !ok {
			continue
		}
		res := Result{Kata: sum, Score: r.Score, MatchedBy: "filters"}
		if !byFilter {
			res.MatchedBy, res.Ranks = r.matchedBy(), &Ranks{r.FulltextRank, r.SemanticRank}
		}
		resp.Results = append(resp.Results, res)
	}
	return resp, nil
}

// nextOffset is offset+limit when that is below total and still a valid offset, else nil.
func nextOffset(offset, limit, total int) *int {
	if next := offset + limit; next < total && next <= maxOffset {
		return &next
	}
	return nil
}

// Reindex drops the collection and every kata_embeddings row and wakes the indexer (Decision 11).
// queued is the number of published katas.
func (s *Service) Reindex(ctx context.Context) (queued int, err error) {
	if s.ix == nil {
		return 0, errSemanticOff
	}
	if err := s.qd.deleteCollection(ctx, s.collection); err != nil {
		return 0, fmt.Errorf("%w: %v", errUnavailable, err)
	}
	if err := s.db.WithContext(ctx).Exec(`DELETE FROM kata_embeddings`).Error; err != nil {
		return 0, err
	}
	s.ix.ensured.Store(false)
	var n int64
	if err := s.db.WithContext(ctx).Raw(`SELECT count(*) FROM katas WHERE latest_version_id IS NOT NULL`).
		Scan(&n).Error; err != nil {
		return 0, err
	}
	s.ix.Poke()
	return int(n), nil
}
