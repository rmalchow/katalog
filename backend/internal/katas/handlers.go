package katas

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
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
	case errors.Is(err, ErrDraft):
		httpx.Error(w, http.StatusConflict, "kata_draft", err.Error())
	case errors.Is(err, ErrPublished):
		httpx.Error(w, http.StatusConflict, "kata_published", err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "forbidden", "not allowed")
	case errors.Is(err, repos.ErrNotFound), errors.Is(err, ErrNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		httpx.NotFound(w, nil)
	default:
		httpx.Internal(w, err)
	}
	return true
}

// visible is who may see a kata (kata page, api, short link): ErrNotFound unless repo is a kata that
// is signed_in (published and not private; anonymous callers see its public metadata) or u may
// write. Drafts and private katas are both private repositories. Hidden looks like missing.
func visible(u *identity.User, repo *repos.Repository) error {
	if repo.Kind != repos.KindKata || (repo.Visibility != repos.VisibilitySignedIn && !repos.CanWrite(u, repo)) {
		return ErrNotFound
	}
	return nil
}

// find resolves {owner}/{name} to a kata repo the caller may see; see Find.
func (h *Handlers) find(w http.ResponseWriter, r *http.Request) (*repos.Repository, string, *identity.User, bool) {
	return Find(w, r, h.S.Repos)
}

// Find resolves the {owner}/{name} path values of an /api/v1/katas/{owner}/{name}[/…] request to a
// kata repo the caller may see; segment is the normalised owner segment. Hidden looks like missing.
// A GET or HEAD for an old name of a renamed kata the caller may see answers 302 to the same path
// under the current name, query kept (design Decision 4). ok is false once it has answered.
func Find(w http.ResponseWriter, r *http.Request, rs *repos.Service) (repo *repos.Repository, segment string, u *identity.User, ok bool) {
	u, _ = identity.UserFrom(r.Context())
	segment = identity.NormalizeHandle(r.PathValue("owner"))
	repo, err := rs.Lookup(r.Context(), segment, r.PathValue("name"))
	if errors.Is(err, repos.ErrNotFound) && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		if to, rerr := rs.Redirect(r.Context(), segment, r.PathValue("name")); rerr == nil && visible(u, to) == nil {
			// "", "api", "v1", "katas", owner, name[, rest]: the mux matched this shape.
			parts := strings.SplitN(r.URL.EscapedPath(), "/", 7)
			parts[4], parts[5] = url.PathEscape(segment), url.PathEscape(to.Name)
			loc := strings.Join(parts, "/")
			if r.URL.RawQuery != "" {
				loc += "?" + r.URL.RawQuery
			}
			w.Header().Set("Location", loc)
			w.WriteHeader(http.StatusFound)
			return nil, "", nil, false
		}
	}
	if err == nil {
		err = visible(u, repo)
	}
	if fail(w, err) {
		return nil, "", nil, false
	}
	return repo, segment, u, true
}

// detail builds the kata view of repo; the latest version supplies the metadata.
func (h *Handlers) detail(r *http.Request, repo *repos.Repository, segment string, u *identity.User) (*Detail, error) {
	d := &Detail{Summary: Summary{ID: repo.ID, Owner: segment, Name: repo.Name, Visibility: repo.Visibility},
		CloneURL: h.S.Repos.CloneURL(segment, repo.Name), CreatedAt: repo.CreatedAt}
	var k Kata
	if err := h.S.DB.WithContext(r.Context()).Take(&k, "id = ?", repo.ID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	d.setShortID(h.S, k.ShortID)
	d.Stars = k.StarCount
	if u != nil {
		starred, err := h.S.starred(r.Context(), u.ID, repo.ID)
		if err != nil {
			return nil, err
		}
		d.Starred = starred
	}
	// The card, stats included, from the catalogue query, so the detail and the listing agree.
	var row listRow
	if err := h.S.DB.WithContext(r.Context()).Raw(summarySelect+"k.id = ?", repos.PlatformOwner, repo.ID).
		Scan(&row).Error; err != nil {
		return nil, err
	}
	d.Draft, d.Stats = row.Manifest == nil, row.Stats // a draft has no published version (design Decision 3)
	if d.Draft {
		return d, nil
	}
	sum, err := row.summary()
	if err != nil {
		return nil, err
	}
	var m manifest.Manifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return nil, err
	}
	d.Meta, d.LatestVersion, d.DetailMeta = sum.Meta, sum.LatestVersion, newDetailMeta(&m, u != nil)
	if d.Checked, err = h.S.checked(r.Context(), h.S.DB, repo.ID); err != nil {
		return nil, err
	}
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
	repo, _, u, ok := h.find(w, r)
	if !ok {
		return
	}
	staff := mayManageVersions(u, repo)
	q := h.S.DB.WithContext(r.Context()).Where("kata_id = ?", repo.ID)
	if !staff {
		q = q.Where("state = ?", StatePublished) // pending and held versions are hidden (Decision 11)
	}
	var vs []KataVersion
	if err := q.Order("major DESC, minor DESC, patch DESC").Find(&vs).Error; fail(w, err) {
		return
	}
	items, err := h.S.versionItems(r.Context(), h.S.DB, repo, vs, staff)
	if fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"versions": items})
}

