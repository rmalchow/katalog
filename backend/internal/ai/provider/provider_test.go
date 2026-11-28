package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testKey = "test-key-not-real-4f2a"

var okSchema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)

func testRequest() Request {
	return Request{Task: TaskTest, System: "sys", Stable: "stable", Volatile: "volatile", SchemaName: "katalog_test",
		Schema: okSchema, MaxOutputTokens: 64}
}

// recorder is an httptest server answering with handler and keeping every request body.
type recorder struct {
	mu     sync.Mutex
	bodies []map[string]any
	paths  []string
	auth   []string
	srv    *httptest.Server
}

func newRecorder(t *testing.T, handler func(i int, w http.ResponseWriter)) *recorder {
	rec := &recorder{}
	rec.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		rec.mu.Lock()
		rec.bodies = append(rec.bodies, m)
		rec.paths = append(rec.paths, r.URL.Path)
		rec.auth = append(rec.auth, r.Header.Get("Authorization")+r.Header.Get("X-Api-Key"))
		i := len(rec.bodies) - 1
		rec.mu.Unlock()
		handler(i, w)
	}))
	t.Cleanup(rec.srv.Close)
	return rec
}

func noTools(t *testing.T, body map[string]any) {
	t.Helper()
	for _, f := range []string{"tools", "tool_choice", "functions", "function_call", "mcp_servers"} {
		if _, ok := body[f]; ok {
			t.Fatalf("request carries %s: %v", f, body)
		}
	}
}

func oaOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"model":"m-used","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}],
		"usage":{"prompt_tokens":41,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":1},"cost":0.000152}}`)
}

func TestOpenAIRequest(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) { oaOK(w) })
	c := NewOpenAI(rec.srv.URL+"/v1/", testKey, PolicyZDR, nil)
	r := testRequest()
	r.Model = "m"
	resp, err := c.Complete(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Raw) != `{"ok":true}` || resp.Model != "m-used" || resp.Usage != (Usage{40, 1, 7, 0}) || *resp.CostUSD != 0.000152 {
		t.Fatalf("%+v", resp)
	}
	b := rec.bodies[0]
	noTools(t, b)
	if rec.paths[0] != "/v1/chat/completions" || rec.auth[0] != "Bearer "+testKey {
		t.Fatal(rec.paths[0], rec.auth[0])
	}
	rf := b["response_format"].(map[string]any)
	js := rf["json_schema"].(map[string]any)
	if rf["type"] != "json_schema" || js["name"] != "katalog_test" || js["strict"] != true || js["schema"] == nil {
		t.Fatalf("%v", rf)
	}
	msgs := b["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["content"] != "sys" || msgs[1].(map[string]any)["content"] != "stable\n\nvolatile" {
		t.Fatalf("%v", msgs)
	}
	// Not OpenRouter: no provider or usage fields whatever the policy.
	if _, ok := b["provider"]; ok {
		t.Fatal("provider field sent to a non-OpenRouter host")
	}
	if _, ok := b["usage"]; ok {
		t.Fatal("usage field sent to a non-OpenRouter host")
	}
}

func TestOpenAINoKeyNoHeader(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) { oaOK(w) })
	r := testRequest()
	r.Model = "qwen3:4b"
	if _, err := NewOpenAI(rec.srv.URL, "", PolicyNone, nil).Complete(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if rec.auth[0] != "" {
		t.Fatal("authorization sent without a key")
	}
}

func TestOpenRouterDataPolicy(t *testing.T) {
	for _, tc := range []struct {
		policy string
		want   string
	}{
		{PolicyNone, `{"require_parameters":true}`},
		{PolicyNoTraining, `{"data_collection":"deny","require_parameters":true}`},
		{PolicyZDR, `{"data_collection":"deny","require_parameters":true,"zdr":true}`},
	} {
		c := NewOpenAI("https://openrouter.ai/api/v1", testKey, tc.policy, nil)
		b := c.body(Request{Model: "x", Schema: okSchema}, false)
		got, _ := json.Marshal(b.Provider)
		if string(got) != tc.want {
			t.Errorf("%s: %s", tc.policy, got)
		}
		if b.Usage["include"] != true {
			t.Errorf("%s: usage.include missing", tc.policy)
		}
	}
	if p := openRouterProvider("https://api.openai.com/v1", PolicyZDR); p != nil {
		t.Fatal("policy sent to OpenAI")
	}
}

