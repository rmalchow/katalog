package questionnaires

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Error is a failure the api answers with its status and code; Message is safe to send.
type Error struct {
	Status        int
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var (
	errNotFound = &Error{http.StatusNotFound, "not_found", "not found"}
	errClosed   = &Error{http.StatusConflict, "questionnaire_closed", "the questionnaire is closed"}
	errOpen     = &Error{http.StatusConflict, "questionnaire_open", "the questionnaire is still open; decline it first"}
	errTooMany  = &Error{http.StatusTooManyRequests, "too_many_questionnaires",
		fmt.Sprintf("at most %d open questionnaires", MaxOpenPerUser)}
	errTooManyWaits = &Error{http.StatusTooManyRequests, "too_many_waits",
		fmt.Sprintf("at most %d waiting requests per user", maxWaitsPerUser)}
)

// lockForUpdate takes a row lock for the rest of the transaction.
var lockForUpdate = clause.Locking{Strength: "UPDATE"}

// Service creates, reads, answers and ends questionnaires. Every method takes the requesting user
// and treats questionnaires of anyone else as not found, administrators included.
type Service struct {
	DB        *gorm.DB
	hub       *events.Hub // wakes long-polls; nil disables waking (tests of other parts)
	repos     *repos.Service
	publicURL string

	sweepEvery time.Duration // RunSweep's period; a minute

	waitMu sync.Mutex
	waits  map[uuid.UUID]int // waiting requests per user in this process
}

// New returns the service. hub is the process's events hub (for the long-poll), reposSvc resolves
// kata links, publicURL makes the page URL <publicURL>/q/<id>.
func New(gdb *gorm.DB, hub *events.Hub, reposSvc *repos.Service, publicURL string) *Service {
	return &Service{DB: gdb, hub: hub, repos: reposSvc, publicURL: publicURL, sweepEvery: time.Minute,
		waits: map[uuid.UUID]int{}}
}

// Loaded is a questionnaire with what reads answer besides the row.
type Loaded struct {
	Questionnaire
	Kata      string                     // current "<owner>/<name>" of KataID or of a kata quiz's kata; "" without either
	Workspace string                     // current "<owner>/<name>" of WorkspaceID; "" without it
	Version   string                     // the kata quiz's version ("v1.1.0"); "" for other questionnaires
	Created   bool                       // Create made it (false: an open kata quiz questionnaire answered again)
	Answers   map[string]json.RawMessage // stored answers by question id; nil when not loaded (lists)
}

// URL is the questionnaire's page.
func (s *Service) URL(id uuid.UUID) string { return s.publicURL + "/q/" + id.String() }

// publish sends a questionnaire event to its owner: data names the questionnaire, its attempt when
// linked, plus extra. On a transaction it leaves with the commit.
func publish(ctx context.Context, tx *gorm.DB, typ string, q *Questionnaire, extra map[string]any) error {
	data := map[string]any{"questionnaire": q.ID}
	if q.AttemptID != nil {
		data["attempt"] = *q.AttemptID
	}
	for k, v := range extra {
		data[k] = v
	}
	return events.Publish(ctx, tx, events.Event{Type: typ, Users: []uuid.UUID{q.UserID}, Data: data})
}

// Create stores a questionnaire of user from a validated request. client is the creating client's
// label (oauth.ClientLabel): non-nil means a bearer token, which also gets the owner an inbox
// notification. The open limit, the links, the insert, the event and the notification share one
// transaction. A request with a quiz takes its content from the attempted version's quiz and, while
// a questionnaire for that attempt and quiz is open, answers it with Created false.
func (s *Service) Create(ctx context.Context, user *identity.User, client *string, req *CreateRequest) (*Loaded, error) {
	q := &Questionnaire{UserID: user.ID, Client: client, Title: req.Title, Intro: req.Intro,
		Questions: req.Questions, Status: StatusOpen}
	var kataPath, version string
	var existing *Questionnaire
	expiresIn := req.ExpiresIn
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialise one user's creations so concurrent ones cannot pass the limit together (and,
		// with the partial unique index as a backstop, cannot open one kata quiz twice).
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('questionnaires:' || ?))`, user.ID.String()).Error; err != nil {
			return err
		}
		if req.Quiz != "" {
			if _, _, _, err := s.links(ctx, tx, user, req); err != nil {
				return err
			}
			src, err := resolveQuiz(ctx, tx, *req.Attempt, req.Quiz)
			if err != nil {
				return err
			}
			if _, err := expireDue(ctx, tx, "attempt_id = ? AND quiz_id = ?", *req.Attempt, req.Quiz); err != nil {
				return err
			}
			if existing, err = openQuiz(ctx, tx, user.ID, *req.Attempt, req.Quiz); err != nil || existing != nil {
				kataPath, version = src.kata, src.version
				return err
			}
			if expiresIn, err = src.fill(q, req); err != nil {
				return err
			}
			kataPath, version = src.kata, src.version
		}
		var open int64
		if err := tx.Model(&Questionnaire{}).Where("user_id = ? AND status = ? AND expires_at > now()", user.ID, StatusOpen).
			Count(&open).Error; err != nil {
			return err
		}
		if open >= MaxOpenPerUser {
			return errTooMany
		}
		var err error
		var linked string
		if q.AttemptID, q.KataID, linked, err = s.links(ctx, tx, user, req); err != nil {
			return err
		}
		if req.Quiz == "" {
			kataPath = linked
		}
		if q.WorkspaceID, err = s.workspaceLink(ctx, user, req); err != nil {
			return err
		}
		var now time.Time
		if err := tx.Raw(`SELECT now()`).Scan(&now).Error; err != nil {
			return err
		}
		q.ExpiresAt = now.Add(expiresIn)
		if err := tx.Create(q).Error; err != nil {
			return err
		}
		if err := publish(ctx, tx, "questionnaire.created", q, nil); err != nil {
			return err
		}
		if client != nil {
			return notifyCreated(ctx, tx, q)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &Loaded{Questionnaire: *existing, Kata: kataPath, Version: version, Answers: map[string]json.RawMessage{}}, nil
	}
	if client != nil {
		notifications.Poke()
	}
	l := &Loaded{Questionnaire: *q, Kata: kataPath, Version: version, Created: true, Answers: map[string]json.RawMessage{}}
	if err := fillWorkspaces(ctx, s.DB, []*Loaded{l}); err != nil {
		return nil, err
	}
	return l, nil
}

// expireDue records every open questionnaire matching where (with args) whose expiry has passed as
// expired, and per row publishes questionnaire.expired and resolves its notification, all on tx.
// It returns how many it expired. Row locks make each expiry come back from exactly one caller.
func expireDue(ctx context.Context, tx *gorm.DB, where string, args ...any) (int, error) {
	var rows []Questionnaire
	q := `UPDATE questionnaires SET status = 'expired', ended_at = expires_at, updated_at = now()
		WHERE status = 'open' AND expires_at <= now()`
	if where != "" {
		q += " AND " + where
	}
	if err := tx.WithContext(ctx).Raw(q+` RETURNING id, user_id, attempt_id`, args...).Scan(&rows).Error; err != nil {
		return 0, err
	}
	for i := range rows {
		if err := endEffects(ctx, tx, &rows[i], StatusExpired); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// endEffects publishes the event of a final transition and resolves the inbox notification.
func endEffects(ctx context.Context, tx *gorm.DB, q *Questionnaire, st Status) error {
	if err := publish(ctx, tx, "questionnaire."+string(st), q, nil); err != nil {
		return err
	}
	return notifications.Resolve(ctx, tx, q.UserID, notificationKey(q.ID), map[string]any{"ended": string(st)})
}

// expireIfDue expires user's questionnaire id if it is open past its expiry (lazy expiry, so every
// read sees the effective status even before the sweep ran).
func (s *Service) expireIfDue(ctx context.Context, user, id uuid.UUID) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := expireDue(ctx, tx, "id = ? AND user_id = ?", id, user)
		return err
	})
}

// Get returns user's questionnaire id with its answers.
func (s *Service) Get(ctx context.Context, user *identity.User, id uuid.UUID) (*Loaded, error) {
	if err := s.expireIfDue(ctx, user.ID, id); err != nil {
		return nil, err
	}
	return s.load(ctx, s.DB, user.ID, id, false)
}

// load reads user's questionnaire id (not_found otherwise) with its kata path and answers; lock takes
// a row lock for a write transaction.
func (s *Service) load(ctx context.Context, tx *gorm.DB, user, id uuid.UUID, lock bool) (*Loaded, error) {
	gdb := tx.WithContext(ctx)
	if lock {
		gdb = gdb.Clauses(lockForUpdate)
	}
	var q Questionnaire
	if err := gdb.Where("id = ? AND user_id = ?", id, user).Take(&q).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errNotFound
	} else if err != nil {
		return nil, err
	}
	l := &Loaded{Questionnaire: q}
	paths, err := kataPaths(ctx, tx, []Questionnaire{q})
	if err != nil {
		return nil, err
	}
	if q.KataID != nil {
		l.Kata = paths[*q.KataID]
	}
	if err := fillQuizRefs(ctx, tx, []*Loaded{l}); err != nil {
		return nil, err
	}
	if err := fillWorkspaces(ctx, tx, []*Loaded{l}); err != nil {
		return nil, err
	}
	var answers []Answer
	if err := tx.WithContext(ctx).Where("questionnaire_id = ?", id).Find(&answers).Error; err != nil {
		return nil, err
	}
	l.Answers = make(map[string]json.RawMessage, len(answers))
	for _, a := range answers {
		l.Answers[a.QuestionID] = a.Value
	}
	return l, nil
}

// ListFilter selects questionnaires for List.
type ListFilter struct {
	Status        Status // "" for every status
	Attempt       LinkFilter
	Workspace     LinkFilter
	Limit, Offset int
}

// LinkFilter selects by one link: ID set for that one, None for questionnaires without the link,
// neither for any (profile-crumbs design.md Decision 7).
type LinkFilter struct {
	ID   *uuid.UUID
	None bool
}

// where adds the filter on column to q.
func (l LinkFilter) where(q *gorm.DB, column string) *gorm.DB {
	switch {
	case l.ID != nil:
		return q.Where(column+" = ?", *l.ID)
	case l.None:
		return q.Where(column + " IS NULL")
	}
	return q
}

// List returns a page of user's questionnaires, newest first, without answers, and the total.
func (s *Service) List(ctx context.Context, user *identity.User, f ListFilter) ([]Loaded, int64, error) {
	if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := expireDue(ctx, tx, "user_id = ?", user.ID)
		return err
	}); err != nil {
		return nil, 0, err
	}
	q := s.DB.WithContext(ctx).Model(&Questionnaire{}).Where("user_id = ?", user.ID)
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	q = f.Attempt.where(q, "attempt_id")
	q = f.Workspace.where(q, "workspace_id")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Questionnaire
	if err := q.Order("created_at DESC, id DESC").Limit(f.Limit).Offset(f.Offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	paths, err := kataPaths(ctx, s.DB, rows)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Loaded, len(rows))
	ptrs := make([]*Loaded, len(rows))
	for i, r := range rows {
		out[i] = Loaded{Questionnaire: r}
		ptrs[i] = &out[i]
		if r.KataID != nil {
			out[i].Kata = paths[*r.KataID]
		}
	}
	if err := fillQuizRefs(ctx, s.DB, ptrs); err != nil {
		return nil, 0, err
	}
	if err := fillWorkspaces(ctx, s.DB, ptrs); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// write runs f on user's questionnaire id, locked, in one transaction. A questionnaire open past its
// expiry is expired (and announced) in that transaction, and write answers questionnaire_closed
// after the commit. Unless allowFinal, a final questionnaire is questionnaire_closed too.
func (s *Service) write(ctx context.Context, user, id uuid.UUID, allowFinal bool, f func(tx *gorm.DB, l *Loaded) error) (*Loaded, error) {
	var l *Loaded
	expired := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		if l, err = s.load(ctx, tx, user, id, true); err != nil {
			return err
		}
		if n, err := expireDue(ctx, tx, "id = ?", id); err != nil {
			return err
		} else if n > 0 {
			expired = true
			return nil
		}
		if l.Status.Final() && !allowFinal {
			return errClosed
		}
		return f(tx, l)
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, errClosed
	}
	return l, nil
}

// SavedAnswer is the answer of a draft save.
type SavedAnswer struct {
	Question  string          `json:"question"`
	Value     json.RawMessage `json:"value"`
	UpdatedAt *time.Time      `json:"updatedAt,omitempty"`
}

// SaveAnswer stores (or, for an empty value, removes) the draft answer to question qid and
// publishes questionnaire.answered. An unknown question is not_found; a value that does not fit is
// a *FieldError.
func (s *Service) SaveAnswer(ctx context.Context, user *identity.User, id uuid.UUID, qid string, value json.RawMessage) (*SavedAnswer, error) {
	out := &SavedAnswer{Question: qid, Value: json.RawMessage("null")}
	_, err := s.write(ctx, user.ID, id, false, func(tx *gorm.DB, l *Loaded) error {
		var question *Question
		for i := range l.Questions {
			if l.Questions[i].ID == qid {
				question = &l.Questions[i]
			}
		}
		if question == nil {
			return &Error{http.StatusNotFound, "not_found", "no question " + qid}
		}
		v, err := CheckDraft(*question, value)
		if err != nil {
			return err
		}
		if v == nil {
			if err := tx.Where("questionnaire_id = ? AND question_id = ?", id, qid).Delete(&Answer{}).Error; err != nil {
				return err
			}
		} else {
			var at time.Time
			if err := tx.Raw(`INSERT INTO questionnaire_answers (questionnaire_id, question_id, value, created_at, updated_at)
				VALUES (?, ?, ?::jsonb, now(), now())
				ON CONFLICT (questionnaire_id, question_id) DO UPDATE SET value = EXCLUDED.value, updated_at = now()
				RETURNING updated_at`, id, qid, string(v)).Scan(&at).Error; err != nil {
				return err
			}
			out.Value, out.UpdatedAt = v, &at
		}
		return publish(ctx, tx, "questionnaire.answered", &l.Questionnaire, map[string]any{"question": qid})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// end moves l to the final status st, sets ended_at, and runs the end effects on tx.
func end(ctx context.Context, tx *gorm.DB, l *Loaded, st Status) error {
	var at time.Time
	if err := tx.Raw(`UPDATE questionnaires SET status = ?, ended_at = now(), updated_at = now() WHERE id = ? RETURNING ended_at`,
		st, l.ID).Scan(&at).Error; err != nil {
		return err
	}
	l.Status, l.EndedAt = st, &at
	return endEffects(ctx, tx, &l.Questionnaire, st)
}

// Submit makes the questionnaire submitted when its answers are complete; otherwise it answers
// 409 answers_incomplete naming the questions.
func (s *Service) Submit(ctx context.Context, user *identity.User, id uuid.UUID) (*Loaded, error) {
	return s.write(ctx, user.ID, id, false, func(tx *gorm.DB, l *Loaded) error {
		var inc *IncompleteError
		if err := CheckComplete(l.Questions, l.Answers); errors.As(err, &inc) {
			return &Error{http.StatusConflict, "answers_incomplete", inc.Error()}
		} else if err != nil {
			return err
		}
		return end(ctx, tx, l, StatusSubmitted)
	})
}

// Decline makes the questionnaire declined; the drafts stay with it.
func (s *Service) Decline(ctx context.Context, user *identity.User, id uuid.UUID) (*Loaded, error) {
	return s.write(ctx, user.ID, id, false, func(tx *gorm.DB, l *Loaded) error {
		return end(ctx, tx, l, StatusDeclined)
	})
}

// Cancel withdraws an open questionnaire. Cancelling a cancelled one answers it unchanged.
func (s *Service) Cancel(ctx context.Context, user *identity.User, id uuid.UUID) (*Loaded, error) {
	return s.write(ctx, user.ID, id, true, func(tx *gorm.DB, l *Loaded) error {
		switch l.Status {
		case StatusCancelled:
			return nil
		case StatusOpen:
			return end(ctx, tx, l, StatusCancelled)
		}
		return errClosed
	})
}

// Delete removes a final questionnaire with its answers and its inbox notification; an open one is
// questionnaire_open. One open past its expiry counts as final.
func (s *Service) Delete(ctx context.Context, user *identity.User, id uuid.UUID) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var q Questionnaire
		if err := tx.Clauses(lockForUpdate).Where("id = ? AND user_id = ?", id, user.ID).Take(&q).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return errNotFound
		} else if err != nil {
			return err
		}
		var due bool
		if err := tx.Raw(`SELECT expires_at <= now() FROM questionnaires WHERE id = ?`, id).Scan(&due).Error; err != nil {
			return err
		}
		if !q.Status.Final() && !due {
			return errOpen
		}
		if err := tx.Where("id = ?", id).Delete(&Questionnaire{}).Error; err != nil {
			return err
		}
		return notifications.DeleteKey(ctx, tx, user.ID, notificationKey(id))
	})
}
