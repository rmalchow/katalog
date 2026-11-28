package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"
)

// OpenRouter's Batch API (kata-checks design.md Decision 15, verified 2026-11-28 in
// https://openrouter.ai/docs/guides/features/batch-api.md and the get-a-batch API reference):
// POST {base}/batches with one model, endpoint /v1/chat/completions and requests {custom_id, body};
// GET {base}/batches/{id} with status validating → in_progress → finalizing → completed (failed,
// expired, cancelled also end it), expires_at a Unix timestamp, results inline for small batches,
// else GET {base}/batches/{id}/results (409 while not ready). Each result {custom_id, id, response:
// {status_code, request_id, body}, error: {type, message, param}}, in any order; body is a chat
// completions answer parsed like a single call.
//
// Used only for the openai protocol at host openrouter.ai while the data policy is none: batches do
// not support zero data retention and the docs say nothing about data_collection, so the client
// sends no provider routing. The pagination of /results is not documented; this client reads
// either a bare array or {"data": [...], "has_more": bool} and pages with ?after=<last id>.

// OpenRouterBatch is the OpenAI client with OpenRouter's batch interface; DefaultProvider returns
// it only for OpenRouter with data policy none.
type OpenRouterBatch struct{ *OpenAI }

var _ BatchProvider = OpenRouterBatch{}

// openRouterWindow is the completion window when the batch object names no expires_at.
const openRouterWindow = 24 * time.Hour

// maxResultPages bounds the /results pages read in one poll.
const maxResultPages = 20

// NewOpenRouterBatch returns the batch-capable client for an OpenRouter base URL.
func NewOpenRouterBatch(baseURL, key string, httpClient *http.Client) OpenRouterBatch {
	return OpenRouterBatch{NewOpenAI(baseURL, key, PolicyNone, httpClient)}
}

// BatchProtocol is BatchOpenRouter.
func (c OpenRouterBatch) BatchProtocol() string { return BatchOpenRouter }

type orBatchItem struct {
	CustomID string    `json:"custom_id"`
	Body     oaRequest `json:"body"`
}

type orBatchRequest struct {
	Model            string        `json:"model"` // the normal slug; OpenRouter resolves its batch variant
	Endpoint         string        `json:"endpoint"`
	CompletionWindow string        `json:"completion_window"` // only "24h" is accepted
	Requests         []orBatchItem `json:"requests"`
}