// Version: GET /api/v1/katas/{owner}/{name}/versions/{version}; {version} may be "latest".
func (h *Handlers) Version(w http.ResponseWriter, r *http.Request) {
	repo, _, u, ok := h.find(w, r)
	if !ok {
		return
	}
	staff := mayManageVersions(u, repo)
	q := h.S.DB.WithContext(r.Context()).Where("kata_id = ?", repo.ID)
	if !staff {
		q = q.Where("state = ?", StatePublished)
	}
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
	out := newVersionView(&v)
	if staff {
		items, err := h.S.versionItems(r.Context(), h.S.DB, repo, []KataVersion{v}, true)
		if fail(w, err) {
			return
		}
		out.Check = items[0].Check
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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

// Patch: PATCH /api/v1/katas/{owner}/{name} with name and/or visibility; writers only (design
// Decision 1): both apply in one transaction, or neither. The answer is the kata under its new name.
func (h *Handlers) Patch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       *string           `json:"name"`
		Visibility *repos.Visibility `json:"visibility"`
	}
	err := httpx.ReadJSON(w, r, &req)
	if err == nil && req.Name == nil && req.Visibility == nil {
		err = errors.New("name or visibility is required")
	}
	if v := req.Visibility; err == nil && v != nil && *v != repos.VisibilityPrivate && *v != repos.VisibilitySignedIn {
		err = errors.New("visibility must be private or signed_in")
	}
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	repo, segment, u, ok := h.find(w, r)
	if !ok {
		return
	}
	if !repos.CanWrite(u, repo) {
		fail(w, ErrForbidden)
		return
	}
	ctx := r.Context()
	if req.Visibility != nil { // refuse a draft before renaming anything; drafts never become one again
		var k Kata
		if err := h.S.DB.WithContext(ctx).Take(&k, "id = ?", repo.ID).Error; fail(w, err) {
			return
		}
		if k.LatestVersionID == nil {
			fail(w, ErrDraft)
			return
		}
	}
	err = h.S.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rs := h.S.Repos.InTx(tx)
		if req.Name != nil {
			if err := rs.Rename(ctx, repo.ID, *req.Name); err != nil {
				return err
			}
		}
		if req.Visibility != nil {
			return rs.SetVisibility(ctx, repo.ID, *req.Visibility)
		}
		return nil
	})
	if fail(w, err) {
		return
	}
	if err := h.S.DB.WithContext(ctx).Take(repo, "id = ?", repo.ID).Error; fail(w, err) {
		return
	}
	d, err := h.detail(r, repo, segment, u)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}

// Delete: DELETE /api/v1/katas/{owner}/{name}; drafts only, writers only (design Decision 6). The
// katas row is locked so a concurrent first publish (Sync) either finishes first (409) or finds
// nothing.
func (h *Handlers) Delete(w http.ResponseWriter, r *http.Request) {
	repo, _, u, ok := h.find(w, r)
	if !ok {
		return
	}
	if !repos.CanWrite(u, repo) {
		fail(w, ErrForbidden)
		return
	}
	err := h.S.Repos.Delete(r.Context(), repo.ID, func(tx *gorm.DB) error {
		var k Kata
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&k, "id = ?", repo.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) { // a kata repo without its row is a draft
			return nil
		}
		if err == nil && k.LatestVersionID != nil {
			err = ErrPublished
		}
		return err
	})
	if !fail(w, err) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// listFilter is the WHERE clause (without the keyword) of GET /api/v1/katas over listFrom for u:
