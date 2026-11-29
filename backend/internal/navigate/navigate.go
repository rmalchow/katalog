// Package navigate serves POST /api/v1/navigate: the agent asks the user's following tabs to show a
// Katalog page (follow-agent design.md Decisions 3-5). The request names a target from a closed set,
// never a URL; the api checks the resource as its own endpoint would, builds the path and a label
// from stored data, and publishes a navigate event to the user's following streams only.
package navigate

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
	"gitlab.rand0m.me/share/katalog/backend/internal/profiles"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	// Limit is how many navigate requests a user may make per Window on one api process.
	Limit  = 10
	Window = time.Minute
	maxQ   = 200
)

// Request is the body of POST /api/v1/navigate.
type Request struct {
	Target string `json:"target"`
	ID     string `json:"id,omitempty"`
	Kata   string `json:"kata,omitempty"`
	Tab    string `json:"tab,omitempty"`
	Q      string `json:"q,omitempty"`
	Handle string `json:"handle,omitempty"`
}

// Answer is the response: where the page is, what it is called, and whether a tab follows.
type Answer struct {
	URL   string `json:"url"`
	Path  string `json:"path"`
	Label string `json:"label"`
	Shown bool   `json:"shown"`
	Tabs  int    `json:"tabs"`
}

// Service resolves targets and publishes navigate events.
type Service struct {
	DB        *gorm.DB
	Repos     *repos.Service
	PublicURL string

	now    func() time.Time
	mu     sync.Mutex
	recent map[uuid.UUID][]time.Time
}

// New returns a Service; publicURL is the www origin the answer's url starts with.
func New(gdb *gorm.DB, rs *repos.Service, publicURL string) *Service {
	return &Service{DB: gdb, Repos: rs, PublicURL: strings.TrimRight(publicURL, "/"), now: time.Now, recent: map[uuid.UUID][]time.Time{}}
}

// Mount registers the endpoint on the inner api mux.
func Mount(api *http.ServeMux, s *Service) {
	api.Handle("POST /api/v1/navigate", identity.RequireUser(http.HandlerFunc(s.handle)))
}

// errBad is a 400 with its message; errNotFound a 404.
type errBad string

func (e errBad) Error() string { return string(e) }

var errNotFound = errors.New("not found")

// allow counts one request of user and reports whether it is within the limit.
func (s *Service) allow(user uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	cut := now.Add(-Window)
	kept := s.recent[user][:0]
	for _, t := range s.recent[user] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	// Drop idle users so the map does not grow with every user ever seen.
	for u, ts := range s.recent {
		if u != user && (len(ts) == 0 || !ts[len(ts)-1].After(cut)) {
			delete(s.recent, u)
		}
	}
	if len(kept) >= Limit {
		s.recent[user] = kept
		return false
	}
	s.recent[user] = append(kept, now)
	return true
}

func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	if !s.allow(u.ID) {
		httpx.Error(w, http.StatusTooManyRequests, "too_many_requests", "at most 10 navigate requests per minute")
		return
	}
	var req Request
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	a, err := s.Navigate(r.Context(), u, oauth.ClientLabel(r.Context()), req)
	var bad errBad
	switch {
	case errors.As(err, &bad):
		httpx.Error(w, http.StatusBadRequest, "bad_request", bad.Error())
	case errors.Is(err, errNotFound):
		httpx.NotFound(w, r)
	case err != nil:
		httpx.Internal(w, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, a)
	}
}

// Navigate resolves req for u, counts u's following tabs and, when there are any, publishes navigate.
func (s *Service) Navigate(ctx context.Context, u *identity.User, client *string, req Request) (*Answer, error) {
	path, label, err := s.Resolve(ctx, u, req)
	if err != nil {
		return nil, err
	}
	tabs, err := events.Following(ctx, s.DB, u.ID)
	if err != nil {
		return nil, err
	}
	if tabs > 0 {
		var c any
		if client != nil {
			c = *client
		}
		if err := events.Publish(ctx, s.DB, events.Event{Type: events.Navigate, Users: []uuid.UUID{u.ID},
			Data: map[string]any{"path": path, "label": label, "client": c}}); err != nil {
			return nil, err
		}
	}
	return &Answer{URL: s.PublicURL + path, Path: path, Label: label, Shown: tabs > 0, Tabs: tabs}, nil
}

var (
	segmentRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	kataTabs  = map[string]string{"": "", "overview": "", "files": "/files", "reviews": "/reviews"}
)

// fields lists which optional fields each target takes; anything else set is a 400.
var fields = map[string]string{
	"dashboard": "", "katas": "q", "kata": "kata tab", "my-katas": "", "attempts": "", "attempt": "id",
	"workspaces": "", "workspace": "id", "questionnaires": "", "questionnaire": "id", "profile": "handle",
}

