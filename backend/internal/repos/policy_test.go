package repos

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func TestRefUpdateCreatedDeleted(t *testing.T) {
	t.Parallel()
	for _, n := range []int{40, 64} {
		zero, id := strings.Repeat("0", n), strings.Repeat("a", n)
		u := RefUpdate{Ref: "refs/heads/main", Old: zero, New: id}
		if !u.Created() || u.Deleted() {
			t.Errorf("%d: create: Created=%v Deleted=%v", n, u.Created(), u.Deleted())
		}
		u = RefUpdate{Ref: "refs/heads/main", Old: id, New: zero}
		if u.Created() || !u.Deleted() {
			t.Errorf("%d: delete: Created=%v Deleted=%v", n, u.Created(), u.Deleted())
		}
		u = RefUpdate{Ref: "refs/heads/main", Old: id, New: "0" + id[1:]}
		if u.Created() || u.Deleted() {
			t.Errorf("%d: move: Created=%v Deleted=%v", n, u.Created(), u.Deleted())
		}
	}
}

func user(role identity.Role, status identity.Status) *identity.User {
	return &identity.User{Model: db.Model{ID: uuid.New()}, Role: role, Status: status}
}

func TestAccess(t *testing.T) {
	t.Parallel()
	owner := user(identity.RoleUser, identity.StatusActive)
	other := user(identity.RoleUser, identity.StatusActive)
	admin := user(identity.RoleAdmin, identity.StatusActive)
	disabledOwner := user(identity.RoleUser, identity.StatusDisabled)
	disabledAdmin := user(identity.RoleAdmin, identity.StatusDisabled)
	repo := func(owner *identity.User, vis Visibility) *Repository {
		r := &Repository{Kind: KindKata, Visibility: vis}
		if owner != nil {
			r.OwnerID = &owner.ID
		}
		return r
	}
	cases := []struct {
		name        string
		u           *identity.User
		r           *Repository
		read, write bool
	}{
		{"user signed_in: owner", owner, repo(owner, VisibilitySignedIn), true, true},
		{"user signed_in: other", other, repo(owner, VisibilitySignedIn), true, false},
		{"user signed_in: admin", admin, repo(owner, VisibilitySignedIn), true, false},
		{"user private: owner", owner, repo(owner, VisibilityPrivate), true, true},
		{"user private: other", other, repo(owner, VisibilityPrivate), false, false},
		{"user private: admin", admin, repo(owner, VisibilityPrivate), false, false},
		{"platform signed_in: user", other, repo(nil, VisibilitySignedIn), true, false},
		{"platform signed_in: admin", admin, repo(nil, VisibilitySignedIn), true, true},
		{"platform private: user", other, repo(nil, VisibilityPrivate), false, false},
		{"platform private: admin", admin, repo(nil, VisibilityPrivate), true, true},
		{"disabled owner", disabledOwner, repo(disabledOwner, VisibilityPrivate), false, false},
		{"disabled owner signed_in", disabledOwner, repo(disabledOwner, VisibilitySignedIn), false, false},
		{"disabled admin platform", disabledAdmin, repo(nil, VisibilitySignedIn), false, false},
		{"pending user", user(identity.RoleUser, identity.StatusPending), repo(nil, VisibilitySignedIn), false, false},
	}
	for _, c := range cases {
		if got := CanRead(c.u, c.r); got != c.read {
			t.Errorf("%s: CanRead = %v, want %v", c.name, got, c.read)
		}
		if got := CanWrite(c.u, c.r); got != c.write {
			t.Errorf("%s: CanWrite = %v, want %v", c.name, got, c.write)
		}
	}
}

var (
	zero40 = strings.Repeat("0", 40)
	a40    = strings.Repeat("a", 40)
	b40    = strings.Repeat("b", 40)
)

func TestCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	owner := user(identity.RoleUser, identity.StatusActive)
	kata := &Repository{OwnerID: &owner.ID, Kind: KindKata, Visibility: VisibilitySignedIn}
	attempt := &Repository{OwnerID: &owner.ID, Kind: KindAttempt, Visibility: VisibilityPrivate}

	var p Policy
	p.Protect(KindKata, "refs/tags/v*")
	var seen []Push
	p.AddRule(func(_ context.Context, push Push) []Rejection {
		seen = append(seen, push)
		return []Rejection{{Ref: "refs/heads/main", Reason: "rule says no"}}
	})

	t.Run("non-owner", func(t *testing.T) {
		seen = nil
		got := p.Check(ctx, Push{Repo: kata, User: user(identity.RoleUser, identity.StatusActive),
			Updates: []RefUpdate{{Ref: "refs/tags/v1", Old: a40, New: b40}}})
		want := []Rejection{{Ref: "", Reason: reasonNoWrite}}
		if !reflect.DeepEqual(got, want) || seen != nil {
			t.Fatalf("got %v (rule calls %d), want %v and no rule call", got, len(seen), want)
		}
	})

	t.Run("protection then rules", func(t *testing.T) {
		seen = nil
		push := Push{Repo: kata, User: owner, Updates: []RefUpdate{
			{Ref: "refs/tags/v1", Old: a40, New: b40},    // move: rejected
			{Ref: "refs/tags/v2", Old: a40, New: zero40}, // delete: rejected
			{Ref: "refs/tags/v3", Old: zero40, New: a40}, // create: allowed
			{Ref: "refs/tags/v4/x", Old: a40, New: b40},  // `*` does not cross `/`
			{Ref: "refs/heads/main", Old: a40, New: b40}, // unmatched
		}}
		got := p.Check(ctx, push)
		want := []Rejection{
			{Ref: "refs/tags/v1", Reason: reasonProtected},
			{Ref: "refs/tags/v2", Reason: reasonProtected},
			{Ref: "refs/heads/main", Reason: "rule says no"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		if len(seen) != 1 || !reflect.DeepEqual(seen[0], push) {
			t.Fatalf("rule saw %v, want the push once", seen)
		}
	})

	t.Run("other kind unaffected", func(t *testing.T) {
		got := p.Check(ctx, Push{Repo: attempt, User: owner,
			Updates: []RefUpdate{{Ref: "refs/tags/v1", Old: a40, New: zero40}}})
		want := []Rejection{{Ref: "refs/heads/main", Reason: "rule says no"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want only the rule's rejection", got)
		}
	})
}

func TestProtectBadPatternPanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("Protect(\"refs/[\") did not panic")
		}
	}()
	var p Policy
	p.Protect(KindKata, "refs/[")
}

func TestPushed(t *testing.T) {
	t.Parallel()
	var calls []string
	var p Policy
	p.OnPushed(func(context.Context, Push) { calls = append(calls, "first"); panic("boom") })
	p.OnPushed(func(context.Context, Push) { calls = append(calls, "second") })
	recErr := errors.New("db down")
	err := p.Pushed(context.Background(), Push{Repo: &Repository{}}, func(context.Context) error {
		calls = append(calls, "record")
		return recErr
	})
	if want := []string{"record", "first", "second"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls %v, want %v", calls, want)
	}
	if !errors.Is(err, recErr) {
		t.Fatalf("err %v, want the recorder's", err)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	cases := []struct {
		owner *uuid.UUID
		name  string
		kind  Kind
		vis   Visibility
		ok    bool
	}{
		{&id, "go-worker-pool", KindKata, VisibilitySignedIn, true},
		{nil, "reviewer", KindAgent, VisibilityPrivate, true},
		{&id, "x", "nope", VisibilitySignedIn, false},
		{&id, "x", KindKata, "public", false},
		{&id, "Bad", KindKata, VisibilitySignedIn, false},
		{&id, "a--b", KindKata, VisibilitySignedIn, false},
		{&id, strings.Repeat("a", 101), KindKata, VisibilitySignedIn, false},
		{&id, strings.Repeat("a", 100), KindKata, VisibilitySignedIn, true},
		{&id, "reviewer", KindAgent, VisibilityPrivate, false},
		{&id, "ws", KindWorkspace, VisibilitySignedIn, false},
		{&id, "ws", KindWorkspace, VisibilityPrivate, true},
	}
	for _, c := range cases {
		if err := validate(c.owner, c.name, c.kind, c.vis); (err == nil) != c.ok {
			t.Errorf("validate(%v, %q, %q, %q) = %v, want ok=%v", c.owner != nil, c.name, c.kind, c.vis, err, c.ok)
		}
	}
}