func TestOpenAIDowngrade(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		if i == 0 {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"response_format json_schema is not supported"}}`)
			return
		}
		oaOK(w)
	})
	c := NewOpenAI(rec.srv.URL, "", PolicyNone, nil)
	r := testRequest()
	r.Model = "m"
	for range 2 {
		if _, err := c.Complete(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if len(rec.bodies) != 3 {
		t.Fatalf("%d calls", len(rec.bodies))
	}
	for i, want := range []string{"json_schema", "json_object", "json_object"} {
		if got := rec.bodies[i]["response_format"].(map[string]any)["type"]; got != want {
			t.Errorf("call %d: %v", i, got)
		}
	}
}

func TestOpenAIErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		header string
		body   string
		kind   Kind
		retry  time.Duration
	}{
		{401, "", `{"error":"invalid api key ` + testKey + `"}`, KindAuth, 0},
		{429, "2", `{}`, KindRateLimited, 2 * time.Second},
		{503, "", `{}`, KindServer, 0},
		{404, "", `{"error":"model not found"}`, KindBadRequest, 0},
	} {
		rec := newRecorder(t, func(_ int, w http.ResponseWriter) {
			if tc.header != "" {
				w.Header().Set("Retry-After", tc.header)
			}
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		})
		r := testRequest()
		r.Model = "m"
		_, err := NewOpenAI(rec.srv.URL, testKey, PolicyNone, nil).Complete(t.Context(), r)
		pe, ok := err.(*Error)
		if !ok || pe.Kind != tc.kind || pe.Status != tc.status || pe.RetryAfter != tc.retry {
			t.Fatalf("%d: %#v", tc.status, err)
		}
		if strings.Contains(pe.Message, testKey) || strings.Contains(pe.Error(), testKey) {
			t.Fatalf("key in error text: %s", pe.Message)
		}
	}
}

func TestOpenAIRefusal(t *testing.T) {
	for _, body := range []string{
		`{"choices":[{"finish_reason":"content_filter","message":{"content":null}}]}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":null,"refusal":"I can't help"}}]}`,
	} {
		rec := newRecorder(t, func(_ int, w http.ResponseWriter) { io.WriteString(w, body) })
		r := testRequest()
		r.Model = "m"
		_, err := NewOpenAI(rec.srv.URL, "", PolicyNone, nil).Complete(t.Context(), r)
		if pe, ok := err.(*Error); !ok || pe.Kind != KindRefused || pe.Code() != "model_refused" {
			t.Fatalf("%v", err)
		}
	}
}

