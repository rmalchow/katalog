package repos

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// AdminCreate: POST /api/v1/admin/repositories. owner is a handle or "katalog".
func (s *Service) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Owner      string     `json:"owner"`
		Name       string     `json:"name"`
		Kind       Kind       `json:"kind"`
		Visibility Visibility `json:"visibility"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	owner, err := s.resolveOwner(r.Context(), req.Owner)
	if err != nil {
		if errors.Is(err, ErrUnknownOwner) {
			httpx.Error(w, http.StatusBadRequest, "unknown_owner", "no user with handle "+req.Owner)
			return
		}
		httpx.Internal(w, err)
		return
	}
	repo, err := s.Create(r.Context(), owner, req.Name, req.Kind, req.Visibility)
	var inv *InvalidError
	switch {
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_repository", inv.Msg)
		return
	case errors.Is(err, ErrExists):
		httpx.Error(w, http.StatusConflict, "repository_exists", "a repository with this owner and name exists")
		return
	case errors.Is(err, ErrGitUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "git_unavailable", "git hosting is unavailable")
		return
	case err != nil:
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, struct {
		ID         uuid.UUID  `json:"id"`
		Owner      string     `json:"owner"`
		Name       string     `json:"name"`
		Kind       Kind       `json:"kind"`
		Visibility Visibility `json:"visibility"`
		CloneURL   string     `json:"cloneUrl"`
		CreatedAt  time.Time  `json:"createdAt"`
	}{repo.ID, req.Owner, repo.Name, repo.Kind, repo.Visibility, s.CloneURL(req.Owner, repo.Name), repo.CreatedAt})
}

type adminRepo struct {
	ID         uuid.UUID  `json:"id"`
	Owner      string     `json:"owner"`
	Name       string     `json:"name"`
	Kind       Kind       `json:"kind"`
	Visibility Visibility `json:"visibility"`
	CloneURL   string     `json:"cloneUrl"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// AdminList: GET /api/v1/admin/repositories?kind=&owner=&q=&after=|offset=&limit=; with offset also total and nextOffset. Workspaces are never listed.
func (s *Service) AdminList(w http.ResponseWriter, r *http.Request) {
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }
	qs := r.URL.Query()
	q := s.DB.WithContext(r.Context()).Table("repositories").
		Select("repositories.id, coalesce(users.handle, ?) AS owner, repositories.name, repositories.kind, repositories.visibility, repositories.created_at", PlatformOwner).
		Joins("LEFT JOIN users ON users.id = repositories.owner_id").
		Where("repositories.kind <> ?", KindWorkspace)
	if k := qs.Get("kind"); k != "" {
		switch Kind(k) {
		case KindKata, KindAttempt, KindPersona, KindAgent:
			q = q.Where("repositories.kind = ?", k)
		default:
			bad("kind must be one of kata, attempt, persona, agent")
			return
		}
	}
	if o := qs.Get("owner"); o == PlatformOwner {
		q = q.Where("repositories.owner_id IS NULL")
	} else if o != "" {
		q = q.Where("users.handle = ?", strings.ToLower(o))
	}
	if n := qs.Get("q"); n != "" {
		esc := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(n))
		q = q.Where(`repositories.name LIKE ?`, "%"+esc+"%")
	}
	offset := -1 // no offset: cursor paging, no total
	if o := qs.Get("offset"); o != "" {
		n, err := strconv.Atoi(o)
		if err != nil || n < 0 {
			bad("offset must be 0 or more")
			return
		}
		offset = n
	}
	if a := qs.Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			bad("after must be a repository id")
			return
		}
		if offset >= 0 {
			bad("after and offset exclude each other")
			return
		}
		q = q.Where("repositories.id > ?", id)
	}
	limit := 50
	if l := qs.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad("limit must be 1 to 100")
			return
		}
		limit = n
	}
	page := map[string]any{}
	if offset >= 0 {
		var total int64
		// The select list carries a bind variable; counting over it as a subquery keeps GORM from rewriting it.
		if err := s.DB.WithContext(r.Context()).Table("(?) AS sub", q).Count(&total).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		var next *int
		if offset+limit < int(total) {
			next = new(offset + limit)
		}
		page["total"], page["nextOffset"] = total, next
		q = q.Offset(offset)
	}
	items := []adminRepo{}
	if err := q.Order("repositories.id").Limit(limit).Scan(&items).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	for i := range items {
		items[i].CloneURL = s.CloneURL(items[i].Owner, items[i].Name)
	}
	page["repositories"] = items
	httpx.WriteJSON(w, http.StatusOK, page)
}