// Resolve checks req and returns the page's path and label (design Decision 3).
func (s *Service) Resolve(ctx context.Context, u *identity.User, req Request) (path, label string, err error) {
	allowed, ok := fields[req.Target]
	if !ok {
		return "", "", errBad("target must be one of dashboard, katas, kata, my-katas, attempts, attempt, workspaces, workspace, questionnaires, questionnaire, profile")
	}
	for name, v := range map[string]string{"id": req.ID, "kata": req.Kata, "tab": req.Tab, "q": req.Q, "handle": req.Handle} {
		if v != "" && !strings.Contains(" "+allowed+" ", " "+name+" ") {
			return "", "", errBad("target " + req.Target + " takes no " + name)
		}
	}
	db := s.DB.WithContext(ctx)
	switch req.Target {
	case "dashboard":
		return "/dashboard", "Dashboard", nil
	case "my-katas":
		return "/katas/mine", "My katas", nil
	case "attempts":
		return "/katas/attempts", "My attempts", nil
	case "workspaces":
		return "/" + u.Handle + "/workspaces", "Workspaces", nil
	case "questionnaires":
		// profile-crumbs design.md Decision 8: no Questionnaires tab any more; kept for older clients.
		return "/" + u.Handle, "@" + u.Handle, nil
	case "katas":
		q := strings.TrimSpace(req.Q)
		if len([]rune(q)) > maxQ {
			return "", "", errBad("q must be at most 200 characters")
		}
		if q == "" {
			return "/katas", "Katas", nil
		}
		return "/katas?" + url.Values{"q": {q}}.Encode(), "Katas matching “" + q + "”", nil
	case "kata":
		return s.kata(ctx, u, req)
	case "attempt", "workspace", "questionnaire":
		id, err := uuid.Parse(req.ID)
		if err != nil {
			return "", "", errBad("id must be a UUID")
		}
		var name string
		var q *gorm.DB
		switch req.Target {
		case "attempt": // any signed-in user may read an attempt
			q = db.Raw("SELECT r.name FROM attempts a JOIN repositories r ON r.id = a.id WHERE a.id = ?", id)
		case "workspace":
			q = db.Raw("SELECT r.name FROM workspaces w JOIN repositories r ON r.id = w.id WHERE w.id = ? AND w.owner_id = ?", id, u.ID)
		default:
			q = db.Raw("SELECT title FROM questionnaires WHERE id = ? AND user_id = ?", id, u.ID)
		}
		var rows []string
		if err := q.Scan(&rows).Error; err != nil {
			return "", "", err
		}
		if len(rows) == 0 {
			return "", "", errNotFound
		}
		name = rows[0]
		switch req.Target {
		case "attempt":
			return "/attempts/" + id.String(), "Attempt " + name, nil
		case "workspace":
			return "/" + u.Handle + "/workspaces/" + id.String(), "Workspace " + name, nil
		default:
			return "/q/" + id.String(), name, nil
		}
	case "profile":
		h := identity.NormalizeHandle(req.Handle)
		if h == "" {
			h = u.Handle
		}
		if !segmentRE.MatchString(h) {
			return "", "", errBad("handle is not a valid handle")
		}
		p, ok, err := profiles.Visible(ctx, s.DB, u, h)
		if err != nil {
			return "", "", err
		}
		if !ok {
			return "", "", errNotFound
		}
		return "/" + p.Handle, "@" + p.Handle, nil
	}
	return "", "", errBad("unknown target")
}

// kata resolves {"kata":"owner/name","tab":…} to a kata u may see (katas' visible rule), following
// a rename to the current name.
func (s *Service) kata(ctx context.Context, u *identity.User, req Request) (string, string, error) {
	tab, ok := kataTabs[req.Tab]
	if !ok {
		return "", "", errBad("tab must be overview, files or reviews")
	}
	owner, name, ok := strings.Cut(req.Kata, "/")
	owner = identity.NormalizeHandle(owner)
	if !ok || !segmentRE.MatchString(owner) || !segmentRE.MatchString(name) {
		return "", "", errBad("kata must be <owner>/<name>")
	}
	repo, err := s.Repos.Lookup(ctx, owner, name)
	if errors.Is(err, repos.ErrNotFound) {
		repo, err = s.Repos.Redirect(ctx, owner, name)
	}
	if errors.Is(err, repos.ErrNotFound) {
		return "", "", errNotFound
	}
	if err != nil {
		return "", "", err
	}
	if repo.Kind != repos.KindKata || (repo.Visibility != repos.VisibilitySignedIn && !repos.CanWrite(u, repo)) {
		return "", "", errNotFound
	}
	full := owner + "/" + repo.Name
	return "/katas/" + full + tab, full, nil
}
