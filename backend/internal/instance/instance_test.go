package instance

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/downloads"
)

func TestSeeding(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	ctx := context.Background()
	first := config.InstanceSeed{Name: "Dojo", PasswordAuth: true, SelfSignup: true, ProfileVisibility: "private"}
	if err := EnsureSeeded(ctx, gdb, first); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSeeded(ctx, gdb, config.InstanceSeed{Name: "Other", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	s, err := Get(ctx, gdb)
	if err != nil || s.Name != "Dojo" || !s.SelfSignup || s.ProfileVisibility != "private" {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestConcurrentSeed(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "A", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var n int64
	gdb.Model(&Settings{}).Count(&n)
	if n != 1 {
		t.Fatalf("rows = %d", n)
	}
}

func TestCheckConstraint(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "X", PasswordAuth: false, SelfSignup: true, ProfileVisibility: "public"})
	if err == nil {
		t.Fatal("want check violation")
	}
}

func TestVisibilityCheck(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "X", PasswordAuth: true, ProfileVisibility: "friends"})
	if err == nil {
		t.Fatal("want check violation for friends")
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	seed := config.InstanceSeed{Name: "Dojo", PasswordAuth: true, ImprintURL: "https://e.x/i", ProfileVisibility: "signed_in"}
	if err := EnsureSeeded(context.Background(), gdb, seed); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(gdb, "curl -fsSL https://e.x/i.sh | sh", "https://www.e.x", downloads.Store{}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	want := `{"name":"Dojo","passwordAuth":true,"selfSignup":false,"legal":{"imprint":"https://e.x/i","privacy":""},"cliInstall":"curl -fsSL https://e.x/i.sh | sh","cliVersion":null,"installScript":null,"urls":{"public":"https://www.e.x","admin":"https://www.e.x/admin"},"stats":{"learners":null}}`
	if rec.Code != http.StatusOK || trim(rec.Body.String()) != want {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestHandlerNoAdmin(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "D", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(gdb, "", "https://www.e.x", downloads.Store{Dir: t.TempDir()}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	if want := `"cliVersion":null,"installScript":null,"urls":{"public":"https://www.e.x","admin":"https://www.e.x/admin"},"stats":{"learners":null}}`; !strings.Contains(rec.Body.String(), want) {
		t.Fatal(rec.Body.String())
	}
}

func TestHandlerServedCLI(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "D", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	v := "dev-20261125T101200-a1b2c3d"
	vdir := filepath.Join(dir, "katalog", v)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		t.Fatal(err)
	}
	sums := ""
	for _, b := range downloads.Binaries {
		sums += strings.Repeat("a", 64) + "  " + b + "\n"
		if err := os.WriteFile(filepath.Join(vdir, b), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.WriteFile(filepath.Join(vdir, "SHA256SUMS"), []byte(sums), 0o644),
		os.WriteFile(filepath.Join(dir, "katalog", "current"), []byte(v+"\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(gdb, "", "https://www.katalog.acmealias.org", downloads.Store{Dir: dir}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	if want := `"cliVersion":"dev-20261125T101200-a1b2c3d","installScript":"https://www.katalog.acmealias.org/install.sh"`; !strings.Contains(rec.Body.String(), want) {
		t.Fatal(rec.Body.String())
	}
}

// addUsers inserts n users with the given status (handles prefixed so calls do not collide).
func addUsers(t *testing.T, gdb *gorm.DB, prefix, status string, n int) {
	t.Helper()
	err := gdb.Exec(`INSERT INTO users (id, handle, status, created_at, updated_at)
		SELECT gen_random_uuid(), ? || g, ?, now(), now() FROM generate_series(1, ?) g`, prefix, status, n).Error
	if err != nil {
		t.Fatal(err)
	}
}

func learners(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var body struct {
		Stats struct {
			Learners *int64 `json:"learners"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Stats.Learners == nil {
		return "null"
	}
	return strconv.FormatInt(*body.Stats.Learners, 10)
}

func TestHandlerLearnerThreshold(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "D", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	addUsers(t, gdb, "a", "active", LearnerThreshold-1)
	addUsers(t, gdb, "d", "disabled", 3)
	addUsers(t, gdb, "p", "pending", 2)
	if got := learners(t, Handler(gdb, "", "https://www.e.x", downloads.Store{})); got != "null" {
		t.Fatalf("below the threshold: learners = %s, want null", got)
	}
	addUsers(t, gdb, "b", "active", 1)
	if got := learners(t, Handler(gdb, "", "https://www.e.x", downloads.Store{})); got != strconv.Itoa(LearnerThreshold) {
		t.Fatalf("at the threshold: learners = %s, want %d", got, LearnerThreshold)
	}
}

func TestHandlerLearnerCache(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "D", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	addUsers(t, gdb, "a", "active", LearnerThreshold)
	clock := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	h := handler(gdb, "", "https://www.e.x", downloads.Store{}, &statsCache{now: func() time.Time { return clock }})
	if got := learners(t, h); got != "50" {
		t.Fatalf("learners = %s", got)
	}
	addUsers(t, gdb, "b", "active", 1)
	clock = clock.Add(statsTTL - time.Second)
	if got := learners(t, h); got != "50" {
		t.Fatalf("within the TTL: learners = %s, want the cached 50", got)
	}
	clock = clock.Add(time.Second)
	if got := learners(t, h); got != "51" {
		t.Fatalf("after the TTL: learners = %s, want 51", got)
	}
}

func trim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}
