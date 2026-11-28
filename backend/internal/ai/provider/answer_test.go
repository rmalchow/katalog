package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// A cut-off answer that cannot be salvaged is not repaired (the same model with the same limit would
// only write it again): the next model is asked afresh, and the call records why.
func TestChainTruncatedNotRepaired(t *testing.T) {
	broken := `{"ok":"never closed` + strings.Repeat("}", 3000)
	f := NewFake(FakeStep{Response: Response{Raw: json.RawMessage(broken), Truncated: true}}, Answer(`{"ok":true}`))
	res, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	if err != nil || string(res.Raw) != `{"ok":true}` || res.Requested != "b" {
		t.Fatal(err, string(res.Raw), res.Requested)
	}
	if reqs := f.Requests(); len(reqs) != 2 || reqs[1].Repair != nil || reqs[1].Model != "b" {
		t.Fatalf("%+v", reqs)
	}
	// With one model the run fails with invalid_output naming the cut-off, still without a repair.
	f = NewFake(FakeStep{Response: Response{Raw: json.RawMessage(broken), Truncated: true}})
	_, err = chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), nil)
	pe, ok := err.(*Error)
	if !ok || pe.Kind != KindInvalidOutput || !strings.Contains(pe.Message, "cut off at the output limit of 64 tokens") ||
		len(f.Requests()) != 1 {
		t.Fatal(err, len(f.Requests()))
	}
}

// Normalize runs before validation and its answer is the one used: no repair call.
func TestChainNormalize(t *testing.T) {
	f := NewFake(Answer(`{"ok":"yes"}`))
	r := testRequest()
	r.Normalize = func(raw []byte) []byte { return []byte(`{"ok":true}`) }
	res, err := chain(f, &sleeps{}, "a").Run(t.Context(), r, func(raw []byte) []string {
		if string(raw) != `{"ok":true}` {
			return []string{"not normalised"}
		}
		return nil
	})
	if err != nil || string(res.Raw) != `{"ok":true}` || len(f.Requests()) != 1 {
		t.Fatal(err, string(res.Raw), len(f.Requests()))
	}
}

// A repair call asks for low effort when the request asked for any.
func TestChainRepairEffort(t *testing.T) {
	f := NewFake(Answer(`{"ok":"x"}`), Answer(`{"ok":true}`))
	r := testRequest()
	r.Effort = EffortMedium
	if _, err := chain(f, &sleeps{}, "a").Run(t.Context(), r, nil); err != nil {
		t.Fatal(err)
	}
	if reqs := f.Requests(); reqs[0].Effort != EffortMedium || reqs[1].Effort != EffortLow || reqs[1].Repair == nil {
		t.Fatalf("%+v", reqs)
	}
}

// Without the provider saying so, a long trailing run of brackets is named as degenerate and, like a
// cut-off answer, not repaired: the next model is asked afresh.
func TestChainDegenerateNotRepaired(t *testing.T) {
	broken := `{"ok":"x` + strings.Repeat("}]`", 20)
	f := NewFake(Answer(broken), Answer(`{"ok":true}`))
	res, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	if err != nil || res.Requested != "b" {
		t.Fatal(err, res.Requested)
	}
	if reqs := f.Requests(); len(reqs) != 2 || reqs[1].Repair != nil || reqs[1].Model != "b" {
		t.Fatalf("%+v", reqs)
	}
	// A model looping on a phrase is degenerate too; with one model the run fails with invalid_output.
	f = NewFake(Answer(`{"ok":"` + strings.Repeat("and so on ", 40)))
	res, err = chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), nil)
	pe, ok := err.(*Error)
	if !ok || pe.Kind != KindInvalidOutput || !strings.Contains(pe.Message, "repeated text") || len(f.Requests()) != 1 ||
		!strings.HasSuffix(res.FailedRaw, "bytes of repeated text removed]") {
		t.Fatal(err, len(f.Requests()), res.FailedRaw)
	}
}

// A salvaged answer is used as is: no repair call.
func TestChainSalvage(t *testing.T) {
	f := NewFake(Answer(`{"ok":true}}}}`))
	r := testRequest()
	r.Salvage = func(raw []byte) []byte { return []byte(strings.TrimRight(string(raw), "}") + "}") }
	res, err := chain(f, &sleeps{}, "a").Run(t.Context(), r, nil)
	if err != nil || string(res.Raw) != `{"ok":true}` || len(f.Requests()) != 1 {
		t.Fatal(err, string(res.Raw), len(f.Requests()))
	}
}

func TestTrimDegenerate(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":1}`:                                  `{"a":1}`,
		`{"a":{"b":[{"c":1}]}}`:                    `{"a":{"b":[{"c":1}]}}`,
		`{"s":"x` + strings.Repeat("}", 30):        `{"s":"x` + "\n[30 bytes of repeated text removed]",
		`{"s":"x` + strings.Repeat("ab", 200):      `{"s":"x` + "\n[400 bytes of repeated text removed]",
		`{"s":"` + strings.Repeat("-", 100) + `"}`: `{"s":"` + strings.Repeat("-", 100) + `"}`,
	} {
		if got := TrimDegenerate(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestTruncatedFromProviders(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) {
		io.WriteString(w, `{"model":"m","choices":[{"finish_reason":"length","message":{"content":"{\"ok\":"}}]}`)
	})
	r := testRequest()
	r.Model = "m"
	resp, err := NewOpenAI(rec.srv.URL, "", PolicyNone, nil).Complete(t.Context(), r)
	if err != nil || !resp.Truncated || resp.FinishReason != "length" {
		t.Fatal(err, resp.Truncated, resp.FinishReason)
	}
}

// The effort goes to OpenRouter as reasoning.effort; Anthropic gets output_config.effort and, when the
// model refuses it, the request once more without it.
func TestEffort(t *testing.T) {
	rec := newRecorder(t, func(_ int, w http.ResponseWriter) {
		io.WriteString(w, `{"model":"m","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}]}`)
	})
	r := testRequest()
	r.Model, r.Effort = "m", EffortMedium
	c := NewOpenAI(rec.srv.URL, "", PolicyNone, nil)
	if _, err := c.Complete(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if _, ok := rec.bodies[0]["reasoning"]; ok {
		t.Fatal("reasoning sent to a provider that is not OpenRouter")
	}
	an := newRecorder(t, func(i int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		if i == 0 {
			w.WriteHeader(400)
			io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"effort is not supported by this model"}}`)
			return
		}
		io.WriteString(w, `{"id":"m","type":"message","role":"assistant","model":"c","stop_reason":"end_turn",
			"content":[{"type":"text","text":"{\"ok\":true}"}],"usage":{"input_tokens":1,"output_tokens":1}}`)
	})
	a := NewAnthropic(an.srv.URL, testKey, nil)
	r.Model = "c"
	resp, err := a.Complete(t.Context(), r)
	if err != nil || resp.FinishReason != "end_turn" {
		t.Fatal(err, resp.FinishReason)
	}
	effort := func(b map[string]any) any { return b["output_config"].(map[string]any)["effort"] }
	if len(an.bodies) != 2 || effort(an.bodies[0]) != "medium" || effort(an.bodies[1]) != nil {
		t.Fatalf("%v", an.bodies)
	}
	if _, err := a.Complete(t.Context(), r); err != nil || effort(an.bodies[2]) != nil {
		t.Fatal(err, an.bodies[2])
	}
}
