package provider

import (
	"context"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
)

// The Anthropic Message Batches API (kata-checks design.md Decision 14): one request per job,
// custom_id the job id, params built exactly as a single call (system, the stable block with its
// cache breakpoint, the volatile block, output_config.format, max_tokens; never tools). Anthropic
// processes a batch within 24 hours; results are streamed as JSONL once it has ended.

var _ BatchProvider = (*Anthropic)(nil)

// anthropicWindow is the completion window of a Message Batch; ExpiresAt adds an hour.
const anthropicWindow = 24 * time.Hour

// BatchProtocol is BatchAnthropic.
func (c *Anthropic) BatchProtocol() string { return BatchAnthropic }

// SubmitBatch creates a Message Batch of rs.
func (c *Anthropic) SubmitBatch(ctx context.Context, rs []BatchRequest) (Batch, error) {
	if len(rs) == 0 {
		return Batch{}, &Error{Kind: KindBadRequest, Message: "empty batch"}
	}
	reqs := make([]anthropic.MessageBatchNewParamsRequest, 0, len(rs))
	for _, r := range rs {
		p, err := c.params(r.Request)
		if err != nil {
			return Batch{}, &Error{Kind: KindBadRequest, Message: err.Error()}
		}
		reqs = append(reqs, anthropic.MessageBatchNewParamsRequest{CustomID: r.CustomID,
			Params: anthropic.MessageBatchNewParamsRequestParams{
				Model: p.Model, MaxTokens: p.MaxTokens, System: p.System, Messages: p.Messages,
				OutputConfig: p.OutputConfig,
			}})
	}
	b, err := c.client.Messages.Batches.New(ctx, anthropic.MessageBatchNewParams{Requests: reqs})
	if err != nil {
		return Batch{}, c.callError(ctx, err)
	}
	exp := c.now().Add(anthropicWindow)
	if !b.ExpiresAt.IsZero() {
		exp = b.ExpiresAt
	}
	return Batch{ID: b.ID, ExpiresAt: exp.Add(time.Hour)}, nil
}

// PollBatch reads the batch; once processing has ended it streams every result.
func (c *Anthropic) PollBatch(ctx context.Context, batchID string) (BatchStatus, error) {
	b, err := c.client.Messages.Batches.Get(ctx, batchID, anthropic.MessageBatchGetParams{})
	if err != nil {
		return BatchStatus{}, c.callError(ctx, err)
	}
	if b.ProcessingStatus != anthropic.MessageBatchProcessingStatusEnded {
		return BatchStatus{}, nil
	}
	st := BatchStatus{Ended: true}
	stream := c.client.Messages.Batches.ResultsStreaming(ctx, batchID, anthropic.MessageBatchResultsParams{})
	defer stream.Close()
	for stream.Next() {
		item := stream.Current()
		r := BatchResult{CustomID: item.CustomID}
		switch item.Result.Type {
		case "succeeded":
			msg := item.Result.Message
			r.Response, r.Err = messageResponse(&msg)
		case "errored":
			r.Err = &Error{Kind: KindBadRequest,
				Message: Redact("batch request errored: "+item.Result.Error.Error.Type+": "+item.Result.Error.Error.Message, c.key)}
		case "canceled":
			r.Err = &Error{Kind: KindServer, Message: "batch request cancelled"}
		case "expired":
			r.Err = &Error{Kind: KindTimeout, Message: "batch request expired"}
		default:
			r.Err = &Error{Kind: KindServer, Message: Redact("unknown batch result type "+item.Result.Type, "")}
		}
		st.Results = append(st.Results, r)
	}
	if err := stream.Err(); err != nil {
		return BatchStatus{}, c.callError(ctx, err)
	}
	return st, nil
}