type orResult struct {
	CustomID string `json:"custom_id"`
	ID       string `json:"id"`
	Response *struct {
		StatusCode int             `json:"status_code"`
		Body       json.RawMessage `json:"body"`
	} `json:"response"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

type orBatch struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	ExpiresAt *int64     `json:"expires_at"`
	Results   []orResult `json:"results"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// SubmitBatch posts rs as one batch; every request must name the same model.
func (c OpenRouterBatch) SubmitBatch(ctx context.Context, rs []BatchRequest) (Batch, error) {
	if len(rs) == 0 {
		return Batch{}, &Error{Kind: KindBadRequest, Message: "empty batch"}
	}
	body := orBatchRequest{Model: rs[0].Request.Model, Endpoint: "/v1/chat/completions", CompletionWindow: "24h"}
	for _, r := range rs {
		if r.Request.Model != body.Model {
			return Batch{}, &Error{Kind: KindBadRequest, Message: "a batch has one model"}
		}
		b := c.body(r.Request, false)
		b.Provider = nil // no provider routing in batches (Decision 15)
		body.Requests = append(body.Requests, orBatchItem{CustomID: r.CustomID, Body: b})
	}
	var out orBatch
	if err := c.call(ctx, http.MethodPost, "/batches", body, &out); err != nil {
		return Batch{}, err
	}
	if out.ID == "" {
		return Batch{}, &Error{Kind: KindServer, Message: "malformed batch response from provider"}
	}
	exp := c.now().Add(openRouterWindow)
	if out.ExpiresAt != nil && *out.ExpiresAt > 0 {
		exp = time.Unix(*out.ExpiresAt, 0)
	}
	return Batch{ID: out.ID, ExpiresAt: exp.Add(time.Hour)}, nil
}

// PollBatch reads the batch and, once it has ended, its results.
func (c OpenRouterBatch) PollBatch(ctx context.Context, batchID string) (BatchStatus, error) {
	var b orBatch
	if err := c.call(ctx, http.MethodGet, "/batches/"+url.PathEscape(batchID), nil, &b); err != nil {
		return BatchStatus{}, err
	}
	st := BatchStatus{}
	switch b.Status {
	case "completed":
		st.Ended = true
	case "failed", "expired", "cancelled":
		st.Ended, st.Failed = true, true
		st.Message = "batch " + b.Status
		if b.Error != nil {
			st.Message = Redact("batch "+b.Status+": "+b.Error.Message, c.key)
		}
	default:
		return BatchStatus{}, nil
	}
	results := b.Results
	if results == nil && !st.Failed {
		var err error
		if results, err = c.results(ctx, batchID); err != nil {
			return BatchStatus{}, err
		}
	}
	for _, r := range results {
		st.Results = append(st.Results, c.result(r))
	}
	return st, nil
}

// results pages through GET /batches/{id}/results.
func (c OpenRouterBatch) results(ctx context.Context, batchID string) ([]orResult, error) {
	var all []orResult
	after := ""
	for range maxResultPages {
		path := "/batches/" + url.PathEscape(batchID) + "/results"
		if after != "" {
			path += "?after=" + url.QueryEscape(after)
		}
		var raw json.RawMessage
		if err := c.call(ctx, http.MethodGet, path, nil, &raw); err != nil {
			return nil, err
		}
		var page struct {
			Data    []orResult `json:"data"`
			Results []orResult `json:"results"`
			HasMore bool       `json:"has_more"`
		}
		if len(bytes.TrimSpace(raw)) > 0 && bytes.TrimSpace(raw)[0] == '[' {
			if err := json.Unmarshal(raw, &page.Data); err != nil {
				return nil, &Error{Kind: KindServer, Message: "malformed batch results from provider"}
			}
		} else if err := json.Unmarshal(raw, &page); err != nil {
			return nil, &Error{Kind: KindServer, Message: "malformed batch results from provider"}
		}
		items := append(page.Data, page.Results...)
		all = append(all, items...)
		if !page.HasMore || len(items) == 0 {
			return all, nil
		}
		after = items[len(items)-1].ID
	}
	return all, nil
}

// result maps one result item: the body is a chat completions answer.
func (c OpenRouterBatch) result(r orResult) BatchResult {
	out := BatchResult{CustomID: r.CustomID}
	switch {
	case r.Error != nil:
		out.Err = &Error{Kind: KindBadRequest, Message: Redact("batch request errored: "+r.Error.Type+": "+r.Error.Message, c.key)}
	case r.Response == nil:
		out.Err = &Error{Kind: KindServer, Message: "batch result without response"}
	case r.Response.StatusCode/100 != 2:
		out.Err = statusError(r.Response.StatusCode, 0, string(r.Response.Body), c.key)
	default:
		out.Response, out.Err = parseChat(r.Response.Body, r.Response.StatusCode)
	}
	return out
}

// call sends one JSON request to {base}{path} and decodes a 2xx answer into out.
func (c OpenRouterBatch) call(ctx context.Context, method, path string, in, out any) error {
	var rd io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return &Error{Kind: KindBadRequest, Message: Redact(err.Error(), c.key)}
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return transportError(ctx, err, c.key)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return transportError(ctx, err, c.key)
	}
	if resp.StatusCode/100 != 2 {
		return statusError(resp.StatusCode, parseRetryAfter(resp.Header.Get("Retry-After"), c.now()), string(data), c.key)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &Error{Kind: KindServer, Status: resp.StatusCode, Message: "malformed response from provider"}
	}
	return nil
}
