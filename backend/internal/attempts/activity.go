package attempts

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/profiles"
)

// ActivityDay is one day with activity, counted per kind.
type ActivityDay struct {
	Date      string `json:"date"`
	Started   int    `json:"started"`
	Submitted int    `json:"submitted"`
	Passed    int    `json:"passed"`
	Published int    `json:"published"`
	Reviewed  int    `json:"reviewed"`
}

type ActivityTotals struct {
	KatasPassed       int `json:"katasPassed"`
	OpenAttempts      int `json:"openAttempts"`
	Submissions       int `json:"submissions"`
	VersionsPublished int `json:"versionsPublished"`
	ReviewsPosted     int `json:"reviewsPosted"`
	PracticeMinutes   int `json:"practiceMinutes"`
}

type Streaks struct {
	Current int `json:"current"`
	Longest int `json:"longest"`
}

type SlugCount struct {
	Slug  string `json:"slug"`
	Katas int    `json:"katas"`
}

type Coverage struct {
	Languages  []SlugCount    `json:"languages"`
	Tools      []SlugCount    `json:"tools"`
	Topics     []SlugCount    `json:"topics"`
	Difficulty map[string]int `json:"difficulty"`
}

// Activity is the response of GET /api/v1/me/activity.
type Activity struct {
	TimeZone string         `json:"timeZone"`
	From     string         `json:"from"`
	To       string         `json:"to"`
	Days     []ActivityDay  `json:"days"`
	Totals   ActivityTotals `json:"totals"`
	Streaks  Streaks        `json:"streaks"`
	Coverage Coverage       `json:"coverage"`
}

// event is one dated activity of a kind (started, submitted, passed, published, reviewed).
type event struct {
	Kind string
	At   time.Time
}

const dateFmt = "2006-01-02"

