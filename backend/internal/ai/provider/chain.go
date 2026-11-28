package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

// DefaultTries is the number of tries per model on timeouts, 429 and server errors.
const DefaultTries = 3

// maxRetryAfter caps how long a Retry-After header may hold a try back.
const maxRetryAfter = 60 * time.Second

// Breaker is told the outcome of every call: nil for a success, the *Error otherwise. Which errors
// count is the breaker's business (Error.Counted).
type Breaker interface {
	Record(ctx context.Context, err *Error)
}

// Chain runs one request over the ordered models of one provider (Decisions 11 and 12): per model up
// to Tries tries with backoff on timeouts, 429 and server errors, schema validation plus the caller's
// rules, one repair call, then the next model. Authentication errors and refusals end the chain.
// There is no cross-provider fallback: every model is tried at Provider.
type Chain struct {
	Provider Provider
	Models   []string
	Timeout  time.Duration                                    // per call; 0 means none beyond ctx
	Tries    int                                              // per model; 0 means DefaultTries
	Breaker  Breaker                                          // may be nil (Test connection bypasses it)
	Gate     Gate                                             // passed before every request; nil: no gate (pure tests)
	Sleep    func(ctx context.Context, d time.Duration) error // nil: a real timer
	Jitter   func() float64                                   // in [-1, 1], scaled to ±20 %; nil: random
	// Escalation marks every request of this chain as an escalation (review-escalation design.md
	// Decision 5): the gate records it with task escalation (its repair call with task repair).
	Escalation bool
}

// Call is one request sent, failed or not.
type Call struct {
	Model   string // requested model
	Usage   Usage
	CostUSD *float64
	Err     *Error
	Batch   bool // answered through a batch interface (priced with batch prices)
}

// Result is what a chain run produced. On failure Raw is nil, and FailedRaw holds the last answer
// that did not validate (kept on the job for 7 days, never a prompt).
type Result struct {
	Raw       json.RawMessage
	Model     string // the model the provider reported for the answer (the requested one if it reported none)
	Requested string // the configured model id whose answer is Raw
	Calls     []Call
	FailedRaw string
	// Escalation is set by the job's caller when Raw is the answer of an escalation (review-escalation
	// design.md Decision 4); nil otherwise.
	Escalation *Escalation
}

// Escalation says that an answer replaced a first answer of low confidence.
type Escalation struct {
	FromModel      string `json:"fromModel"`      // requested model of the first answer
	FromConfidence string `json:"fromConfidence"` // the first answer's confidence ("low")
	Model          string `json:"model"`          // the escalation model, as configured
}

