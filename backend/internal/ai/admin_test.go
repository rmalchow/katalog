package ai

import (
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func TestAdminGetFresh(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, nil)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	w := serve(s, admin, "GET", "/api/v1/admin/ai", "")
	v := decode[adminView](t, w)
	if w.Code != 200 || v.Settings.Provider != "off" || len(v.Settings.Models.Review) != 0 || v.Settings.ReviewMode != "on_submit" ||
		v.Status.State != "off" || v.APIKey.Set || v.SecretsKey || len(v.Locked) != 0 || v.Version != 1 {
		t.Fatal(w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"review":[]`) || !strings.Contains(w.Body.String(), `"prices":{}`) {
		t.Fatal("empty lists must be [] and {}", w.Body.String())
	}
	user := createUser(t, s.DB, identity.RoleUser)
	wantCode(t, serve(s, user, "GET", "/api/v1/admin/ai", ""), 403, "forbidden")
	wantCode(t, serve(s, user, "PATCH", "/api/v1/admin/ai", `{}`), 403, "forbidden")
	wantCode(t, serve(s, nil, "GET", "/api/v1/admin/ai/jobs", ""), 401, "unauthorized")
}

func TestAdminPatch(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	patch := func(body string) []byte {
		w := serve(s, admin, "PATCH", "/api/v1/admin/ai", body)
		return append([]byte{}, w.Body.Bytes()...)
	}
	e := wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"provider":"openai","baseUrl":""}`), 400, "invalid_settings")
	if !slices.Contains(e.Error.Fields, "baseUrl") {
		t.Fatal(e.Error.Fields)
	}
	wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"bogus":1}`), 400, "bad_request")
	wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"apiKey":""}`), 400, "bad_request")

	configure(t, s, admin, `,"limits":{"reviewsPerUserPerDay":3},"budget":{"monthlyUsd":50}`)
	v := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if v.Settings.Provider != "openai" || v.Settings.Limits.ReviewsPerUserPerDay != 3 || v.Settings.Limits.ReviewsPerSubmission != 1 ||
		*v.Settings.Budget.MonthlyUSD != 50 || v.Status.State != "ready" || v.Version != 2 || v.DerivedProviderName != "ollama:11434" {
		t.Fatalf("%+v", v)
	}
	// Arrays replace wholesale; limits and budget merge per key; null clears the cap.
	patch(`{"models":{"review":["a","b"]},"budget":{"monthlyUsd":null}}`)
	v = decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if strings.Join(v.Settings.Models.Review, ",") != "a,b" || v.Settings.Models.KataCheck[0] != "qwen3:4b" ||
		v.Settings.Budget.MonthlyUSD != nil || v.Settings.Budget.WarnPercent != 80 || v.Version != 3 {
		t.Fatalf("%+v", v.Settings)
	}
	// Reviews on without a model.
	e = wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"models":{"review":[]}}`), 400, "invalid_settings")
	if !slices.Contains(e.Error.Fields, "models.review") {
		t.Fatal(e.Error.Fields)
	}
	// A no-op PATCH bumps nothing.
	patch(`{"models":{"review":["a","b"]}}`)
	if v = decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", "")); v.Version != 3 {
		t.Fatal("no-op bumped the version", v.Version)
	}
}

func TestAdminKey(t *testing.T) {
	t.Parallel()
	logs := captureLogs(t)
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")

	w := serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"apiKey":"`+plainKey+`"}`)
	v := decode[adminView](t, w)
	if !v.APIKey.Set || *v.APIKey.Source != "stored" || *v.APIKey.Last4 != "4f2a" || *v.APIKey.UpdatedBy != admin.Handle ||
		!v.APIKey.Readable || v.APIKey.UpdatedAt == nil {
		t.Fatal(w.Body.String())
	}
	var ct []byte
	// Row().Scan: gorm's Scan reads a *[]byte as a slice of rows, one byte each.
	if err := s.DB.Raw(`SELECT ai_key_ciphertext FROM instance_settings`).Row().Scan(&ct); err != nil {
		t.Fatal(err)
	}
	if pt, err := Open(serverKey, ct); err != nil || string(pt) != plainKey {
		t.Fatal("ciphertext does not hold the key")
	}

	// Test connection uses the stored key; the 401 message is redacted.
	var gotKey string
	s.NewProvider = func(_ Settings, key string) provider.Provider { gotKey = key; return f }
	f.Push(provider.FakeStep{Err: &provider.Error{Kind: provider.KindAuth, Status: 401, Message: "status 401: invalid api key " + plainKey}})
	tw := serve(s, admin, "POST", "/api/v1/admin/ai/test", `{}`)
	if gotKey != plainKey || tw.Code != 200 || !strings.Contains(tw.Body.String(), `"provider_auth"`) {
		t.Fatal(tw.Code, tw.Body.String())
	}

	// Server key changed: unreadable, reported, nothing fails.
	s.SecretsKey = make([]byte, 32)
	v = decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if v.APIKey.Readable || !slices.Contains(v.Status.Problems, "api_key_unreadable") || v.Status.State != "not_ready" {
		t.Fatalf("%+v", v)
	}
	s.SecretsKey = serverKey

	// Replace, then remove (twice: idempotent).
	serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"apiKey":"test-key-not-real-1a2b"}`)
	w = serve(s, admin, "DELETE", "/api/v1/admin/ai/key", "")
	if v = decode[adminView](t, w); w.Code != 200 || v.APIKey.Set {
		t.Fatal(w.Body.String())
	}
	if w = serve(s, admin, "DELETE", "/api/v1/admin/ai/key", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}

	hist := serve(s, admin, "GET", "/api/v1/admin/instance/history?area=ai", "")
	body := hist.Body.String()
	// jsonb orders the keys of a change by length: {"new":…,"old":…,"field":…}
	if !strings.Contains(body, `"new":"…1a2b","old":"…4f2a"`) || !strings.Contains(body, `"new":null,"old":"…1a2b"`) {
		t.Fatal(body)
	}

	// The key never appears in a response, a history entry, a job row or the log.
	var jobs string
	s.DB.Raw(`SELECT COALESCE(string_agg(COALESCE(error_message, ''), ' '), '') FROM ai_jobs`).Scan(&jobs)
	for _, out := range []string{tw.Body.String(), body, jobs, logs.String(), serve(s, admin, "GET", "/api/v1/admin/ai/jobs", "").Body.String()} {
		if strings.Contains(out, plainKey) || strings.Contains(out, "test-key-not-real-1a2b") {
			t.Fatalf("key leaked: %s", out)
		}
	}
}

func TestAdminNoSecretsKey(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, nil)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"apiKey":"test-key-not-real"}`), 409, "secrets_key_missing")
}

