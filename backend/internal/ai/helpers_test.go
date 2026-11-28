package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/ai/untrusted"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// newSvc returns a Service on a fresh migrated schema with seeded instance settings, a Fake
// provider for every client it builds and instant chain sleeps.
func newSvc(t *testing.T, env config.AIEnv, secretsKey []byte) (*Service, *provider.Fake) {
	t.Helper()
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "Katalog", PasswordAuth: true,
		ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	s := New(gdb, env, secretsKey)
	f := provider.NewFake()
	s.NewProvider = func(Settings, string) provider.Provider { return f }
	s.Sleep = func(context.Context, time.Duration) error { return nil }
	return s, f
}

var userSeq atomic.Int64

func createUser(t *testing.T, gdb *gorm.DB, role identity.Role) *identity.User {
	t.Helper()
	n := userSeq.Add(1)
	now := time.Now()
	email := "u" + uuid.NewString()[:8] + "@example.com"
	u := &identity.User{Handle: "user" + string(rune('a'+n%26)) + uuid.NewString()[:6], Email: &email, EmailVerifiedAt: &now,
		Role: role, Status: identity.StatusActive}
	if err := gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// serve calls the mounted AI routes as u (nil: anonymous).
func serve(s *Service, u *identity.User, method, target, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Mount(mux, s)
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%d %s: %v", w.Code, w.Body.String(), err)
	}
	return v
}

type errBody struct {
	Error struct {
		Code   string   `json:"code"`
		Fields []string `json:"fields"`
	} `json:"error"`
}

func wantCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) errBody {
	t.Helper()
	e := decode[errBody](t, w)
	if w.Code != status || e.Error.Code != code {
		t.Fatalf("want %d %s, got %d %s", status, code, w.Code, w.Body.String())
	}
	return e
}

// captureLogs sends slog output to a buffer for the rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

var okSchema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"},"flags":{"type":"array","items":{"type":"string"}}},"required":["ok"],"additionalProperties":false}`)

// Test kinds: testFail (review list, budget Fail) and testWait (check list, budget Wait). Their Run
// fences the payload's "file" and calls the chain once.
const (
	kindFail = "test_fail"
	kindWait = "test_wait"
)

var registerOnce sync.Once

type testPayload struct {
	Path string `json:"path"`
	File string `json:"file"`
}

func registerTestKinds() {
	registerOnce.Do(func() {
		run := func(ctx context.Context, job Job, call Caller) (Outcome, error) {
			var p testPayload
			_ = json.Unmarshal(job.Payload, &p)
			text, _ := untrusted.StripInvisible(p.File)
			res, err := call(ctx, provider.Request{
				System:   "Judge the file.\n\n" + untrusted.FenceRules,
				Volatile: untrusted.Fence(untrusted.Nonce(), p.Path, text),
				Schema:   okSchema, SchemaName: "katalog_test", MaxOutputTokens: 64,
			}, nil)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{Result: json.RawMessage(res.Raw)}, nil
		}
		// ai_calls.task allows only the ledger's tasks, not these kinds' names.
		Register(Kind{Name: kindFail, Task: provider.TaskReview, Budget: Fail, Run: run, UsageTask: func(Job) string { return TaskReview }})
		Register(Kind{Name: kindWait, Task: provider.TaskKataCheck, Budget: Wait, Run: run, UsageTask: func(Job) string { return TaskKataCheck }})
	})
}

// configure stores an openai provider at Ollama with one model per task and optional patch fields.
func configure(t *testing.T, s *Service, admin *identity.User, extra string) {
	t.Helper()
	body := `{"provider":"openai","baseUrl":"http://ollama:11434/v1","models":{"review":["qwen3:4b"],"kataCheck":["qwen3:4b"]}` + extra + `}`
	if w := serve(s, admin, "PATCH", "/api/v1/admin/ai", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func enqueue(t *testing.T, s *Service, kind string, user *uuid.UUID, file string) Job {
	t.Helper()
	var j Job
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		j, err = s.Enqueue(t.Context(), tx, EnqueueInput{Kind: kind, UserID: user, Payload: testPayload{"pool.go", file}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func jobState(t *testing.T, s *Service, id uuid.UUID) Job {
	t.Helper()
	j, err := getJob(t.Context(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return j
}
