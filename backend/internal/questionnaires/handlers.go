package questionnaires

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
)

type handlers struct{ s *Service }

func bad(w http.ResponseWriter, msg string) {
	httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
}

// fail answers err: the service's *Error with its status, validation failures as 400, else 500.
func fail(w http.ResponseWriter, err error) {
	var e *Error
	var fe *FieldError
	switch {
	case errors.As(err, &e):
		httpx.Error(w, e.Status, e.Code, e.Message)
	case errors.As(err, &fe):
		bad(w, fe.Error())
	case errors.Is(err, ErrTooLarge):
		httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "request body too large")
	default:
		httpx.Internal(w, err)
	}
}

// readBody reads at most MaxBodyBytes; a larger body is ErrTooLarge.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, ErrTooLarge
	}
	return b, err
}

// bearer reports whether the request came with a bearer token rather than a session.
func bearer(r *http.Request) bool {
	c, ok := oauth.CredentialFrom(r.Context())
	return ok && c != nil
}

// pathID parses {id}; false (after answering 404) when it is not a uuid.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return uuid.Nil, false
	}
	return id, true
}

func user(r *http.Request) *identity.User {
	u, _ := identity.UserFrom(r.Context())
	return u
}

// view shapes the questionnaire object. withAnswers adds answers per the withholding rule: a
// session sees every answer and the answered count; a token sees answers only once submitted and
// never the count. Lists pass withAnswers false.
func (s *Service) view(l *Loaded, isBearer, withAnswers bool) map[string]any {
	v := map[string]any{
		"id": l.ID, "url": s.URL(l.ID), "status": l.Status, "title": l.Title, "intro": l.Intro,
		"questions": l.Questions, "client": l.Client, "attempt": l.AttemptID, "kata": nil,
		"workspace": nil, "workspaceId": l.WorkspaceID,
		"quiz": l.QuizID, "version": nil, "fetchedAt": nil,
		"createdAt": l.CreatedAt.UTC(), "expiresAt": l.ExpiresAt.UTC(),
	}
	if l.Kata != "" {
		v["kata"] = l.Kata
	}
	if l.Workspace != "" {
		v["workspace"] = l.Workspace
	}
	if l.Version != "" {
		v["version"] = l.Version
	}
	if l.FetchedAt != nil {
		v["fetchedAt"] = l.FetchedAt.UTC()
	}
	if l.EndedAt != nil {
		v["endedAt"] = l.EndedAt.UTC()
		if l.Status == StatusSubmitted {
			v["submittedAt"] = l.EndedAt.UTC()
		}
	}
	if withAnswers && (!isBearer || l.Status == StatusSubmitted) {
		answers := l.Answers
		if answers == nil {
			answers = map[string]json.RawMessage{}
		}
		v["answers"] = answers
		if !isBearer {
			v["answered"] = len(answers)
		}
	}
	return v
}

// resultView shapes GET …/result: id and status, plus the expiry while open, the answers and submission
// time once submitted, the end time otherwise.
func resultView(l *Loaded) map[string]any {
	v := map[string]any{"id": l.ID, "status": l.Status}
	switch {
	case l.Status == StatusOpen:
		v["expiresAt"] = l.ExpiresAt.UTC()
	case l.Status == StatusSubmitted:
		v["submittedAt"] = l.EndedAt.UTC()
		if l.FetchedAt != nil {
			v["fetchedAt"] = l.FetchedAt.UTC()
		}
		answers := l.Answers
		if answers == nil {
			answers = map[string]json.RawMessage{}
		}
		v["answers"] = answers
	case l.EndedAt != nil:
		v["endedAt"] = l.EndedAt.UTC()
	}
	return v
}

// create: POST /api/v1/questionnaires.
func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	req, err := ParseCreate(body)
	if err != nil {
		fail(w, err)
		return
	}
	l, err := h.s.Create(r.Context(), user(r), oauth.ClientLabel(r.Context()), req)
	if err != nil {
		fail(w, err)
		return
	}
	status := http.StatusCreated
	if !l.Created {
		status = http.StatusOK // the open questionnaire of this attempt and kata quiz
	}
	httpx.WriteJSON(w, status, h.s.view(l, bearer(r), true))
}

// get: GET /api/v1/questionnaires/{id}.
func (h handlers) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := h.s.Get(r.Context(), user(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	if !h.fetched(w, r, l) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.s.view(l, bearer(r), true))
}

// fetched records a bearer read of a submitted questionnaire's answers (fetchedAt); false after
// answering an error.
func (h handlers) fetched(w http.ResponseWriter, r *http.Request, l *Loaded) bool {
	if !bearer(r) {
		return true
	}
	if err := h.s.MarkFetched(r.Context(), user(r), l); err != nil {
		fail(w, err)
		return false
	}
	return true
}

// writeResult answers GET …/result with l, recording a bearer's fetch of its answers.
func (h handlers) writeResult(w http.ResponseWriter, r *http.Request, l *Loaded) {
	if h.fetched(w, r, l) {
		httpx.WriteJSON(w, http.StatusOK, resultView(l))
	}
}

// list: GET /api/v1/questionnaires?status=&attempt=<id>|none&workspace=<id>|none&limit=1..100&offset=.
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ListFilter{Limit: 20}
	switch st := Status(q.Get("status")); st {
	case "", StatusOpen, StatusSubmitted, StatusDeclined, StatusCancelled, StatusExpired:
		f.Status = st
	default:
		bad(w, "status must be open, submitted, declined, cancelled or expired")
		return
	}
	for _, l := range []struct {
		name string
		dst  *LinkFilter
	}{{"attempt", &f.Attempt}, {"workspace", &f.Workspace}} {
		v := q.Get(l.name)
		switch {
		case v == "":
		case v == "none":
			l.dst.None = true
		default:
			id, err := uuid.Parse(v)
			if err != nil {
				bad(w, l.name+" must be an id or none")
				return
			}
			l.dst.ID = &id
		}
	}
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad(w, "limit must be 1 to 100")
			return
		}
		f.Limit = n
	}
	if o := q.Get("offset"); o != "" {
		n, err := strconv.Atoi(o)
		if err != nil || n < 0 {
			bad(w, "offset must be 0 or more")
			return
		}
		f.Offset = n
	}
	rows, total, err := h.s.List(r.Context(), user(r), f)
	if err != nil {
		fail(w, err)
		return
	}
	items := make([]map[string]any, len(rows))
	for i := range rows {
		items[i] = h.s.view(&rows[i], bearer(r), false)
	}
	var next *int
	if n := f.Offset + len(rows); int64(n) < total {
		next = &n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "nextOffset": next})
}

// answer: PUT /api/v1/questionnaires/{id}/answers/{q} {"value": …} (session only, by the oauth
// middleware).
func (h handlers) answer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	body, err := readBody(w, r)
	if err != nil {
		fail(w, err)
		return
	}
	var req struct {
		Value json.RawMessage `json:"value"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		bad(w, `body must be {"value": <answer>}`)
		return
	}
	a, err := h.s.SaveAnswer(r.Context(), user(r), id, r.PathValue("q"), req.Value)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a)
}

// transition answers one of submit, decline and cancel.
func (h handlers) transition(f func(context.Context, *identity.User, uuid.UUID) (*Loaded, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		l, err := f(r.Context(), user(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, h.s.view(l, bearer(r), true))
	}
}

// remove: DELETE /api/v1/questionnaires/{id} → 204.
func (h handlers) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.s.Delete(r.Context(), user(r), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
