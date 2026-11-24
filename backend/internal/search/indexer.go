package search

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

const (
	indexBatch    = 16
	indexInterval = 30 * time.Second
	maxDocBytes   = 8000
)

// indexer keeps the Qdrant collection in step with the katas' latest versions. The work is computed
// from kata_embeddings (level-triggered), so a lost poke or a crash only delays it.
// ponytail: one kata per embeddings request and one goroutine; batch inputs if a large reindex
// against a remote provider is too slow.
type indexer struct {
	db                    *gorm.DB
	emb                   *embedder
	qd                    *qdrant
	collection, docPrefix string
	poke                  chan struct{} // capacity 1
	ensured               atomic.Bool   // collection known to exist; reset on errNoCollection and by Reindex
	log                   *slog.Logger
}

// Poke asks for a pass soon; it never blocks.
func (ix *indexer) Poke() {
	select {
	case ix.poke <- struct{}{}:
	default:
	}
}

// run indexes until ctx is done: passes back to back while batches are full, then waits for a poke
// or the interval.
func (ix *indexer) run(ctx context.Context) {
	ix.start(ctx)
	t := time.NewTimer(indexInterval)
	defer t.Stop()
	for {
		n, err := ix.pass(ctx)
		if err != nil {
			ix.log.Warn("search indexer pass", "err", err)
		}
		if err == nil && n == indexBatch {
			continue
		}
		t.Reset(indexInterval)
		select {
		case <-ctx.Done():
			return
		case <-ix.poke:
		case <-t.C:
		}
	}
}

// start forgets rows of the collection when Qdrant no longer has it, so everything is re-embedded.
func (ix *indexer) start(ctx context.Context) {
	ok, err := ix.qd.collectionExists(ctx, ix.collection)
	if err != nil {
		ix.log.Warn("search indexer: qdrant unreachable at start", "err", err)
		return
	}
	if !ok {
		if err := ix.db.WithContext(ctx).Exec(`DELETE FROM kata_embeddings WHERE collection = ?`, ix.collection).Error; err != nil {
			ix.log.Warn("search indexer: clear rows", "err", err)
		}
	}
}

// pass processes one batch of the work query and returns its size.
func (ix *indexer) pass(ctx context.Context) (int, error) {
	var work []struct{ KataID, VersionID uuid.UUID }
	err := ix.db.WithContext(ctx).Raw(`SELECT k.id AS kata_id, k.latest_version_id AS version_id
		FROM katas k
		LEFT JOIN kata_embeddings e ON e.kata_id = k.id
		WHERE k.latest_version_id IS NOT NULL
		  AND (e.kata_id IS NULL
		       OR e.embedded_version_id IS DISTINCT FROM k.latest_version_id
		       OR e.collection IS DISTINCT FROM ?)
		  AND (e.retry_after IS NULL OR e.retry_after <= now())
		ORDER BY k.id
		LIMIT ?`, ix.collection, indexBatch).Scan(&work).Error
	if err != nil {
		return 0, err
	}
	for _, w := range work {
		if ctx.Err() != nil {
			return len(work), ctx.Err()
		}
		if err := ix.one(ctx, w.KataID, w.VersionID); err != nil {
			return len(work), err
		}
	}
	return len(work), nil
}

// one claims, embeds and records a single kata. Only database errors are returned; embedding and
// Qdrant errors are recorded on the row with back-off.
func (ix *indexer) one(ctx context.Context, kataID, versionID uuid.UUID) error {
	gdb := ix.db.WithContext(ctx)
	var claimed []uuid.UUID
	if err := gdb.Raw(`INSERT INTO kata_embeddings (kata_id, retry_after, created_at, updated_at)
		VALUES (?, now() + interval '5 minutes', now(), now())
		ON CONFLICT (kata_id) DO UPDATE SET retry_after = EXCLUDED.retry_after, updated_at = now()
		  WHERE kata_embeddings.retry_after IS NULL OR kata_embeddings.retry_after <= now()
		RETURNING kata_id`, kataID).Scan(&claimed).Error; err != nil {
		return err
	}
	if len(claimed) == 0 {
		return nil // another worker holds the lease
	}

	if err := ix.embedOne(ctx, kataID, versionID); err != nil {
		var failures int
		if dbErr := gdb.Raw(`UPDATE kata_embeddings SET failures = failures + 1,
			retry_after = now() + least(interval '1 hour', interval '30 seconds' * power(2, failures)),
			last_error = left(?, 1000), updated_at = now() WHERE kata_id = ? RETURNING failures`,
			err.Error(), kataID).Scan(&failures).Error; dbErr != nil {
			return dbErr
		}
		ix.log.Warn("search indexer: embedding failed", "kata", kataID, "failures", failures, "err", err)
		return nil
	}
	return gdb.Exec(`UPDATE kata_embeddings SET embedded_version_id = ?, collection = ?, failures = 0,
		retry_after = NULL, last_error = NULL, updated_at = now() WHERE kata_id = ?`,
		versionID, ix.collection, kataID).Error
}

func (ix *indexer) embedOne(ctx context.Context, kataID, versionID uuid.UUID) error {
	var row struct {
		SearchText string
		Manifest   []byte
		OwnerID    *uuid.UUID
	}
	if err := ix.db.WithContext(ctx).Raw(`SELECT v.search_text, v.manifest, r.owner_id
		FROM kata_versions v JOIN repositories r ON r.id = v.kata_id WHERE v.id = ?`, versionID).
		Scan(&row).Error; err != nil {
		return err
	}
	var m manifest.Manifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return err
	}
	vecs, err := ix.emb.embed(ctx, []string{ix.docPrefix + truncateUTF8(row.SearchText, maxDocBytes)})
	if err != nil {
		return err
	}
	vec := vecs[0]
	if !ix.ensured.Load() {
		if err := ix.qd.createCollection(ctx, ix.collection, len(vec)); err != nil {
			return err
		}
		ix.ensured.Store(true)
	}
	owner := "katalog"
	if row.OwnerID != nil {
		owner = row.OwnerID.String()
	}
	err = ix.qd.upsert(ctx, ix.collection, kataID, vec, map[string]any{
		"versionId":        versionID.String(),
		"ownerId":          owner,
		"languages":        orEmpty(m.Languages),
		"tools":            orEmpty(m.Tools),
		"topics":           orEmpty(m.Topics),
		"difficulty":       string(m.Difficulty),
		"estimatedMinutes": m.EstimatedMinutes,
	})
	if errors.Is(err, errNoCollection) {
		ix.ensured.Store(false)
	}
	return err
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
