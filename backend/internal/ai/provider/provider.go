// Package provider calls language models through one interface (ai-provider design.md Decisions 10
// to 12): the OpenAI-compatible chat completions protocol, the Anthropic Messages API, a chain over
// the operator's ordered models with retries, schema validation and one repair call, and a Fake for
// tests. It is pure: no database and no service of ours.
//
// No request ever carries tools, tool choice, functions or any other capability for the model to act.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Task selects the model list a request uses.
type Task string

const (
	TaskReview    Task = "review"
	TaskKataCheck Task = "kata_check"
	TaskTest      Task = "test"
)

// Request is one model call. System is fixed text of ours, never user content; Stable and Volatile
// are already fenced (untrusted.Fence).
type Request struct {
	Task            Task
	Model           string          // filled by the chain
	System          string          // fixed text of ours
	Stable          string          // cacheable context (kata text)
	Volatile        string          // per-request material (submission)
	SchemaName      string          // "katalog_review"
	Schema          json.RawMessage // JSON Schema of the answer
	MaxOutputTokens int
	// Repair, when set, makes this the one repair call: the model's previous answer goes back as an
	// assistant message followed by the violations (filled by the chain).
	Repair *Repair
	// Salvage, when set, may turn an answer that is not valid JSON into a valid one built only from
	// the answer's own complete parts (kata-check-quality-gate design.md Decision 4); it returns nil
	// when it cannot. Never sent to a provider.
	Salvage func(raw []byte) []byte `json:"-"`
}

// Repair is the previous answer and what was wrong with it.
type Repair struct {
	Answer     string
	Violations []string
}

// Usage counts tokens. Input includes cache writes; CachedInput counts cache reads. Reasoning is the
// part of Output the model spent reasoning (ai-usage-limits design.md Decision 3): already inside
// Output, so it is never priced a second time.
type Usage struct{ Input, CachedInput, Output, Reasoning int }

// Add returns the sum of u and o.
func (u Usage) Add(o Usage) Usage {
	return Usage{u.Input + o.Input, u.CachedInput + o.CachedInput, u.Output + o.Output, u.Reasoning + o.Reasoning}
}

// Response is one answer.
type Response struct {
	Raw     json.RawMessage
	Model   string // the model the provider says it used
	Usage   Usage
	CostUSD *float64 // when the provider reports it (OpenRouter)
	// Truncated: the provider says the answer stopped at the output limit (finish_reason "length",
	// stop_reason "max_tokens").
	Truncated bool
}

// Provider is one configured backend.
type Provider interface {
	Complete(ctx context.Context, r Request) (Response, error)
}

// Batch protocols (ai_batches.protocol).
const (
	BatchAnthropic  = "anthropic"
	BatchOpenRouter = "openrouter"
)

// BatchRequest is one request of a batch. CustomID matches its result (the ai_jobs id); Request has
// its Model filled, the same for every request of a batch.
type BatchRequest struct {
	CustomID string
	Request  Request
}

// Batch is a submitted batch: the provider's id and when it is given up (the provider's completion
// window plus an hour).
type Batch struct {
	ID        string
	ExpiresAt time.Time
}

// BatchResult is one answer of a batch, matched by CustomID; results come in any order. Err is an
// *Error for a request that errored, was cancelled or expired, or was refused.
type BatchResult struct {
	CustomID string
	Response Response
	Err      error
}

// BatchStatus is what a poll found. While Ended is false nothing else is set. Failed means the
// batch as a whole failed, expired or was cancelled; Results then holds whatever the provider still
// returned (usually nothing).
type BatchStatus struct {
	Ended   bool
	Failed  bool
	Message string // redacted, why the batch failed
	Results []BatchResult
}