// published katas that are not private plus the drafts and private katas u may write, narrowed by
// owner, language, tool, topic, difficulty, license, maxMinutes and q from qp. A classification
// filter or maxMinutes compares with the NULL manifest of a draft and so drops it (design Decision 3).
func listFilter(u *identity.User, qp url.Values) (string, []any, error) {
	where, args := "r.kind = 'kata' AND (r.visibility = 'signed_in'", []any{}
	if u != nil && u.Status == identity.StatusActive { // drafts and private katas: writers only
		where += " OR r.owner_id = ? OR (r.owner_id IS NULL AND ?)"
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
			return "", nil, errors.New("difficulty must be beginner, intermediate or advanced")
		}
		add("v.manifest->>'difficulty' = ?", d)
	}
	if l := qp.Get("license"); l != "" {
		add("v.manifest->>'license' = ?", l)
	}
	if s := qp.Get("maxMinutes"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 10000 {
			return "", nil, errors.New("maxMinutes must be an integer from 1 to 10000")
		}
		add("(v.manifest->>'estimatedMinutes')::int <= ?", n)
	}
	words, wargs, err := listing.WordFilter(strings.TrimSpace(qp.Get("q")), "r.name")
	if err != nil {
		return "", nil, err
	}
	return where + words, append(args, wargs...), nil
}

// List: GET /api/v1/katas. Published katas that are not private, plus the drafts and private katas
// the caller may write, by cursor (after, newest only) or by offset with total (design Decision 4).
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	qp := r.URL.Query()
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }

	where, args, err := listFilter(u, qp)
	if err != nil {
		bad(err.Error())
		return
	}
	sort := qp.Get("sort")
	if sort == "" {
		sort = "newest"
	}
	order, ok := listing.BrowseOrder[sort]
	if !ok {
		bad("sort must be newest, title, popular or stars")
		return
	}
	offset := -1 // no offset: cursor paging, no total
	if s := qp.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			bad("offset must be 0 or more")
			return
		}
		offset = n
	}
	if a := qp.Get("after"); a != "" {
		id, err := uuid.Parse(a)
		switch {
		case err != nil:
			bad("after must be a kata id")
			return
		case offset >= 0:
			bad("after and offset exclude each other")
			return
		case sort != "newest":
			bad("after applies only to the newest order")
			return
		}
		where += " AND k.id < ?"
		args = append(args, id)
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

	ctx := r.Context()
	page := map[string]any{}
	if offset >= 0 {
		var total int
		if err := h.S.DB.WithContext(ctx).Raw(`SELECT count(*)`+listFrom+` WHERE `+where, args...).Scan(&total).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		var next *int
		if offset+limit < total {
			next = new(offset + limit)
		}
		page["total"], page["nextOffset"] = total, next
	}
	var rows []listRow
	err = h.S.DB.WithContext(ctx).Raw(summaryColumns+listFrom+order[0]+` WHERE `+where+` ORDER BY `+order[1]+` LIMIT ? OFFSET ?`,
		append(append([]any{repos.PlatformOwner}, args...), limit, max(offset, 0))...).Scan(&rows).Error
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	out := []Summary{}
	for _, row := range rows {
		s, err := row.summary()
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		out = append(out, s)
	}
	page["katas"] = out
	httpx.WriteJSON(w, http.StatusOK, page)
}

// setShortID fills the short id and <public URL>/k/<id>; a repo without its katas row has none.
func (d *Detail) setShortID(s *Service, id string) {
	if id != "" {
		d.ShortID, d.ShortURL = id, s.Repos.Cfg.PublicURL+"/k/"+id
	}
}

// ShortLink: GET /k/{id} and GET /k/{id}/{rest...}, 302 to /katas/<owner>/<name>[/rest][?query].
// Unknown and hidden katas answer 404, as a page for browsers.
func (h *Handlers) ShortLink(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	repo := &repos.Repository{}
	err := ErrNotFound
	if id, ok := parseShortID(r.PathValue("id")); ok {
		err = h.S.DB.WithContext(r.Context()).Take(repo, "id = (SELECT id FROM katas WHERE short_id = ?)", id).Error
	}
	if err == nil {
		err = visible(u, repo)
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
		if strings.Contains(r.Header.Get("Accept"), "text/html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, shortLinkNotFound)
			return
		}
		httpx.NotFound(w, r)
		return
	}
	if fail(w, err) {
		return
	}
	loc, err := Ref(r.Context(), h.S.DB, repo)
	if fail(w, err) {
		return
	}
	loc = "/katas/" + loc
	// The rest stays escaped as requested; the mux has already cleaned the path of dot segments.
	if p := strings.TrimPrefix(r.URL.EscapedPath(), "/k/"); strings.Contains(p, "/") {
		loc += p[strings.IndexByte(p, '/'):]
	}
	if r.URL.RawQuery != "" {
		loc += "?" + r.URL.RawQuery
	}
	w.Header().Set("Location", loc)
	w.WriteHeader(http.StatusFound)
}

const shortLinkNotFound = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Not found · Katalog</title></head>
<body><main><h1>No kata at this link</h1><p><a href="/katas">Browse the katalog</a></p></main></body></html>
`
