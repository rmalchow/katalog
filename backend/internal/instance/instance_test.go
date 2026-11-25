package instance

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
)

func TestSeeding(t *testing.T) {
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
	gdb := dbtest.New(t)
	err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "X", PasswordAuth: false, SelfSignup: true, ProfileVisibility: "public"})
	if err == nil {
		t.Fatal("want check violation")
	}
}

func TestVisibilityCheck(t *testing.T) {
	gdb := dbtest.New(t)
	err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "X", PasswordAuth: true, ProfileVisibility: "friends"})
	if err == nil {
		t.Fatal("want check violation for friends")
	}
}

func TestHandler(t *testing.T) {
	gdb := dbtest.New(t)
	seed := config.InstanceSeed{Name: "Dojo", PasswordAuth: true, ImprintURL: "https://e.x/i", ProfileVisibility: "signed_in"}
	if err := EnsureSeeded(context.Background(), gdb, seed); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(gdb, "curl -fsSL https://e.x/i.sh | sh", "https://www.e.x", "https://admin.e.x").ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	want := `{"name":"Dojo","passwordAuth":true,"selfSignup":false,"legal":{"imprint":"https://e.x/i","privacy":""},"cliInstall":"curl -fsSL https://e.x/i.sh | sh","urls":{"public":"https://www.e.x","admin":"https://admin.e.x"}}`
	if rec.Code != http.StatusOK || trim(rec.Body.String()) != want {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestHandlerNoAdmin(t *testing.T) {
	gdb := dbtest.New(t)
	if err := EnsureSeeded(context.Background(), gdb, config.InstanceSeed{Name: "D", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(gdb, "", "https://www.e.x", "").ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/instance", nil))
	if want := `"urls":{"public":"https://www.e.x","admin":null}}`; !strings.Contains(rec.Body.String(), want) {
		t.Fatal(rec.Body.String())
	}
}

func trim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}