// BatchProvider is a Provider with a batch interface the api implements (kata-checks design.md
// Decisions 13 to 15): the Anthropic Message Batches API and OpenRouter's Batch API. A batch has one
// model. No request of a batch carries tools, exactly as single calls.
type BatchProvider interface {
	Provider
	// BatchProtocol names the interface: BatchAnthropic or BatchOpenRouter.
	BatchProtocol() string
	SubmitBatch(ctx context.Context, rs []BatchRequest) (Batch, error)
	PollBatch(ctx context.Context, batchID string) (BatchStatus, error)
}

// Kind classifies a provider error.
type Kind string

const (
	KindTimeout       Kind = "timeout"
	KindRateLimited   Kind = "rate_limited" // 429
	KindServer        Kind = "server"       // 5xx, connection errors
	KindAuth          Kind = "auth"         // 401, 403
	KindBadRequest    Kind = "bad_request"  // other 4xx
	KindRefused       Kind = "refused"
	KindInvalidOutput Kind = "invalid_output"
	// KindSchema is a 400 whose message says the answer schema is invalid: deterministic, a Katalog
	// bug. It is not retried, moves to no next model and is not counted by the breaker; job error code
	// provider_schema_invalid.
	KindSchema Kind = "schema_invalid"
)

// SchemaRejectedMessage starts the message of a KindSchema error (admin-facing).
const SchemaRejectedMessage = "the provider rejected Katalog's answer schema; this is a Katalog bug, report it"

// statusError is the error of a non-2xx answer: its kind from the status, or KindSchema for a 400
// whose message mentions the schema. detail is the provider's message; key is redacted from it.
func statusError(status int, retryAfter time.Duration, detail, key string) *Error {
	msg := fmt.Sprintf("status %d: %s", status, detail)
	if status == 400 && strings.Contains(strings.ToLower(detail), "schema") {
		return &Error{Kind: KindSchema, Status: status, Message: Redact(SchemaRejectedMessage+" ("+msg+")", key)}
	}
	return &Error{Kind: classify(status), Status: status, RetryAfter: retryAfter, Message: Redact(msg, key)}
}

// Error is a failed call. Message is already redacted and at most 300 characters.
type Error struct {
	Kind       Kind
	Status     int           // HTTP status, 0 without one
	RetryAfter time.Duration // from a Retry-After header, 0 without one
	Message    string
}

func (e *Error) Error() string { return fmt.Sprintf("provider %s: %s", e.Kind, e.Message) }

// Code is the job error code of e: provider_<kind>, model_refused or invalid_output.
func (e *Error) Code() string {
	switch e.Kind {
	case KindRefused:
		return "model_refused"
	case KindInvalidOutput:
		return "invalid_output"
	}
	return "provider_" + string(e.Kind)
}

// retryable reports whether another try with the same model may succeed.
func (e *Error) retryable() bool {
	return e.Kind == KindTimeout || e.Kind == KindRateLimited || e.Kind == KindServer
}

// Counted reports whether the error counts towards the circuit breaker.
func (e *Error) Counted() bool { return e.retryable() || e.Kind == KindAuth }

// classify maps an HTTP status to a kind.
func classify(status int) Kind {
	switch {
	case status == 401 || status == 403:
		return KindAuth
	case status == 429:
		return KindRateLimited
	case status >= 500:
		return KindServer
	default:
		return KindBadRequest
	}
}

// parseRetryAfter reads a Retry-After value in seconds or as an HTTP date.
func parseRetryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}
	var secs int
	if _, err := fmt.Sscanf(v, "%d", &secs); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := time.Parse(time.RFC1123, v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// repairText is the user message of the one repair call: every violation, then what to do.
func repairText(violations []string) string {
	var b strings.Builder
	b.WriteString("Your previous answer broke these rules:\n")
	for _, v := range violations {
		b.WriteString("- " + v + "\n")
	}
	b.WriteString("Answer again with the complete corrected JSON object and nothing else. Keep what was right, " +
		"fix exactly what is listed, close every string and bracket, and keep every text short.")
	return b.String()
}
