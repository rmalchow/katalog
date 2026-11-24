package repos

import (
	"context"
	"log/slog"
	"path"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// RefUpdate is one line of a push: move Ref from Old to New (hex object ids).
type RefUpdate struct {
	Ref string `json:"ref"`
	Old string `json:"old"`
	New string `json:"new"`
}

// Created: Old is all zeros (any id length, so SHA-1 and SHA-256 repos both work).
func (u RefUpdate) Created() bool { return zeroID(u.Old) }

// Deleted: New is all zeros.
func (u RefUpdate) Deleted() bool { return zeroID(u.New) }

func zeroID(s string) bool { return s != "" && strings.Trim(s, "0") == "" }

type Push struct {
	Repo    *Repository
	User    *identity.User
	Updates []RefUpdate
	// Quarantine is the pre-receive quarantine directory name (tmp_objdir-incoming-…) holding the
	// pushed objects until the hook accepts them; empty otherwise. Pass it to Tree to read them.
	Quarantine string
}

// Rejection: Ref empty means the push as a whole.
type Rejection struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

type Rule func(ctx context.Context, p Push) []Rejection

const (
	reasonNoWrite   = "you may not push to this repository"
	reasonProtected = "protected ref: it cannot be moved or deleted"
)

// Policy decides pushes (pre-receive) and reacts to them (post-receive). Later changes register
// on it at wiring time; the zero value is ready to use.
type Policy struct {
	protected map[Kind][]string
	rules     []Rule
	observers []func(context.Context, Push)
}

// Protect forbids moving or deleting refs matching pattern (path.Match syntax, `*` does not cross
// `/`) in repos of kind k; creating them stays allowed. A bad pattern is a wiring bug: it panics.
// ponytail: no `**`; add it when a rule needs it.
func (p *Policy) Protect(k Kind, pattern string) {
	if _, err := path.Match(pattern, ""); err != nil {
		panic("repos: bad protected ref pattern " + pattern + ": " + err.Error())
	}
	if p.protected == nil {
		p.protected = map[Kind][]string{}
	}
	p.protected[k] = append(p.protected[k], pattern)
}

func (p *Policy) AddRule(r Rule) { p.rules = append(p.rules, r) }

func (p *Policy) OnPushed(f func(ctx context.Context, p Push)) {
	p.observers = append(p.observers, f)
}

// Check returns every rejection of the push: write permission first (alone if it fails), then
// protected refs, then registered rules in order. Empty means accepted.
func (p *Policy) Check(ctx context.Context, push Push) []Rejection {
	if !CanWrite(push.User, push.Repo) {
		return []Rejection{{Reason: reasonNoWrite}}
	}
	var out []Rejection
	for _, u := range push.Updates {
		if u.Created() {
			continue
		}
		for _, pat := range p.protected[push.Repo.Kind] {
			if ok, _ := path.Match(pat, u.Ref); ok {
				out = append(out, Rejection{Ref: u.Ref, Reason: reasonProtected})
				break
			}
		}
	}
	for _, r := range p.rules {
		out = append(out, r(ctx, push)...)
	}
	return out
}

// Pushed runs after the refs moved: record (the service's pushed_at update) first, then every
// observer in order, each error logged and swallowed so one cannot block the next. The recorder's
// error is returned, after the observers ran.
func (p *Policy) Pushed(ctx context.Context, push Push, record func(context.Context) error) error {
	err := record(ctx)
	for _, f := range p.observers {
		func() {
			defer func() {
				if r := recover(); r != nil {
					slog.ErrorContext(ctx, "push observer panicked", "repo", push.Repo.ID, "panic", r)
				}
			}()
			f(ctx, push)
		}()
	}
	return err
}
