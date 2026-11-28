package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// OpenAI is a client for an OpenAI-compatible POST {baseURL}/chat/completions: OpenRouter, OpenAI,
// Ollama, vLLM, LM Studio. Hand-written in the style of search/embed.go.
type OpenAI struct {
	baseURL    string
	key        string // sent as Bearer only when set
	dataPolicy string
	http       *http.Client
	now        func() time.Time

	mu         sync.Mutex
	downgraded map[string]bool // baseURL+"\x00"+model → json_object instead of json_schema
}

// NewOpenAI returns a client; httpClient may be nil. Timeouts come from the caller's context.
func NewOpenAI(baseURL, key, dataPolicy string, httpClient *http.Client) *OpenAI {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &OpenAI{baseURL: strings.TrimRight(baseURL, "/"), key: key, dataPolicy: dataPolicy, http: httpClient,
		now: time.Now, downgraded: map[string]bool{}}
}

// String never shows the key.
func (c *OpenAI) String() string { return "provider.OpenAI{" + c.baseURL + "}" }

type oaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// oaRequest is the whole request body: there is deliberately no field for tools or functions.
type oaRequest struct {
	Model          string         `json:"model"`
	Messages       []oaMessage    `json:"messages"`
	ResponseFormat map[string]any `json:"response_format"`
	MaxTokens      int            `json:"max_tokens,omitempty"`
	Provider       map[string]any `json:"provider,omitempty"`  // OpenRouter only
	Reasoning      map[string]any `json:"reasoning,omitempty"` // OpenRouter only
	Usage          map[string]any `json:"usage,omitempty"`     // OpenRouter only
}

type oaResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content *string `json:"content"`
			Refusal *string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int      `json:"prompt_tokens"`
		CompletionTokens    int      `json:"completion_tokens"`
		Cost                *float64 `json:"cost"`
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		CompletionTokensDetails *struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
}

func (c *OpenAI) body(r Request, jsonObject bool) oaRequest {
	user := r.Stable
	if r.Volatile != "" {
		if user != "" {
			user += "\n\n"
		}
		user += r.Volatile
	}
	msgs := []oaMessage{{"system", r.System}, {"user", user}}
	if r.Repair != nil {
		msgs = append(msgs, oaMessage{"assistant", r.Repair.Answer}, oaMessage{"user", repairText(r.Repair.Violations)})
	}
	b := oaRequest{Model: r.Model, Messages: msgs, MaxTokens: r.MaxOutputTokens}
	if jsonObject {
		b.ResponseFormat = map[string]any{"type": "json_object"}
	} else {
		name := r.SchemaName
		if name == "" {
			name = "answer"
		}
		b.ResponseFormat = map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": name, "strict": true, "schema": r.Schema}}
	}
	if IsOpenRouter(c.baseURL) {
		b.Provider = openRouterProvider(c.baseURL, c.dataPolicy)
		b.Usage = map[string]any{"include": true}
		if r.Effort != "" {
			// OpenRouter maps it to each model's own control and ignores it for models without one.
			b.Reasoning = map[string]any{"effort": r.Effort}
		}
	}
	return b
}

// Complete sends r. A 400 naming response_format or json_schema is retried once with json_object,
// and the downgrade is remembered for this base URL and model.
func (c *OpenAI) Complete(ctx context.Context, r Request) (Response, error) {
	dk := c.baseURL + "\x00" + r.Model
	c.mu.Lock()
	down := c.downgraded[dk]
	c.mu.Unlock()
	resp, err := c.do(ctx, c.body(r, down))
	var pe *Error
	if !down && errors.As(err, &pe) && pe.Status == 400 &&
		(strings.Contains(pe.Message, "response_format") || strings.Contains(pe.Message, "json_schema")) {
		c.mu.Lock()
		c.downgraded[dk] = true
		c.mu.Unlock()
		resp, err = c.do(ctx, c.body(r, true))
	}
	return resp, err
}

func (c *OpenAI) do(ctx context.Context, b oaRequest) (Response, error) {
	body, err := json.Marshal(b)
	if err != nil {
		return Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Response{}, &Error{Kind: KindBadRequest, Message: Redact(err.Error(), c.key)}
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, transportError(ctx, err, c.key)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Response{}, transportError(ctx, err, c.key)
	}
	if resp.StatusCode/100 != 2 {
		return Response{}, statusError(resp.StatusCode, parseRetryAfter(resp.Header.Get("Retry-After"), c.now()),
			string(data), c.key)
	}
	return parseChat(data, resp.StatusCode)
}

// parseChat parses a chat completions answer (a single call's body or a batch result's body).
func parseChat(data []byte, status int) (Response, error) {
	var out oaResponse
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return Response{}, &Error{Kind: KindServer, Status: status, Message: "malformed response from provider"}
	}
	res := Response{Model: out.Model}
	if u := out.Usage; u != nil {
		res.Usage = Usage{Input: u.PromptTokens, Output: u.CompletionTokens}
		if u.PromptTokensDetails != nil {
			// OpenAI counts cached tokens inside prompt_tokens; Usage keeps them apart.
			res.Usage.CachedInput = u.PromptTokensDetails.CachedTokens
			res.Usage.Input -= u.PromptTokensDetails.CachedTokens
		}
		if u.CompletionTokensDetails != nil {
			// A part of completion_tokens: Output stays the full completion count.
			res.Usage.Reasoning = u.CompletionTokensDetails.ReasoningTokens
		}
		res.CostUSD = u.Cost
	}
	ch := out.Choices[0]
	if ch.FinishReason == "content_filter" || (ch.Message.Refusal != nil && *ch.Message.Refusal != "") {
		return res, &Error{Kind: KindRefused, Status: status, Message: "the model refused to answer"}
	}
	if ch.Message.Content != nil {
		res.Raw = json.RawMessage(*ch.Message.Content)
	}
	res.Truncated = ch.FinishReason == "length"
	res.FinishReason = ch.FinishReason
	return res, nil
}

// transportError maps a failed round trip: a deadline is a timeout, anything else a server error.
func transportError(ctx context.Context, err error, key string) *Error {
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		return &Error{Kind: KindTimeout, Message: "the provider did not answer in time"}
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) && ne.Timeout() {
		return &Error{Kind: KindTimeout, Message: "the provider did not answer in time"}
	}
	return &Error{Kind: KindServer, Message: Redact(err.Error(), key)}
}
