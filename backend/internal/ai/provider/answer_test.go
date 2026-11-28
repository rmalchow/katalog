package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// A cut-off, degenerate answer that cannot be salvaged: the repair call is told that it was cut off
// and why it is invalid, and sees the answer without its run of brackets.
func TestChainRepairOfTruncatedAnswer(t *testing.T) {
	broken := `{"ok":"never closed` + strings.Repeat("}", 3000)
	f := NewFake(FakeStep{Response: Response{Raw: json.RawMessage(broken), Truncated: true}}, Answer(`{"ok":true}`))
	res, err := chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), nil)
	if err != nil || string(res.Raw) != `{"ok":true}` {
		t.Fatal(err, string(res.Raw))
	}
	rep := f.Requests()[1].Repair
	if rep == nil || rep.Answer != `{"ok":"never closed` {
		t.Fatalf("repair answer %+v", rep)
	}
	if len(rep.Violations) < 2 || !strings.Contains(rep.Violations[0], "cut off at the output limit of 64 tokens") ||
		!strings.Contains(rep.Violations[1], "not valid JSON") {
		t.Fatalf("violations %q", rep.Violations)
	}
	text := repairText(rep.Violations)
	if !strings.Contains(text, "- the answer was cut off") || !strings.Contains(text, "close every string") {
		t.Fatal(text)
	}
}

// Without the provider saying so, a long trailing run of brackets is named as degenerate.
func TestChainDegenerateNamed(t *testing.T) {
	broken := `{"ok":"x` + strings.Repeat("}]`", 20)
	f := NewFake(Answer(broken), Answer(`{"ok":true}`))
	if _, err := chain(f, &sleeps{}, "a").Run(t.Context(), testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	rep := f.Requests()[1].Repair
	if rep.Answer != `{"ok":"x` || !strings.Contains(rep.Violations[0], "long run of closing brackets") {
		t.Fatalf("%+v", rep)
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
		`{"a":1}`:                           `{"a":1}`,
		`{"a":{"b":[{"c":1}]}}`:             `{"a":{"b":[{"c":1}]}}`,
		`{"s":"x` + strings.Repeat("}", 30): `{"s":"x`,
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
	if err != nil || !resp.Truncated {
		t.Fatal(err, resp.Truncated)
	}
}
