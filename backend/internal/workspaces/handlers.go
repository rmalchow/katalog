package workspaces

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Handlers are the HTTP endpoints of Service.
type Handlers struct{ S *Service }

var refSyntax = regexp.MustCompile(`^([a-z0-9-]+/)?[a-z0-9]+(-[a-z0-9]+)*$`)

// fail maps a service error to the response; true when err was non-nil.
func fail(w http.ResponseWriter, err error) bool {
	var inv *repos.InvalidError
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrInvalidObjective):
		badRequest(w, ErrInvalidObjective.Error())
	case errors.Is(err, ErrUnknownPersona):
		httpx.Error(w, http.StatusBadRequest, "unknown_persona", "unknown persona")
	case errors.Is(err, ErrUnknownAgent):
		httpx.Error(w, http.StatusBadRequest, "unknown_agent", "unknown agent")
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_repository", inv.Msg)
	case errors.Is(err, repos.ErrExists):
		httpx.Error(w, http.StatusConflict, "repository_exists", "a repository with this owner and name exists")
	case errors.Is(err, repos.ErrGitUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "git_unavailable", "git hosting is unavailable")
	case errors.Is(err, ErrNotFound):
		httpx.NotFound(w, nil)
	default:
		httpx.Internal(w, err)
	}
	return true
}

func badRequest(w http.ResponseWriter, msg string) {
	httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
}

// validRef reports whether s is a persona or agent reference; the empty string is not.
func validRef(s string) bool { return refSyntax.MatchString(strings.ToLower(s)) }

// listItems answers GET /personas and /agents (table is a constant) with platform-owned entries by name.
func (h *Handlers) listItems(w http.ResponseWriter, r *http.Request, table string) {
	items := []item{}
	err := h.S.DB.WithContext(r.Context()).Raw(`SELECT ? AS owner, r.name, x.title, x.summary FROM `+table+` x
		JOIN repositories r ON r.id = x.id WHERE r.owner_id IS NULL ORDER BY r.name`, repos.PlatformOwner).Scan(&items).Error
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{table: items})
	}
}

// Personas: GET /api/v1/personas.
func (h *Handlers) Personas(w http.ResponseWriter, r *http.Request) { h.listItems(w, r, "personas") }

// Agents: GET /api/v1/agents.
func (h *Handlers) Agents(w http.ResponseWriter, r *http.Request) { h.listItems(w, r, "agents") }

// Persona: GET /api/v1/personas/{owner}/{name}; platform personas only.
func (h *Handlers) Persona(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !strings.EqualFold(r.PathValue("owner"), repos.PlatformOwner) {
		httpx.NotFound(w, r)
		return
	}
	var rows []personaDetail
	err := h.S.DB.WithContext(r.Context()).Raw(`SELECT r.name, p.title, p.summary, p.instructions, p.commit_sha AS commit
		FROM personas p JOIN repositories r ON r.id = p.id WHERE r.owner_id IS NULL AND r.name = ?`, name).Scan(&rows).Error
	if fail(w, err) {
		return
	}
	if len(rows) == 0 {
		httpx.NotFound(w, r)
		return
	}
	d := rows[0]
	d.Owner, d.CloneURL = repos.PlatformOwner, h.S.Repos.CloneURL(repos.PlatformOwner, name)
	httpx.WriteJSON(w, http.StatusOK, d)
}