func TestAdminLocked(t *testing.T) {
	t.Parallel()
	zdr, key := "zdr", "test-key-not-real-env1"
	s, _ := newSvc(t, config.AIEnv{DataPolicy: &zdr, APIKey: &key}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	e := wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"dataPolicy":"zdr"}`), 409, "set_by_environment")
	if strings.Join(e.Error.Fields, ",") != "dataPolicy" {
		t.Fatal(e.Error.Fields)
	}
	wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"apiKey":"x-not-real"}`), 409, "set_by_environment")
	wantCode(t, serve(s, admin, "DELETE", "/api/v1/admin/ai/key", ""), 409, "set_by_environment")
	wantCode(t, serve(s, admin, "POST", "/api/v1/admin/ai/test", `{"dataPolicy":"none"}`), 409, "set_by_environment")
	w := serve(s, admin, "GET", "/api/v1/admin/ai", "")
	v := decode[adminView](t, w)
	if v.Settings.DataPolicy != "zdr" || !slices.Contains(v.Locked, "dataPolicy") || !slices.Contains(v.Locked, "apiKey") ||
		*v.APIKey.Source != "environment" || v.APIKey.Last4 != nil || strings.Contains(w.Body.String(), key) {
		t.Fatal(w.Body.String())
	}
}

func TestAdminTestConnection(t *testing.T) {
	t.Parallel()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	wantCode(t, serve(s, admin, "POST", "/api/v1/admin/ai/test", `{}`), 409, "ai_off")

	var gotURL string
	s.NewProvider = func(st Settings, _ string) provider.Provider { gotURL = st.BaseURL; return f }
	f.Push(provider.FakeStep{Response: provider.Response{Raw: []byte(`{"ok":true}`), Usage: provider.Usage{Input: 41, Output: 7}}})
	w := serve(s, admin, "POST", "/api/v1/admin/ai/test",
		`{"provider":"openai","baseUrl":"http://ollama:11434/v1","models":{"review":["qwen3:4b"],"kataCheck":["qwen3:4b"]}}`)
	res := decode[struct{ Results []testResult }](t, w)
	if w.Code != 200 || len(res.Results) != 1 || !res.Results[0].OK || *res.Results[0].UsedModel != "qwen3:4b" || gotURL != "http://ollama:11434/v1" {
		t.Fatal(w.Body.String())
	}
	if req := f.Requests()[0]; req.Model != "qwen3:4b" || req.MaxOutputTokens != 64 || req.System != testSystem {
		t.Fatalf("%+v", req)
	}
	// Nothing stored; one test job recorded, with cost unknown (no price).
	if v := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", "")); v.Settings.Provider != "off" || v.Version != 1 {
		t.Fatal("test stored settings")
	}
	jobs := decode[struct {
		Jobs  []jobView
		Total int
	}](t, serve(s, admin, "GET", "/api/v1/admin/ai/jobs?kind=test", ""))
	if jobs.Total != 1 || jobs.Jobs[0].State != "done" || jobs.Jobs[0].CostSource != "unknown" || jobs.Jobs[0].User.Handle != admin.Handle ||
		jobs.Jobs[0].Usage.Input != 41 {
		t.Fatalf("%+v", jobs)
	}
}

