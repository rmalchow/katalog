package search

import (
	"errors"
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func (s *Service) searchKatas(w http.ResponseWriter, r *http.Request) {
	p, err := parseParams(r.URL.Query())
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if p.ForMe && u == nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "forMe requires sign-in")
		return
	}
	resp, err := s.Search(r.Context(), u, p)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (s *Service) reindex(w http.ResponseWriter, r *http.Request) {
	n, err := s.Reindex(r.Context())
	switch {
	case errors.Is(err, errSemanticOff):
		httpx.Error(w, http.StatusConflict, "semantic_search_off", "semantic search is not configured")
	case errors.Is(err, errUnavailable):
		s.log.Warn("search reindex", "err", err)
		httpx.Error(w, http.StatusServiceUnavailable, "search_unavailable", "the vector store is unavailable")
	case err != nil:
		httpx.Internal(w, err)
	default:
		httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": n, "collection": s.collection})
	}
}