// Create: POST /api/v1/workspaces.
func (h *Handlers) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Persona   string `json:"persona"`
		Agent     string `json:"agent"`
		Objective string `json:"objective"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		badRequest(w, err.Error())
		return
	}
	if req.Name == "" || !validRef(req.Persona) || !validRef(req.Agent) {
		badRequest(w, "name, persona and agent are required; persona and agent are <name> or <owner>/<name>")
		return
	}
	u, _ := identity.UserFrom(r.Context())
	v, err := h.S.Create(r.Context(), u, req.Name, req.Persona, req.Agent, req.Objective)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusCreated, newWorkspaceJSON(v, false))
	}
}

// List: GET /api/v1/workspaces, newest first, narrowed by ?q and ?outdated and paged by ?offset and
// ?limit (unpaged without limit, so the CLI's plain request still gets every workspace).
// ponytail: filters and pages in memory, because outdated is a Go digest and a user owns a handful of
// workspaces; filtering the stored columns in SQL is the upgrade if lists ever grow large.
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	text, outdated := q.Get("q"), q.Get("outdated")
	if utf8.RuneCountInString(text) > 500 {
		badRequest(w, "q must be at most 500 characters")
		return
	}
	if outdated != "" && outdated != "true" && outdated != "false" {
		badRequest(w, "outdated must be true or false")
		return
	}
	offset, limit := 0, -1
	if s := q.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			badRequest(w, "offset must be 0 or more")
			return
		}
		offset = n
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			badRequest(w, "limit must be 1 to 100")
			return
		}
		limit = n
	}
	u, _ := identity.UserFrom(r.Context())
	vs, err := h.S.List(r.Context(), u)
	if fail(w, err) {
		return
	}
	words := listing.Words(text)
	out := make([]workspaceJSON, 0, len(vs))
	for i := range vs {
		v := &vs[i]
		hay := strings.ToLower(strings.Join([]string{v.Name, v.Objective, v.Persona.Name, v.Persona.Title, v.Agent.Name, v.Agent.Title}, " "))
		if outdated != "" && (outdated == "true") != v.Outdated || !allIn(words, hay) {
			continue
		}
		out = append(out, newWorkspaceJSON(v, false))
	}
	total := len(out)
	out = out[min(offset, total):]
	var next *int
	if limit >= 0 && offset+limit < total {
		out, next = out[:limit], new(offset+limit)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"workspaces": out, "total": total, "nextOffset": next})
}

// allIn reports whether every word occurs case-insensitively in the lower-cased hay.
func allIn(words []string, hay string) bool {
	for _, w := range words {
		if !strings.Contains(hay, strings.ToLower(w)) {
			return false
		}
	}
	return true
}

// Get: GET /api/v1/workspaces/{id}.
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	u, _ := identity.UserFrom(r.Context())
	v, err := h.S.Get(r.Context(), u, id)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, newWorkspaceJSON(v, false))
	}
}

// Update: PATCH /api/v1/workspaces/{id}; the body must carry objective, the only editable field
// (design.md Decision 4).
func (h *Handlers) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	var req struct {
		Objective *string `json:"objective"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		badRequest(w, err.Error())
		return
	}
	if req.Objective == nil {
		badRequest(w, "objective is required")
		return
	}
	u, _ := identity.UserFrom(r.Context())
	v, err := h.S.SetObjective(r.Context(), u, id, *req.Objective)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, newWorkspaceJSON(v, false))
	}
}

// Delete: DELETE /api/v1/workspaces/{id}; 204 (design.md Decision 5).
func (h *Handlers) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if !fail(w, h.S.Delete(r.Context(), u, id)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// Regenerate: POST /api/v1/workspaces/{id}/regenerate; the body may be empty.
func (h *Handlers) Regenerate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	var req struct {
		Persona string `json:"persona"`
		Agent   string `json:"agent"`
	}
	br := bufio.NewReader(r.Body)
	if _, err := br.Peek(1); err != io.EOF { // empty body: keep both
		r.Body = io.NopCloser(br)
		if err := httpx.ReadJSON(w, r, &req); err != nil {
			badRequest(w, err.Error())
			return
		}
	}
	if (req.Persona != "" && !validRef(req.Persona)) || (req.Agent != "" && !validRef(req.Agent)) {
		badRequest(w, "persona and agent are <name> or <owner>/<name>")
		return
	}
	u, _ := identity.UserFrom(r.Context())
	v, err := h.S.Regenerate(r.Context(), u, id, req.Persona, req.Agent)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, newWorkspaceJSON(v, true))
	}
}