// Confidence returns the top-level "confidence" string of a validated answer, "" when it has none.
func Confidence(raw []byte) string {
	var v struct {
		Confidence any `json:"confidence"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	s, _ := v.Confidence.(string)
	return s
}

// Usage sums the usage of every call.
func (r Result) Usage() Usage {
	var u Usage
	for _, c := range r.Calls {
		u = u.Add(c.Usage)
	}
	return u
}

// Run sends req to the chain's models in order. validate may be nil; it returns human-readable
// violations of the kind's consistency rules. A refusal of the gate (a *GateError, or any other
// error of Gate.Begin) ends the run at once: no retry, no next model, nothing told to the breaker.
func (c Chain) Run(ctx context.Context, req Request, validate func(raw []byte) []string) (Result, error) {
	var res Result
	rs, err := resolveSchema(req.Schema)
	if err != nil {
		return res, &Error{Kind: KindBadRequest, Message: "invalid answer schema: " + err.Error()}
	}
	if len(c.Models) == 0 {
		return res, &Error{Kind: KindBadRequest, Message: "no model configured for this task"}
	}
	var last *Error
	for _, m := range c.Models {
		r := req
		r.Model, r.Repair = m, nil
		resp, tk, perr, gerr := c.try(ctx, &res, r)
		if gerr != nil {
			return res, gerr
		}
		if perr != nil {
			if perr.Kind == KindAuth || perr.Kind == KindRefused || perr.Kind == KindSchema || ctx.Err() != nil {
				return res, perr
			}
			last = perr
			continue
		}
		raw, viol := evaluate(rs, r, resp, validate)
		if len(viol) > 0 {
			tk.end(ctx, OutcomeInvalid, viol[0])
			r.Repair = &Repair{Answer: TrimDegenerate(string(resp.Raw)), Violations: viol}
			resp, tk, perr, gerr = c.try(ctx, &res, r)
			if gerr != nil {
				return res, gerr
			}
			if perr != nil {
				if perr.Kind == KindAuth || perr.Kind == KindRefused || perr.Kind == KindSchema || ctx.Err() != nil {
					return res, perr
				}
				last = perr
				continue
			}
			raw, viol = evaluate(rs, r, resp, validate)
		}
		if len(viol) > 0 {
			tk.end(ctx, OutcomeInvalid, viol[0])
			res.FailedRaw = string(resp.Raw)
			last = &Error{Kind: KindInvalidOutput, Message: Redact("the answer did not match the schema: "+viol[0], "")}
			continue
		}
		tk.end(ctx, OutcomeOK, "")
		res.Raw, res.Model, res.Requested = raw, resp.Model, m
		if res.Model == "" {
			res.Model = m
		}
		return res, nil
	}
	return res, last
}

// pending is a call that returned an answer and still waits for its outcome (ok or invalid), decided
// by the caller after validation. A zero pending (no gate) ignores end.
type pending struct {
	t       Ticket
	resp    Response
	latency time.Duration
}

// end records the outcome; it runs with the cancellation of ctx removed, so a call answered just
// before shutdown is still recorded.
func (p pending) end(ctx context.Context, o Outcome, invalid string) {
	if p.t == nil {
		return
	}
	if invalid != "" {
		invalid = Redact(invalid, "")
	}
	p.t.End(context.WithoutCancel(ctx), CallEnd{Response: p.resp, Outcome: o, Invalid: invalid, Latency: p.latency})
}

// try sends r up to Tries times, recording every call in res. Each try first passes the gate; a gate
// error returns as gerr. A failed call is ended at once (error or refused); an answered one is
// returned with its pending ticket.
func (c Chain) try(ctx context.Context, res *Result, r Request) (Response, pending, *Error, error) {
	tries := c.Tries
	if tries <= 0 {
		tries = DefaultTries
	}
	for i := 1; ; i++ {
		var tk Ticket
		if c.Gate != nil {
			t, err := c.Gate.Begin(ctx, CallStart{Model: r.Model, Repair: r.Repair != nil, Escalation: c.Escalation})
			if err != nil {
				return Response{}, pending{}, nil, err
			}
			tk = t
		}
		cctx, cancel := ctx, context.CancelFunc(func() {})
		if c.Timeout > 0 {
			cctx, cancel = context.WithTimeout(ctx, c.Timeout)
		}
		started := time.Now()
		resp, err := c.Provider.Complete(cctx, r)
		latency := time.Since(started)
		cancel()
		call := Call{Model: r.Model, Usage: resp.Usage, CostUSD: resp.CostUSD}
		if err == nil {
			res.Calls = append(res.Calls, call)
			if c.Breaker != nil {
				c.Breaker.Record(ctx, nil)
			}
			return resp, pending{tk, resp, latency}, nil, nil
		}
		pe := asError(err)
		call.Err = pe
		res.Calls = append(res.Calls, call)
		if tk != nil {
			o := OutcomeError
			if pe.Kind == KindRefused {
				o = OutcomeRefused
			}
			tk.End(context.WithoutCancel(ctx), CallEnd{Response: resp, Err: pe, Outcome: o, Latency: latency})
		}
		if c.Breaker != nil {
			c.Breaker.Record(ctx, pe)
		}
		if !pe.retryable() || i >= tries || ctx.Err() != nil {
			return resp, pending{}, pe, nil
		}
		if err := c.sleep(ctx, c.wait(i, pe)); err != nil {
			return resp, pending{}, pe, nil
		}
	}
}

// wait is the pause after try i: 1 s, 2 s, 4 s … ± 20 %, or the Retry-After (at most 60 s).
func (c Chain) wait(i int, pe *Error) time.Duration {
	if pe.RetryAfter > 0 {
		return min(pe.RetryAfter, maxRetryAfter)
	}
	j := 0.0
	if c.Jitter != nil {
		j = c.Jitter()
	} else {
		j = rand.Float64()*2 - 1
	}
	base := time.Second << (i - 1)
	return time.Duration(float64(base) * (1 + 0.2*j))
}

func (c Chain) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// asError turns any error of a Provider into an *Error.
func asError(err error) *Error {
	var pe *Error
	if errors.As(err, &pe) {
		return pe
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: KindTimeout, Message: "the provider did not answer in time"}
	}
	return &Error{Kind: KindServer, Message: Redact(err.Error(), "")}
}

func resolveSchema(raw json.RawMessage) (*jsonschema.Resolved, error) {
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return s.Resolve(nil)
}

// check validates raw against the schema, then the kind's rules; it returns the violations.
func check(rs *jsonschema.Resolved, raw json.RawMessage, validate func([]byte) []string) []string {
	if len(raw) == 0 {
		return []string{"the answer is empty"}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return []string{fmt.Sprintf("the answer is not valid JSON: %v", err)}
	}
	if err := rs.Validate(v); err != nil {
		return []string{err.Error()}
	}
	if validate != nil {
		return validate(raw)
	}
	return nil
}

// Check validates raw against schema and the kind's rules, as the chain does after every answer; it
// returns the violations, or an *Error when the schema itself is invalid. Batched jobs use it on a
// batch result (kata-checks design.md Decision 13).
func Check(schema, raw json.RawMessage, validate func(raw []byte) []string) ([]string, error) {
	rs, err := resolveSchema(schema)
	if err != nil {
		return nil, &Error{Kind: KindBadRequest, Message: "invalid answer schema: " + err.Error()}
	}
	return check(rs, raw, validate), nil
}

// Repair makes the one repair call for an answer that broke the rules, as a single request to
// req.Model with the chain's tries, timeout, breaker and gate, and validates the new answer. Calls are
// recorded in the result; a still invalid answer fails with invalid_output.
func (c Chain) Repair(ctx context.Context, req Request, answer string, violations []string,
	validate func(raw []byte) []string) (Result, error) {
	var res Result
	rs, err := resolveSchema(req.Schema)
	if err != nil {
		return res, &Error{Kind: KindBadRequest, Message: "invalid answer schema: " + err.Error()}
	}
	req.Repair = &Repair{Answer: TrimDegenerate(answer), Violations: violations}
	resp, tk, perr, gerr := c.try(ctx, &res, req)
	if gerr != nil {
		return res, gerr
	}
	if perr != nil {
		return res, perr
	}
	raw, viol := evaluate(rs, req, resp, validate)
	if len(viol) > 0 {
		tk.end(ctx, OutcomeInvalid, viol[0])
		res.FailedRaw = string(resp.Raw)
		return res, &Error{Kind: KindInvalidOutput, Message: Redact("the answer did not match the schema: "+viol[0], "")}
	}
	tk.end(ctx, OutcomeOK, "")
	res.Raw, res.Model, res.Requested = raw, resp.Model, req.Model
	if res.Model == "" {
		res.Model = req.Model
	}
	return res, nil
}
