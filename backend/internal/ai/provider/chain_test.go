package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The gate in the chain (ai-usage-limits design.md Decision 4). Written for the no-testing run:
// compiled by go vet, not run.

type gateEvent struct {
	begin   CallStart
	end     *CallEnd
	refused bool
}

// fakeGate records Begin and End; refuseAt makes the n-th Begin (1-based) refuse with refusal.
type fakeGate struct {
	events   []*gateEvent
	refuseAt int
	refusal  error
}

type fakeTicket struct{ ev *gateEvent }

func (t fakeTicket) End(_ context.Context, e CallEnd) { t.ev.end = &e }

func (g *fakeGate) Begin(_ context.Context, c CallStart) (Ticket, error) {
	ev := &gateEvent{begin: c}
	g.events = append(g.events, ev)
	if g.refuseAt == len(g.events) {
		ev.refused = true
		return nil, g.refusal
	}
	return fakeTicket{ev}, nil
}

func TestChainGateRepairedAnswer(t *testing.T) {
	f := NewFake(Answer(`{}`), Answer(`{"ok":true}`))
	g := &fakeGate{}
	c := chain(f, &sleeps{}, "a")
	c.Gate = g
	if _, err := c.Run(t.Context(), testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	if len(g.events) != 2 {
		t.Fatalf("%d gate events", len(g.events))
	}
	first, second := g.events[0], g.events[1]
	if first.begin.Repair || first.end == nil || first.end.Outcome != OutcomeInvalid || first.end.Invalid == "" {
		t.Fatalf("first call: %+v %+v", first.begin, first.end)
	}
	if !second.begin.Repair || second.end == nil || second.end.Outcome != OutcomeOK || second.end.Err != nil {
		t.Fatalf("repair call: %+v %+v", second.begin, second.end)
	}
}

func TestChainGateErrorsEndedAtOnce(t *testing.T) {
	f := NewFake(Fail(KindServer, 503), Fail(KindRefused, 200))
	g := &fakeGate{}
	c := chain(f, &sleeps{}, "a")
	c.Gate = g
	_, err := c.Run(t.Context(), testRequest(), nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Kind != KindRefused {
		t.Fatal(err)
	}
	if len(g.events) != 2 || g.events[0].end.Outcome != OutcomeError || g.events[0].end.Err == nil ||
		g.events[1].end.Outcome != OutcomeRefused {
		t.Fatalf("%+v %+v", g.events[0].end, g.events[1].end)
	}
}

func TestChainGateRefusalStopsChain(t *testing.T) {
	// The first model's answer is invalid; the gate refuses the repair call: no retry, no next model,
	// nothing told to the breaker.
	f := NewFake(Answer(`{}`), Answer(`{"ok":true}`))
	g := &fakeGate{refuseAt: 2, refusal: &GateError{Code: GateCallLimit, Message: "the job reached the limit of 1 model calls"}}
	b := &countBreaker{}
	c := chain(f, &sleeps{}, "a", "b")
	c.Gate, c.Breaker = g, b
	_, err := c.Run(t.Context(), testRequest(), nil)
	var ge *GateError
	if !errors.As(err, &ge) || ge.Code != GateCallLimit {
		t.Fatal(err)
	}
	if len(f.Requests()) != 1 || len(g.events) != 2 || !g.events[1].refused {
		t.Fatalf("%d requests, %d gate events", len(f.Requests()), len(g.events))
	}
	if b.ok != 1 || b.failed != 0 {
		t.Fatalf("breaker told %d ok, %d failed", b.ok, b.failed)
	}
}

func TestChainGateRefusalBeforeRetry(t *testing.T) {
	f := NewFake(Fail(KindTimeout, 0), Answer(`{"ok":true}`))
	g := &fakeGate{refuseAt: 2, refusal: &GateError{Code: GateBudgetExhausted, Cap: "daily", Message: "the daily AI budget is exhausted"}}
	c := chain(f, &sleeps{}, "a")
	c.Gate = g
	_, err := c.Run(t.Context(), testRequest(), nil)
	var ge *GateError
	if !errors.As(err, &ge) || ge.Cap != "daily" || len(f.Requests()) != 1 {
		t.Fatal(err, len(f.Requests()))
	}
}

// Escalation in the chain (review-escalation design.md Decisions 4 and 5). Written, not run.

func TestChainRequestedIsAnsweringModel(t *testing.T) {
	f := NewFake(Fail(KindBadRequest, 400), FakeStep{Response: Response{Raw: []byte(`{"ok":true}`), Model: "b-2026"}})
	res, err := chain(f, &sleeps{}, "a", "b").Run(t.Context(), testRequest(), nil)
	if err != nil || res.Requested != "b" || res.Model != "b-2026" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestChainEscalationFlagOnEveryRequest(t *testing.T) {
	f := NewFake(Answer(`{}`), Answer(`{"ok":true}`))
	g := &fakeGate{}
	c := chain(f, &sleeps{}, "c")
	c.Gate, c.Escalation = g, true
	if _, err := c.Run(t.Context(), testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	if len(g.events) != 2 || !g.events[0].begin.Escalation || !g.events[1].begin.Escalation || !g.events[1].begin.Repair {
		t.Fatalf("%+v", g.events)
	}
	// A normal chain never marks a request as escalation.
	g2 := &fakeGate{}
	c2 := chain(NewFake(Answer(`{"ok":true}`)), &sleeps{}, "a")
	c2.Gate = g2
	if _, err := c2.Run(t.Context(), testRequest(), nil); err != nil || g2.events[0].begin.Escalation {
		t.Fatal(err, g2.events)
	}
}

func TestConfidence(t *testing.T) {
	for raw, want := range map[string]string{
		`{"confidence":"low","ok":true}`: "low",
		`{"confidence":"high"}`:          "high",
		`{"ok":true}`:                    "",
		`{"confidence":3}`:               "",
		`{"confidence":null}`:            "",
		`not json`:                       "",
	} {
		if got := Confidence([]byte(raw)); got != want {
			t.Errorf("%s: got %q, want %q", raw, got, want)
		}
	}
}

// A 400 saying the schema is invalid is a Katalog bug: no retry, no next model, not counted by the
// breaker, job error code provider_schema_invalid.
func TestStatusErrorSchema(t *testing.T) {
	e := statusError(400, 0, `{"error":{"message":"output_config.format.schema: Invalid schema: Enum value does not match declared type"}}`, "")
	if e.Kind != KindSchema || e.Code() != "provider_schema_invalid" || e.Counted() || e.retryable() ||
		!strings.HasPrefix(e.Message, SchemaRejectedMessage) {
		t.Fatalf("%+v", e)
	}
	if e := statusError(400, 0, `{"error":{"message":"max_tokens too large"}}`, ""); e.Kind != KindBadRequest {
		t.Fatalf("%+v", e)
	}
	if e := statusError(500, 0, `schema registry down`, ""); e.Kind != KindServer {
		t.Fatalf("%+v", e)
	}
}

func TestChainSchemaErrorEndsChain(t *testing.T) {
	f := NewFake(FakeStep{Err: statusError(400, 0, "Invalid schema", "")}, Answer(`{"ok":true}`))
	b := &countBreaker{}
	c := chain(f, &sleeps{}, "a", "b")
	c.Breaker = b
	_, err := c.Run(t.Context(), testRequest(), nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Kind != KindSchema || len(f.Requests()) != 1 {
		t.Fatal(err, len(f.Requests()))
	}
	if b.failed != 0 { // not counted: the provider is healthy
		t.Fatalf("breaker counted %d failures", b.failed)
	}
}
