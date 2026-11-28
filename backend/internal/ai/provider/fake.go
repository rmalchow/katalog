package provider

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// FakeStep is one scripted answer of a Fake: a response, an error, or both (usage with an error).
type FakeStep struct {
	Response Response
	Err      error
	Delay    time.Duration // wait before answering; a context deadline during it is a timeout
}

// Answer is a step answering raw.
func Answer(raw string) FakeStep {
	return FakeStep{Response: Response{Raw: json.RawMessage(raw)}}
}

// Fail is a step failing with kind and status.
func Fail(kind Kind, status int) FakeStep {
	return FakeStep{Err: &Error{Kind: kind, Status: status, Message: "fake " + string(kind)}}
}

// Fake is a Provider for tests: it answers from a script, one step per call, and records every
// request. When the script is empty it uses Fallback, else fails.
type Fake struct {
	mu       sync.Mutex
	steps    []FakeStep
	requests []Request
	Fallback func(Request) (Response, error)
}

// NewFake returns a Fake with steps scripted.
func NewFake(steps ...FakeStep) *Fake { return &Fake{steps: steps} }

// Push appends steps to the script.
func (f *Fake) Push(steps ...FakeStep) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, steps...)
}

// Requests returns a copy of every request received, in order.
func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.requests...)
}

// Complete records r and answers with the next step.
func (f *Fake) Complete(ctx context.Context, r Request) (Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	var step *FakeStep
	if len(f.steps) > 0 {
		step = &f.steps[0]
		f.steps = f.steps[1:]
	}
	fb := f.Fallback
	f.mu.Unlock()
	if step == nil {
		if fb != nil {
			return fb(r)
		}
		return Response{}, errors.New("fake provider: no scripted answer")
	}
	if step.Delay > 0 {
		t := time.NewTimer(step.Delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return Response{}, &Error{Kind: KindTimeout, Message: "fake timeout"}
		case <-t.C:
		}
	}
	return step.Response, step.Err
}
