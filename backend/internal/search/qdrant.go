package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// errNoCollection is returned by upsert and query when Qdrant answers 404.
var errNoCollection = errors.New("qdrant: collection does not exist")

// qdrant is a minimal client for Qdrant's REST API.
type qdrant struct {
	url, key string
	http     *http.Client
}

func newQdrant(url, key string) *qdrant {
	return &qdrant{url: strings.TrimRight(url, "/"), key: key, http: &http.Client{Timeout: 10 * time.Second}}
}

// do sends an optional JSON body and returns the status and the response body.
func (q *qdrant) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, q.url+path, r)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if q.key != "" {
		req.Header.Set("api-key", q.key)
	}
	resp, err := q.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("qdrant: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

func statusErr(op string, code int, b []byte) error {
	if len(b) > 300 {
		b = b[:300]
	}
	return fmt.Errorf("qdrant %s: status %d: %s", op, code, b)
}

func collPath(c string) string { return "/collections/" + url.PathEscape(c) }

func (q *qdrant) collectionExists(ctx context.Context, c string) (bool, error) {
	code, b, err := q.do(ctx, http.MethodGet, collPath(c), nil)
	switch {
	case err != nil:
		return false, err
	case code == 200:
		return true, nil
	case code == 404:
		return false, nil
	}
	return false, statusErr("get collection", code, b)
}

var payloadIndexes = []struct{ field, schema string }{
	{"ownerId", "keyword"}, {"languages", "keyword"}, {"tools", "keyword"},
	{"topics", "keyword"}, {"difficulty", "keyword"}, {"estimatedMinutes", "integer"},
}

// createCollection creates the collection (409 = already there) and its payload indexes.
func (q *qdrant) createCollection(ctx context.Context, c string, size int) error {
	code, b, err := q.do(ctx, http.MethodPut, collPath(c), map[string]any{
		"vectors": map[string]any{"size": size, "distance": "Cosine"},
	})
	if err != nil {
		return err
	}
	if code/100 != 2 && code != 409 {
		return statusErr("create collection", code, b)
	}
	for _, ix := range payloadIndexes {
		code, b, err := q.do(ctx, http.MethodPut, collPath(c)+"/index?wait=true",
			map[string]any{"field_name": ix.field, "field_schema": ix.schema})
		if err != nil {
			return err
		}
		if code/100 != 2 {
			return statusErr("create index "+ix.field, code, b)
		}
	}
	return nil
}

func (q *qdrant) upsert(ctx context.Context, c string, id uuid.UUID, vec []float32, payload map[string]any) error {
	code, b, err := q.do(ctx, http.MethodPut, collPath(c)+"/points?wait=true", map[string]any{
		"points": []map[string]any{{"id": id.String(), "vector": vec, "payload": payload}},
	})
	switch {
	case err != nil:
		return err
	case code == 404:
		return errNoCollection
	case code/100 != 2:
		return statusErr("upsert", code, b)
	}
	return nil
}

// query returns point ids in Qdrant's (best first) order. A nil filter is omitted.
func (q *qdrant) query(ctx context.Context, c string, vec []float32, filter map[string]any, limit int) ([]uuid.UUID, error) {
	body := map[string]any{"query": vec, "limit": limit}
	if filter != nil {
		body["filter"] = filter
	}
	code, b, err := q.do(ctx, http.MethodPost, collPath(c)+"/points/query", body)
	switch {
	case err != nil:
		return nil, err
	case code == 404:
		return nil, errNoCollection
	case code/100 != 2:
		return nil, statusErr("query", code, b)
	}
	var out struct {
		Result struct {
			Points []struct {
				ID string `json:"id"`
			} `json:"points"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("qdrant query: decode: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(out.Result.Points))
	for _, p := range out.Result.Points {
		id, err := uuid.Parse(p.ID)
		if err != nil {
			return nil, fmt.Errorf("qdrant query: bad point id %q", p.ID)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (q *qdrant) deleteCollection(ctx context.Context, c string) error {
	code, b, err := q.do(ctx, http.MethodDelete, collPath(c), nil)
	if err != nil {
		return err
	}
	if code/100 != 2 && code != 404 {
		return statusErr("delete collection", code, b)
	}
	return nil
}