// civil is t's calendar day in loc as midnight UTC, so that days differ by exactly 24h.
func civil(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// bucket fills the window, days and streaks of a from events, today being now in loc. Pure, so the
// calendar logic is testable with any clock.
func bucket(a *Activity, events []event, now time.Time, loc *time.Location) {
	today := civil(now, loc)
	from := today.AddDate(0, 0, -(int(today.Weekday())+6)%7-52*7) // Monday 52 weeks before this week's
	a.From, a.To = from.Format(dateFmt), today.Format(dateFmt)

	byDay := map[time.Time]*ActivityDay{}
	for _, e := range events {
		d := civil(e.At, loc)
		if byDay[d] == nil {
			byDay[d] = &ActivityDay{Date: d.Format(dateFmt)}
		}
		c := byDay[d]
		switch e.Kind {
		case "started":
			c.Started++
		case "submitted":
			c.Submitted++
		case "passed":
			c.Passed++
		case "published":
			c.Published++
		case "reviewed":
			c.Reviewed++
		}
	}
	all := make([]time.Time, 0, len(byDay))
	for d := range byDay {
		all = append(all, d)
	}
	slices.SortFunc(all, func(x, y time.Time) int { return x.Compare(y) })

	a.Days = []ActivityDay{}
	run := 0
	for i, d := range all {
		if !d.Before(from) && !d.After(today) {
			a.Days = append(a.Days, *byDay[d])
		}
		if i > 0 && d.Sub(all[i-1]) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		a.Streaks.Longest = max(a.Streaks.Longest, run)
		// Grace day: a run ending yesterday is still current while today has no activity yet.
		if d.Equal(today) || (d.Equal(today.AddDate(0, 0, -1)) && byDay[today] == nil) {
			a.Streaks.Current = run
		}
	}
}

// cover fills coverage and practice time from the manifests of the passed katas, one per kata.
func cover(a *Activity, ms []manifest.Manifest) {
	a.Totals.KatasPassed = len(ms)
	langs, tools, topics := map[string]int{}, map[string]int{}, map[string]int{}
	a.Coverage.Difficulty = map[string]int{string(manifest.Beginner): 0, string(manifest.Intermediate): 0, string(manifest.Advanced): 0}
	for _, m := range ms {
		a.Totals.PracticeMinutes += m.EstimatedMinutes
		for _, s := range m.Languages {
			langs[s]++
		}
		for _, s := range m.Tools {
			tools[s]++
		}
		for _, s := range m.Topics {
			topics[s]++
		}
		if m.Difficulty != "" {
			a.Coverage.Difficulty[string(m.Difficulty)]++
		}
	}
	a.Coverage.Languages, a.Coverage.Tools, a.Coverage.Topics = ranked(langs), ranked(tools), ranked(topics)
}

// ranked orders counts by count descending, then slug. Never nil.
func ranked(counts map[string]int) []SlugCount {
	out := []SlugCount{}
	for s, n := range counts {
		out = append(out, SlugCount{s, n})
	}
	slices.SortFunc(out, func(x, y SlugCount) int { return cmp.Or(y.Katas-x.Katas, cmp.Compare(x.Slug, y.Slug)) })
	return out
}

// events reads all of userID's dated activity, of every kind.
// ponytail: reads every activity row of the user (hundreds to thousands); if that grows, group by
// UTC hour in SQL and bucket hours here (design Decision 3).
func (s *Service) events(ctx context.Context, userID uuid.UUID) ([]event, error) {
	var events []event
	err := s.DB.WithContext(ctx).Raw(`SELECT 'started' AS kind, a.created_at AS at FROM attempts a
			JOIN repositories r ON r.id = a.id WHERE r.owner_id = @u
		UNION ALL SELECT 'submitted', s.created_at FROM submissions s
			JOIN repositories r ON r.id = s.attempt_id WHERE r.owner_id = @u
		UNION ALL SELECT 'passed', a.passed_at FROM attempts a
			JOIN repositories r ON r.id = a.id WHERE r.owner_id = @u AND a.passed_at IS NOT NULL
		UNION ALL SELECT 'published', v.published_at FROM kata_versions v
			JOIN repositories r ON r.id = v.kata_id WHERE r.owner_id = @u AND v.published_at IS NOT NULL
		UNION ALL SELECT 'reviewed', rv.created_at FROM reviews rv
			WHERE rv.reviewer_id = @u AND rv.reviewer_kind = @human`,
		map[string]any{"u": userID, "human": ReviewerHuman}).Scan(&events).Error
	return events, err
}

// SharedActivity is the response of GET /api/v1/users/{handle}/activity: only what the heatmap
// shows. Its own type, so there is no totals or coverage field to forget to clear.
type SharedActivity struct {
	TimeZone string        `json:"timeZone"`
	From     string        `json:"from"`
	To       string        `json:"to"`
	Days     []ActivityDay `json:"days"`
	Streaks  Streaks       `json:"streaks"`
}

// SharedActivity is userID's days and streaks as in Activity, without the manifest/coverage query.
func (s *Service) SharedActivity(ctx context.Context, userID uuid.UUID, loc *time.Location, now time.Time) (*SharedActivity, error) {
	events, err := s.events(ctx, userID)
	if err != nil {
		return nil, err
	}
	a := &Activity{}
	bucket(a, events, now, loc)
	return &SharedActivity{TimeZone: loc.String(), From: a.From, To: a.To, Days: a.Days, Streaks: a.Streaks}, nil
}

// Activity aggregates userID's activity over all time, bucketed into days of loc with today = now.
func (s *Service) Activity(ctx context.Context, userID uuid.UUID, loc *time.Location, now time.Time) (*Activity, error) {
	db := s.DB.WithContext(ctx)
	events, err := s.events(ctx, userID)
	if err != nil {
		return nil, err
	}
	// The manifest of each passed kata's most recently passed version.
	var raw []struct{ Manifest []byte }
	if err := db.Raw(`SELECT DISTINCT ON (a.kata_id) v.manifest FROM attempts a
		JOIN repositories r ON r.id = a.id JOIN kata_versions v ON v.id = a.kata_version_id
		WHERE r.owner_id = ? AND a.passed_at IS NOT NULL
		ORDER BY a.kata_id, a.passed_at DESC`, userID).Scan(&raw).Error; err != nil {
		return nil, err
	}
	ms := make([]manifest.Manifest, len(raw))
	for i, b := range raw {
		if err := json.Unmarshal(b.Manifest, &ms[i]); err != nil {
			return nil, err
		}
	}

	a := &Activity{TimeZone: loc.String()}
	bucket(a, events, now, loc)
	cover(a, ms)
	// Open attempts: not passed and not abandoned (activity-open-excludes-abandoned); the events
	// cannot tell abandoned ones apart, so they are counted here.
	var open int64
	if err := db.Raw(`SELECT count(*) FROM attempts a JOIN repositories r ON r.id = a.id
		WHERE r.owner_id = ? AND a.passed_at IS NULL AND a.abandoned_at IS NULL`, userID).Scan(&open).Error; err != nil {
		return nil, err
	}
	a.Totals.OpenAttempts = int(open)
	for _, e := range events {
		switch e.Kind {
		case "submitted":
			a.Totals.Submissions++
		case "published":
			a.Totals.VersionsPublished++
		case "reviewed":
			a.Totals.ReviewsPosted++
		}
	}
	return a, nil
}

// location parses ?tz= (absent → UTC); false after writing a 400.
func location(w http.ResponseWriter, r *http.Request) (*time.Location, bool) {
	tz := r.URL.Query().Get("tz")
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" { // "Local" would be the server's zone, not a learner's
		httpx.Error(w, http.StatusBadRequest, "bad_request", "tz must be an IANA time zone name")
		return nil, false
	}
	return loc, true
}

// ActivityHandler: GET /api/v1/me/activity?tz=<IANA name>, the caller's own.
func (h *Handlers) ActivityHandler(w http.ResponseWriter, r *http.Request) {
	loc, ok := location(w, r)
	if !ok {
		return
	}
	u, _ := identity.UserFrom(r.Context())
	a, err := h.S.Activity(r.Context(), u.ID, loc, time.Now())
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, a)
	}
}

// SharedActivityHandler: GET /api/v1/users/{handle}/activity?tz=<IANA name>, for anyone who may see
// the profile. tz is checked first so a 400 tells nothing about the handle; a hidden profile and an
// opted-out user (unless it is the requester) look like a missing handle.
func (h *Handlers) SharedActivityHandler(w http.ResponseWriter, r *http.Request) {
	loc, ok := location(w, r)
	if !ok {
		return
	}
	viewer, _ := identity.UserFrom(r.Context())
	u, ok, err := profiles.Visible(r.Context(), h.S.DB, viewer, r.PathValue("handle"))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !ok || (!u.ShowActivity && (viewer == nil || viewer.ID != u.ID)) {
		httpx.NotFound(w, r)
		return
	}
	a, err := h.S.SharedActivity(r.Context(), u.ID, loc, time.Now())
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, a)
	}
}
