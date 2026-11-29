package attempts

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// addAttempt inserts an attempt repository of owner with the given status at version v.
func addAttempt(t *testing.T, f *fixture, owner *identity.User, v *katas.KataVersion, status Status) {
	t.Helper()
	r := &repos.Repository{OwnerID: &owner.ID, Name: "attempt-" + uuid.NewString()[:8], Kind: repos.KindAttempt,
		Visibility: repos.VisibilitySignedIn}
	if err := f.s.DB.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	a := &Attempt{KataID: v.KataID, KataVersionID: v.ID, Status: status}
	a.ID = r.ID
	if status == StatusPassed {
		now, trust := time.Now(), "self_reported" // attempts_passed_trust: a passed attempt has a trust
		a.PassedAt, a.PassedTrust = &now, &trust
	}
	if err := f.s.DB.Create(a).Error; err != nil {
		t.Fatal(err)
	}
}

func TestPassedKataIDs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	ids, err := f.s.PassedKataIDs(ctx, f.bob.ID)
	if err != nil || ids == nil || len(ids) != 0 {
		t.Fatalf("empty: %v %v", ids, err)
	}

	v11 := addVersion(t, f.s.DB, f.kata, katas.Semver{Minor: 1}, strings.Repeat("2", 40), true)
	other, _ := publishKata(t, f.s.DB, f.alice, "other-kata")
	var otherV katas.KataVersion
	f.s.DB.Take(&otherV, "kata_id = ?", other.ID)

	for _, s := range []Status{StatusInProgress, StatusSubmitted, StatusNeedsCorrections} {
		addAttempt(t, f, f.bob, &otherV, s)
	}
	addAttempt(t, f, f.bob, f.v1, StatusPassed)
	addAttempt(t, f, f.bob, v11, StatusPassed)
	addAttempt(t, f, f.carol, &otherV, StatusPassed)

	ids, err = f.s.PassedKataIDs(ctx, f.bob.ID)
	if err != nil || len(ids) != 1 || ids[0] != f.kata.ID {
		t.Fatalf("bob: %v %v (want only %s)", ids, err, f.kata.ID)
	}
	ids, err = f.s.PassedKataIDs(ctx, f.carol.ID)
	if err != nil || fmt.Sprint(ids) != fmt.Sprint([]uuid.UUID{other.ID}) {
		t.Fatalf("carol: %v %v", ids, err)
	}
}
