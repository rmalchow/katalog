package provider

import (
	"context"
	"time"
)

// Outcome is how a model call ended (ai-usage-limits design.md Decision 3), decided after the chain
// validated the answer.
type Outcome string

const (
	OutcomeOK      Outcome = "ok"      // an answer that passed the schema and the kind's rules
	OutcomeInvalid Outcome = "invalid" // an answer that failed validation; a repair or the next model follows
	OutcomeError   Outcome = "error"   // no usable answer: timeout, 429, 5xx, auth, other 4xx, cancelled
	OutcomeRefused Outcome = "refused" // the model declined
)

// CallStart describes a request about to be sent.
type CallStart struct {
	Model  string
	Repair bool // the one repair call
	// Escalation marks a request of an escalation chain: task escalation, or repair for its repair call
	// (review-escalation design.md Decision 5).
	Escalation bool
}

// CallEnd is how a call ended.
type CallEnd struct {
	Response Response // usage, cost, reported model (zero on error)
	Err      *Error   // nil unless Outcome is error or refused
	Outcome  Outcome  //
	Invalid  string   // first violation for an invalid answer
	// Degenerate: the invalid answer ended in a long run of repeated text (ai-degenerate-stop design.md
	// Decision 3); recorded with code degenerate_output instead of invalid_output.
	Degenerate bool
	Latency    time.Duration //
}

// Gate decides whether a request may be sent and records it (Decision 4). Begin blocks while the rate
// limit holds the request back; a refusal is a *GateError. The implementation lives in the database
// shell (ai.dbGate); the chain stays pure.
type Gate interface {
	Begin(ctx context.Context, c CallStart) (Ticket, error)
}

// Ticket is a call that passed the gate; End records how it ended. It never fails the call: a
// database error is logged.
type Ticket interface {
	End(ctx context.Context, e CallEnd)
}

// Gate refusal codes.
const (
	GateJobLost         = "job_lost"
	GateCallLimit       = "ai_call_limit"
	GateBudgetExhausted = "ai_budget_exhausted"
	GateRateLimited     = "ai_rate_limited"
)

// GateError is a refusal of the gate: our decision, not the provider's health. It is never retried,
// moves to no next model and is not reported to the breaker.
type GateError struct {
	Code    string // job_lost | ai_call_limit | ai_budget_exhausted | ai_rate_limited
	Cap     string // daily | monthly, for ai_budget_exhausted
	Message string
}

func (e *GateError) Error() string { return "ai gate " + e.Code + ": " + e.Message }
