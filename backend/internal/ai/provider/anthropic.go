package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// DefaultAnthropicURL is the base URL of the anthropic protocol when none is configured.
const DefaultAnthropicURL = "https://api.anthropic.com"

// Anthropic is a client for the Anthropic Messages API through the official SDK: the stable part
// carries a cache breakpoint, the answer format is output_config.format, and no tools are sent.
type Anthropic struct {
	client anthropic.Client
	key    string
	now    func() time.Time

	mu       sync.Mutex
	noEffort map[string]bool // models that refused output_config.effort: sent without it from then on
}

// NewAnthropic returns a client; baseURL "" means DefaultAnthropicURL, httpClient may be nil. The SDK
// reads no environment and retries nothing: the chain owns retries.
func NewAnthropic(baseURL, key string, httpClient *http.Client) *Anthropic {
	if baseURL == "" {
		baseURL = DefaultAnthropicURL
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	c := anthropic.NewClient(
		option.WithoutEnvironmentDefaults(),
		option.WithBaseURL(strings.TrimRight(baseURL, "/")+"/"),
		option.WithAPIKey(key),
		option.WithMaxRetries(0),
		option.WithHTTPClient(httpClient),
	)
	return &Anthropic{client: c, key: key, now: time.Now, noEffort: map[string]bool{}}
}

// String never shows the key.
func (c *Anthropic) String() string { return "provider.Anthropic" }

func (c *Anthropic) params(r Request, effort bool) (anthropic.MessageNewParams, error) {
	var schema map[string]any
	if err := json.Unmarshal(r.Schema, &schema); err != nil {
		return anthropic.MessageNewParams{}, fmt.Errorf("provider: schema: %w", err)
	}
	var blocks []anthropic.ContentBlockParamUnion
	if r.Stable != "" {
		blocks = append(blocks, anthropic.ContentBlockParamUnion{OfText: &anthropic.TextBlockParam{
			Text: r.Stable, CacheControl: anthropic.NewCacheControlEphemeralParam()}})
	}
	if r.Volatile != "" || len(blocks) == 0 {
		blocks = append(blocks, anthropic.NewTextBlock(r.Volatile))
	}
	msgs := []anthropic.MessageParam{anthropic.NewUserMessage(blocks...)}
	if r.Repair != nil {
		msgs = append(msgs,
			anthropic.NewAssistantMessage(anthropic.NewTextBlock(r.Repair.Answer)),
			anthropic.NewUserMessage(anthropic.NewTextBlock(repairText(r.Repair.Violations))))
	}
	max := r.MaxOutputTokens
	if max <= 0 {
		max = 4096
	}
	oc := anthropic.OutputConfigParam{Format: anthropic.JSONOutputFormatParam{Schema: schema}}
	if effort && r.Effort != "" {
		oc.Effort = anthropic.OutputConfigEffort(r.Effort)
	}
	return anthropic.MessageNewParams{
		Model:        anthropic.Model(r.Model),
		MaxTokens:    int64(max),
		System:       []anthropic.TextBlockParam{{Text: r.System}},
		Messages:     msgs,
		OutputConfig: oc,
	}, nil
}

// Complete sends r. A 400 naming the effort (a model without effort support) is sent once more
// without it, and that is remembered for the model.
func (c *Anthropic) Complete(ctx context.Context, r Request) (Response, error) {
	c.mu.Lock()
	effort := r.Effort != "" && !c.noEffort[r.Model]
	c.mu.Unlock()
	resp, pe := c.complete(ctx, r, effort)
	if pe != nil && effort && pe.Status == 400 && strings.Contains(strings.ToLower(pe.Message), "effort") {
		c.mu.Lock()
		c.noEffort[r.Model] = true
		c.mu.Unlock()
		resp, pe = c.complete(ctx, r, false)
	}
	if pe != nil {
		return resp, pe
	}
	return resp, nil
}

func (c *Anthropic) complete(ctx context.Context, r Request, effort bool) (Response, *Error) {
	p, err := c.params(r, effort)
	if err != nil {
		return Response{}, &Error{Kind: KindBadRequest, Message: err.Error()}
	}
	msg, err := c.client.Messages.New(ctx, p)
	if err != nil {
		return Response{}, c.callError(ctx, err)
	}
	resp, err := messageResponse(msg)
	if err != nil {
		return resp, asError(err)
	}
	return resp, nil
}

// callError maps an SDK error: an API status to its kind, anything else a transport error.
func (c *Anthropic) callError(ctx context.Context, err error) *Error {
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		ra := time.Duration(0)
		if ae.Response != nil {
			ra = parseRetryAfter(ae.Response.Header.Get("Retry-After"), c.now())
		}
		return statusError(ae.StatusCode, ra, ae.RawJSON(), c.key)
	}
	return transportError(ctx, err, c.key)
}

// messageResponse turns a message (single call or batch result) into a Response; a refusal is an
// error with the usage kept.
func messageResponse(msg *anthropic.Message) (Response, error) {
	res := Response{
		Model:        string(msg.Model),
		FinishReason: string(msg.StopReason),
		Usage: Usage{
			Input:       int(msg.Usage.InputTokens + msg.Usage.CacheCreationInputTokens),
			CachedInput: int(msg.Usage.CacheReadInputTokens),
			Output:      int(msg.Usage.OutputTokens),
		},
	}
	if msg.StopReason == anthropic.StopReasonRefusal {
		return res, &Error{Kind: KindRefused, Status: 200, Message: "the model refused to answer"}
	}
	var text strings.Builder
	for _, b := range msg.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	res.Raw = json.RawMessage(text.String())
	res.Truncated = msg.StopReason == anthropic.StopReasonMaxTokens
	return res, nil
}
