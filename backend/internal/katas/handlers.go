package katas

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Handlers are the HTTP endpoints of Service (its Create and Sync names are taken by the methods
// they call).
type Handlers struct{ S *Service }

// fail maps a service error to the response; true when err was non-nil.
func fail(w http.ResponseWriter, err error) bool {
	var inv *repos.InvalidError
	switch {
	case err == nil:
		return false
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_repository", inv.Msg)
	case errors.Is(err, repos.ErrExists):
		httpx.Error(w, http.StatusConflict, "repository_exists", "a repository with this owner and name exists")
	case errors.Is(err, repos.ErrGitUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "git_unavailable", "git hosting is unavailable")
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "forbidden", "not allowed")
	case errors.Is(err, repos.ErrNotFound), errors.Is(err, ErrNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		httpx.NotFound(w, nil)
	default:
		httpx.Internal(w, err)
	}
	return true
}

func isDraft(r *repos.Repository) bool { return r.Visibility == repos.VisibilityPrivate }

// find resolves {owner}/{name} to a kata repo the caller may see; hidden looks like missing.
// segment is the normalised owner segment.
func (h *Handlers) find(w http.ResponseWriter, r *http.Request) (repo *repos.Repository, segment string, u *identity.User, ok bool) {
	u, _ = identity.UserFrom(r.Context())
	segment = identity.NormalizeHandle(r.PathValue("owner"))
	repo, err := h.S.Repos.Lookup(r.Context(), segment, r.PathValue("name"))
	if err == nil && (repo.Kind != repos.KindKata || (isDraft(repo) && !repos.CanWrite(u, repo))) {
		err = ErrNotFound
	}
	if fail(w, err) {
		return nil, "", nil, false
	}
	return repo, segment, u, true
}

func (h *Handlers) version(r *http.Request, id uuid.UUID) (*KataVersion, error) {
	var v KataVersion
	return &v, h.S.DB.WithContext(r.Context()).Take(&v, "id = ?", id).Error
}

// detail builds the kata view of repo; the latest version supplies the metadata.
func (h *Handlers) detail(r *http.Request, repo *repos.Repository, segment string, u *identity.User) (*Detail, error) {
	d := &Detail{Summary: Summary{ID: repo.ID, Owner: segment, Name: repo.Name, Draft: isDraft(repo)},
		CloneURL: h.S.Repos.CloneURL(segment, repo.Name), CreatedAt: repo.CreatedAt}
	var k Kata
	if err := h.S.DB.WithContext(r.Context()).Take(&k, "id = ?", repo.ID).Error; err != nil || k.LatestVersionID == nil {
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		return d, nil
	}
	v, err := h.version(r, *k.LatestVersionID)
	if err != nil {
		return nil, err
	}
	m := v.Loaded()
	d.Meta, d.DetailMeta = newMeta(m), newDetailMeta(m, u != nil)
	d.LatestVersion = &LatestRef{v.Semver().String(), v.CommitSHA, v.CreatedAt}
	return d, nil
}

// Create: POST /api/v1/katas.
func (h *Handlers) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Owner string `json:"owner"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	repo, err := h.S.Create(r.Context(), u, identity.NormalizeHandle(req.Owner), req.Name)
	if fail(w, err) {
		return
	}
	segment := u.Handle
	if repo.OwnerID == nil {
		segment = repos.PlatformOwner
	}
	d, err := h.detail(r, repo, segment, u)
	if fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, d)
}

// Get: GET /api/v1/katas/{owner}/{name}.
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	repo, segment, u, ok := h.find(w, r)
	if !ok {
		return
	}
	d, err := h.detail(r, repo, segment, u)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}

// Versions: GET /api/v1/katas/{owner}/{name}/versions, highest first.
func (h *Handlers) Versions(w http.ResponseWriter, r *http.Request) {
	repo, _, _, ok := h.find(w, r)
	if !ok {
		return
	}
	var vs []KataVersion
	if err := h.S.DB.WithContext(r.Context()).Where("kata_id = ?", repo.ID).
		Order("major DESC, minor DESC, patch DESC").Find(&vs).Error; fail(w, err) {
		return
	}
	items := []VersionItem{}
	for i := range vs {
		items = append(items, VersionItem{vs[i].Semver().String(), vs[i].CommitSHA, vs[i].CreatedAt, vs[i].Manifest.Title})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"versions": items})
}

// Version: GET /api/v1/katas/{owner}/{name}/versions/{version}; {version} may be "latest".
func (h *Handlers) Version(w http.ResponseWriter, r *http.Request) {
	repo, _, _, ok := h.find(w, r)
	if !ok {
		return
	}
	q := h.S.DB.WithContext(r.Context()).Where("kata_id = ?", repo.ID)
	if s := r.PathValue("version"); s == "latest" {
		q = q.Where("id = (SELECT latest_version_id FROM katas WHERE id = ?)", repo.ID)
	} else if v, err := ParseVersion(s); err != nil {
		httpx.NotFound(w, r) // ponytail: a malformed version is as unknown as a missing one
		return
	} else {
		q = q.Where("major = ? AND minor = ? AND patch = ?", v.Major, v.Minor, v.Patch)
	}
	var v KataVersion
	if err := q.Take(&v).Error; fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, newVersionView(&v))
}

// SyncHandler: POST /api/v1/katas/{owner}/{name}/sync; writers only.
func (h *Handlers) SyncHandler(w http.ResponseWriter, r *http.Request) {
	repo, segment, u, ok := h.find(w, r)
	if !ok {
		return
	}
	if !repos.CanWrite(u, repo) {
		fail(w, ErrForbidden)
		return
	}
	if fail(w, h.S.Sync(r.Context(), repo)) {
		return
	}
	d, err := h.detail(r, repo, segment, u)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}

// listRow is one catalogue row; Manifest is nil for a draft.
type listRow struct {
	ID                  uuid.UUID
	Name, Owner         string
	Visibility          repos.Visibility
	Major, Minor, Patch *int
	CommitSHA           *string
	PublishedAt         *time.Time
	Manifest            []byte
}

// List: GET /api/v1/katas. Published katas plus the drafts the caller may write.
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	qp := r.URL.Query()
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }

	where, args := "r.kind = 'kata' AND (r.visibility = 'signed_in'", []any{}
	if u != nil && u.Status == identity.StatusActive {
		where += " OR (r.visibility = 'private' AND (r.owner_id = ? OR (r.owner_id IS NULL AND ?)))"
		args = append(args, u.ID, u.Role == identity.RoleAdmin)
	}
	where += ")"
	add := func(cond string, a any) { where += " AND " + cond; args = append(args, a) }

	if o := qp.Get("owner"); o != "" {
		if o = identity.NormalizeHandle(o); o == repos.PlatformOwner {
			where += " AND r.owner_id IS NULL"
		} else {
			add("u.handle = ?", o)
		}
	}
	for param, col := range map[string]string{"language": "languages", "tool": "tools", "topic": "topics"} {
		if v := qp.Get(param); v != "" {
			add("v.manifest->'"+col+"' @> to_jsonb(?::text)", v)
		}
	}
	if d := qp.Get("difficulty"); d != "" {
		if d != string(manifest.Beginner) && d != string(manifest.Intermediate) && d != string(manifest.Advanced) {
			bad("difficulty must be beginner, intermediate or advanced")
			return
		}
		add("v.manifest->>'difficulty' = ?", d)
	}
	if l := qp.Get("license"); l != "" {
		add("v.manifest->>'license' = ?", l)
	}
	if a := qp.Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			bad("after must be a kata id")
			return
		}
		add("k.id < ?", id)
	}
	limit := 50
	if l := qp.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad("limit must be 1 to 100")
			return
		}
		limit = n
	}

	var rows []listRow
	err := h.S.DB.WithContext(r.Context()).Raw(`SELECT k.id, r.name, COALESCE(u.handle, ?) AS owner, r.visibility,
			v.major, v.minor, v.patch, v.commit_sha, v.created_at AS published_at, v.manifest
		FROM katas k JOIN repositories r ON r.id = k.id
		LEFT JOIN users u ON u.id = r.owner_id
		LEFT JOIN kata_versions v ON v.id = k.latest_version_id
		WHERE `+where+` ORDER BY k.id DESC LIMIT ?`, append(append([]any{repos.PlatformOwner}, args...), limit)...).Scan(&rows).Error
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	out := []Summary{}
	for _, row := range rows {
		s := Summary{ID: row.ID, Owner: row.Owner, Name: row.Name, Draft: row.Visibility == repos.VisibilityPrivate}
		if row.Manifest != nil {
			var m manifest.Manifest
			if err := json.Unmarshal(row.Manifest, &m); err != nil {
				httpx.Internal(w, err)
				return
			}
			s.Meta = newMeta(&m)
			s.LatestVersion = &LatestRef{Semver{*row.Major, *row.Minor, *row.Patch}.String(), *row.CommitSHA, *row.PublishedAt}
		}
		out = append(out, s)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"katas": out})
}