func TestAdminJobsPaging(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	for range 3 {
		enqueue(t, s, kindFail, &admin.ID, "x")
	}
	f.Push(provider.Fail(provider.KindBadRequest, 404))
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	failed := decode[struct {
		Jobs       []jobView
		Total      int
		NextOffset *int
	}](t, serve(s, admin, "GET", "/api/v1/admin/ai/jobs?state=failed&limit=10", ""))
	if failed.Total != 1 || failed.Jobs[0].Error.Code != "provider_bad_request" || failed.NextOffset != nil {
		t.Fatalf("%+v", failed)
	}
	page := decode[struct {
		Jobs       []jobView
		Total      int
		NextOffset *int
	}](t, serve(s, admin, "GET", "/api/v1/admin/ai/jobs?limit=2", ""))
	if page.Total != 3 || len(page.Jobs) != 2 || *page.NextOffset != 2 || !page.Jobs[0].CreatedAt.After(page.Jobs[1].CreatedAt.Add(-1)) {
		t.Fatalf("%+v", page)
	}
	wantCode(t, serve(s, admin, "GET", "/api/v1/admin/ai/jobs?limit=101", ""), 400, "bad_request")
}

// Test connection also sends to each distinct escalation model (review-escalation Decision 9). Written,
// not run.
func TestAdminTestConnectionEscalationModels(t *testing.T) {
	t.Parallel()
	s, f := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	f.Fallback = func(provider.Request) (provider.Response, error) {
		return provider.Response{Raw: []byte(`{"ok":true}`)}, nil
	}
	w := serve(s, admin, "POST", "/api/v1/admin/ai/test", `{"provider":"openai","baseUrl":"http://ollama:11434/v1",
		"models":{"review":["qwen3:4b"],"kataCheck":["qwen3:4b"]},"escalation":{"review":"big","kataCheck":"big"}}`)
	res := decode[struct{ Results []testResult }](t, w)
	if w.Code != 200 || len(res.Results) != 2 || res.Results[1].Model != "big" {
		t.Fatal(w.Body.String())
	}
	var models []string
	for _, r := range f.Requests() {
		models = append(models, r.Model)
	}
	if strings.Join(models, ",") != "qwen3:4b,big" {
		t.Fatal(models)
	}
}

// Batching is gone (ai-cleanups Decision 4): a batch setting or a batch price is an unknown field.
func TestNoBatchSettings(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	for _, body := range []string{`{"batch":{"kataCheck":"off"}}`,
		`{"prices":{"m":{"input":1,"cachedInput":0,"output":1,"batchInput":0.5,"batchOutput":0.5}}}`} {
		if w := serve(s, admin, "PATCH", "/api/v1/admin/ai", body); w.Code != 400 {
			t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
	w := serve(s, admin, "GET", "/api/v1/admin/ai", "")
	if strings.Contains(w.Body.String(), "batch") {
		t.Fatal(w.Body.String())
	}
}