func TestAnthropicRequest(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-x","stop_reason":"end_turn",
			"content":[{"type":"text","text":"{\"ok\":true}"}],
			"usage":{"input_tokens":30,"cache_creation_input_tokens":5,"cache_read_input_tokens":100,"output_tokens":7}}`)
	})
	c := NewAnthropic(rec.srv.URL, testKey, nil)
	r := testRequest()
	r.Model = "claude-x"
	resp, err := c.Complete(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Raw) != `{"ok":true}` || resp.Usage != (Usage{35, 100, 7, 0}) || resp.CostUSD != nil || resp.Model != "claude-x" {
		t.Fatalf("%+v", resp)
	}
	b := rec.bodies[0]
	noTools(t, b)
	if rec.paths[0] != "/v1/messages" || !strings.Contains(rec.auth[0], testKey) {
		t.Fatal(rec.paths[0])
	}
	oc := b["output_config"].(map[string]any)["format"].(map[string]any)
	if oc["type"] != "json_schema" || oc["schema"] == nil {
		t.Fatalf("%v", oc)
	}
	content := b["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if len(content) != 2 || content[0].(map[string]any)["cache_control"] == nil || content[1].(map[string]any)["cache_control"] != nil {
		t.Fatalf("%v", content)
	}
	if sys := b["system"].([]any)[0].(map[string]any)["text"]; sys != "sys" {
		t.Fatal(sys)
	}
}

func TestAnthropicRefusalAndAuth(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		if i == 0 {
			io.WriteString(w, `{"id":"m","type":"message","role":"assistant","model":"c","stop_reason":"refusal","content":[],"usage":{"input_tokens":1,"output_tokens":0}}`)
			return
		}
		w.WriteHeader(401)
		io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	})
	c := NewAnthropic(rec.srv.URL, testKey, nil)
	r := testRequest()
	r.Model = "c"
	if _, err := c.Complete(t.Context(), r); err.(*Error).Kind != KindRefused {
		t.Fatal(err)
	}
	_, err := c.Complete(t.Context(), r)
	if pe := err.(*Error); pe.Kind != KindAuth || strings.Contains(pe.Message, testKey) {
		t.Fatal(err)
	}
}

func TestRedact(t *testing.T) {
	got := Redact("status 401: key "+testKey+" Authorization: Bearer abc.def x-api-key: zzz sk-or-v1-0123456789", testKey)
	for _, leak := range []string{testKey, "abc.def", "zzz", "sk-or-v1"} {
		if strings.Contains(got, leak) {
			t.Fatalf("%q leaks %q", got, leak)
		}
	}
	if len(Redact(strings.Repeat("é", 400), "")) > 300 {
		t.Fatal("not capped")
	}
}

// --- chain ---

type sleeps struct{ d []time.Duration }

func (s *sleeps) sleep(_ context.Context, d time.Duration) error { s.d = append(s.d, d); return nil }

type countBreaker struct{ ok, failed int }

func (b *countBreaker) Record(_ context.Context, err *Error) {
	if err == nil {
		b.ok++
	} else if err.Counted() {
		b.failed++
	}
}

func chain(f *Fake, s *sleeps, models ...string) Chain {
	return Chain{Provider: f, Models: models, Timeout: time.Second, Sleep: s.sleep, Jitter: func() float64 { return 0 }}
}

func TestChainRetryAfter(t *testing.T) {
	f := NewFake(FakeStep{Err: &Error{Kind: KindRateLimited, Status: 429, RetryAfter: 2 * time.Second}}, Answer(`{"ok":true}`))
	s := &sleeps{}
	res, err := chain(f, s, "a").Run(t.Context(), testRequest(), nil)
	if err != nil || res.Model != "a" || string(res.Raw) != `{"ok":true}` {
		t.Fatal(err, res)
	}
	if len(s.d) != 1 || s.d[0] != 2*time.Second {
		t.Fatal(s.d)
	}
	f = NewFake(FakeStep{Err: &Error{Kind: KindRateLimited, RetryAfter: time.Hour}}, Answer(`{"ok":true}`))
	s = &sleeps{}
	chain(f, s, "a").Run(t.Context(), testRequest(), nil)
	if s.d[0] != 60*time.Second {
		t.Fatal("Retry-After not capped", s.d)
	}
}

func TestChainServerErrorsThenNextModel(t *testing.T) {
	f := NewFake(Fail(KindServer, 503), Fail(KindServer, 503), Fail(KindServer, 503), Answer(`{"ok":true}`))
	s := &sleeps{}
	b := &countBreaker{}
	c := chain(f, s, "sonnet", "opus")
	c.Breaker = b
	res, err := c.Run(t.Context(), testRequest(), nil)
	if err != nil || res.Model != "opus" {
		t.Fatal(err, res.Model)
	}
	reqs := f.Requests()
	if len(reqs) != 4 || reqs[2].Model != "sonnet" || reqs[3].Model != "opus" {
		t.Fatal(len(reqs))
	}
	if len(s.d) != 2 || s.d[0] != time.Second || s.d[1] != 2*time.Second {
		t.Fatal(s.d)
	}
	if b.failed != 3 || b.ok != 1 || len(res.Calls) != 4 {
		t.Fatal(b, len(res.Calls))
	}
}

func TestChainTimeoutsThenNextModel(t *testing.T) {
	f := NewFake(FakeStep{Delay: time.Minute}, FakeStep{Delay: time.Minute}, FakeStep{Delay: time.Minute}, Answer(`{"ok":true}`))
	c := chain(f, &sleeps{}, "sonnet", "opus")
	c.Timeout = 10 * time.Millisecond
	res, err := c.Run(t.Context(), testRequest(), nil)
	if err != nil || res.Model != "opus" {
		t.Fatal(err, res.Model)
	}
}

func TestChainAuthTerminal(t *testing.T) {
	f := NewFake(Fail(KindAuth, 401))
	_, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	if pe, ok := err.(*Error); !ok || pe.Code() != "provider_auth" || len(f.Requests()) != 1 {
		t.Fatal(err, len(f.Requests()))
	}
}

func TestChainRefusedTerminal(t *testing.T) {
	f := NewFake(Fail(KindRefused, 200))
	_, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	if pe, ok := err.(*Error); !ok || pe.Code() != "model_refused" || len(f.Requests()) != 1 {
		t.Fatal(err)
	}
}

func TestChainBadRequestNextModel(t *testing.T) {
	f := NewFake(Fail(KindBadRequest, 404), Answer(`{"ok":false}`))
	res, err := chain(f, &sleeps{}, "gone", "b").Run(t.Context(), testRequest(), nil)
	if err != nil || res.Model != "b" || len(f.Requests()) != 2 {
		t.Fatal(err)
	}
}

func TestChainRepair(t *testing.T) {
	ans := func(in, out int, raw string) FakeStep {
		return FakeStep{Response: Response{Raw: json.RawMessage(raw), Usage: Usage{Input: in, Output: out}}}
	}
	f := NewFake(ans(100, 10, `{}`), ans(120, 8, `{"ok":true}`))
	res, err := chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), nil)
	if err != nil || string(res.Raw) != `{"ok":true}` {
		t.Fatal(err)
	}
	if u := res.Usage(); u.Input != 220 || u.Output != 18 {
		t.Fatal(u)
	}
	reqs := f.Requests()
	if reqs[1].Repair == nil || reqs[1].Repair.Answer != `{}` || len(reqs[1].Repair.Violations) == 0 {
		t.Fatalf("%+v", reqs[1].Repair)
	}
}

func TestChainRepairFailsThenNextModelThenInvalid(t *testing.T) {
	f := NewFake(Answer(`{}`), Answer(`not json`), Answer(`{"ok":"yes"}`), Answer(`{"ok":1}`))
	res, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	pe, ok := err.(*Error)
	if !ok || pe.Code() != "invalid_output" || res.Raw != nil || res.FailedRaw != `{"ok":1}` || len(f.Requests()) != 4 {
		t.Fatal(err, res.FailedRaw, len(f.Requests()))
	}
}

func TestChainKindValidation(t *testing.T) {
	f := NewFake(Answer(`{"ok":false}`), Answer(`{"ok":true}`))
	validate := func(raw []byte) []string {
		if string(raw) != `{"ok":true}` {
			return []string{"ok must be true"}
		}
		return nil
	}
	res, err := chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), validate)
	if err != nil || string(res.Raw) != `{"ok":true}` || f.Requests()[1].Repair.Violations[0] != "ok must be true" {
		t.Fatal(err)
	}
}

// Reasoning tokens (ai-usage-limits design.md Decision 3): a part of completion_tokens. Written for
// the no-testing run: compiled by go vet, not run.
func TestOpenAIReasoningTokens(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"model":"anthropic/claude-sonnet-5.5","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}],
			"usage":{"prompt_tokens":18240,"completion_tokens":1630,"total_tokens":19870,
			"prompt_tokens_details":{"cached_tokens":12288},"completion_tokens_details":{"reasoning_tokens":512},"cost":0.0291}}`)
	})
	c := NewOpenAI(rec.srv.URL+"/v1", testKey, PolicyNone, nil)
	r := testRequest()
	r.Model = "anthropic/claude-sonnet-5.5"
	resp, err := c.Complete(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage != (Usage{Input: 5952, CachedInput: 12288, Output: 1630, Reasoning: 512}) || *resp.CostUSD != 0.0291 {
		t.Fatalf("%+v", resp.Usage)
	}
	if sum := resp.Usage.Add(Usage{Reasoning: 8}); sum.Reasoning != 520 {
		t.Fatal(sum)
	}
}

// A call cut off by the caller's context (shutdown) is interrupted: no retry, no next model, nothing
// told to the breaker as a failure, code interrupted (ai-cleanups).
func TestChainInterrupted(t *testing.T) {
	f := NewFake(FakeStep{Delay: time.Minute, Err: &Error{Kind: KindServer, Message: "context canceled"}}, Answer(`{"ok":true}`))
	ctx, cancel := context.WithCancel(t.Context())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	b := &countBreaker{}
	c := chain(f, &sleeps{}, "a", "b")
	c.Timeout, c.Breaker = time.Minute, b
	_, err := c.Run(ctx, testRequest(), nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Kind != KindInterrupted || pe.Code() != "interrupted" || pe.Counted() {
		t.Fatalf("%v", err)
	}
	if n := len(f.Requests()); n != 1 || b.failed != 0 {
		t.Fatalf("requests %d, breaker failures %d", n, b.failed)
	}
}
