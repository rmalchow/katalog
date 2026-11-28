// Package search is hybrid kata search: Postgres full text plus optional Qdrant vectors, merged by
// reciprocal rank fusion (RRF).
package search

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Params are the validated query parameters of GET /api/v1/search/katas.
type Params struct {
	Q, Language, Tool, Topic, Difficulty, Owner string
	MaxMinutes, Limit, Offset                   int
	ForMe                                       bool
	Sort                                        string // newest, title, popular or stars; only without Q
}

// maxOffset caps offset paging (design Decision 2): deeper pages re-read every skipped row.
const maxOffset = 500

func parseParams(v url.Values) (Params, error) {
	p := Params{
		Q:        strings.TrimSpace(v.Get("q")),
		Language: v.Get("language"),
		Tool:     v.Get("tool"),
		Topic:    v.Get("topic"),
		Owner:    v.Get("owner"),
		Limit:    20,
		Sort:     "newest",
	}
	if utf8.RuneCountInString(p.Q) > 500 {
		return p, fmt.Errorf("q must be at most 500 characters")
	}
	if d := v.Get("difficulty"); d != "" {
		switch d {
		case "beginner", "intermediate", "advanced":
			p.Difficulty = d
		default:
			return p, fmt.Errorf("difficulty must be beginner, intermediate or advanced")
		}
	}
	if s := v.Get("maxMinutes"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 10000 {
			return p, fmt.Errorf("maxMinutes must be an integer from 1 to 10000")
		}
		p.MaxMinutes = n
	}
	switch v.Get("forMe") {
	case "", "false":
	case "true":
		p.ForMe = true
	default:
		return p, fmt.Errorf("forMe must be true or false")
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 50 {
			return p, fmt.Errorf("limit must be an integer from 1 to 50")
		}
		p.Limit = n
	}
	if s := v.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > maxOffset {
			return p, fmt.Errorf("offset must be an integer from 0 to 500")
		}
		p.Offset = n
	}
	if s := v.Get("sort"); s != "" {
		switch s {
		case "newest", "title", "popular", "stars":
			p.Sort = s
		default:
			return p, fmt.Errorf("sort must be newest, title, popular or stars")
		}
		if p.Q != "" {
			return p, fmt.Errorf("sort applies only without q")
		}
	}
	return p, nil
}

// filter is Params with the owner resolved and the forMe exclusion list filled in.
type filter struct {
	Params
	OwnerID  *uuid.UUID
	Platform bool // owner=katalog
	NoMatch  bool // owner handle unknown: nothing can match
	Exclude  []uuid.UUID
}

func match(key, value string) map[string]any {
	return map[string]any{"key": key, "match": map[string]any{"value": value}}
}

// qdrantFilter is the payload filter for a Qdrant query; nil when nothing applies.
func qdrantFilter(f filter) map[string]any {
	var must []any
	for _, kv := range [][2]string{{"languages", f.Language}, {"tools", f.Tool}, {"topics", f.Topic}, {"difficulty", f.Difficulty}} {
		if kv[1] != "" {
			must = append(must, match(kv[0], kv[1]))
		}
	}
	if f.MaxMinutes > 0 {
		must = append(must, map[string]any{"key": "estimatedMinutes", "range": map[string]any{"lte": f.MaxMinutes}})
	}
	if f.Platform {
		must = append(must, match("ownerId", "katalog"))
	} else if f.OwnerID != nil {
		must = append(must, match("ownerId", f.OwnerID.String()))
	}
	out := map[string]any{}
	if len(must) > 0 {
		out["must"] = must
	}
	if len(f.Exclude) > 0 {
		ids := make([]string, len(f.Exclude))
		for i, id := range f.Exclude {
			ids[i] = id.String()
		}
		out["must_not"] = []any{map[string]any{"has_id": ids}}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
