package provider

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Batch clients (kata-checks design.md Decisions 14, 15) against httptest servers. Written for the
// no-testing run: compiled by go vet, not run.

func batchRequests(model string, ids ...string) []BatchRequest {
	out := make([]BatchRequest, len(ids))
	for i, id := range ids {
		r := testRequest()
		r.Model = model
		out[i] = BatchRequest{CustomID: id, Request: r}
	}
	return out
}

func TestAnthropicSubmitBatch(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msgbatch_01","type":"message_batch","processing_status":"in_progress",
			"created_at":"2026-11-28T15:00:00Z","expires_at":"2026-11-29T15:00:00Z","request_counts":{}}`)
	})
	c := NewAnthropic(rec.srv.URL, "test-key-not-real", nil)
	b, err := c.SubmitBatch(t.Context(), batchRequests("claude-haiku-5-5", "job-1", "job-2"))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "msgbatch_01" || b.ExpiresAt.Format("2006-01-02T15") != "2026-11-29T16" {
		t.Fatalf("%+v", b)
	}
	if rec.paths[0] != "/v1/messages/batches" {
		t.Fatal(rec.paths)
	}
	reqs, _ := rec.bodies[0]["requests"].([]any)
	if len(reqs) != 2 {
		t.Fatalf("%v", rec.bodies[0])
	}
	for i, r := range reqs {
		m := r.(map[string]any)
		if m["custom_id"] != []string{"job-1", "job-2"}[i] {
			t.Fatal(m["custom_id"])
		}
		params := m["params"].(map[string]any)
		noTools(t, params)
		if params["model"] != "claude-haiku-5-5" || params["output_config"] == nil {
			t.Fatalf("%v", params)
		}
	}
}

func TestAnthropicPollBatch(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		if i == 0 {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"msgbatch_01","type":"message_batch","processing_status":"ended","request_counts":{}}`)
			return
		}
		w.Header().Set("Content-Type", "application/x-jsonl")
		// Out of request order; one errored.
		io.WriteString(w, `{"custom_id":"job-2","result":{"type":"errored","error":{"type":"error","error":{"type":"invalid_request_error","message":"bad"}}}}`+"\n"+
			`{"custom_id":"job-1","result":{"type":"succeeded","message":{"id":"m","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[{"type":"text","text":"{\"ok\":true}"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":3}}}}`+"\n")
	})
	c := NewAnthropic(rec.srv.URL, "test-key-not-real", nil)
	st, err := c.PollBatch(t.Context(), "msgbatch_01")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Ended || st.Failed || len(st.Results) != 2 {
		t.Fatalf("%+v", st)
	}
	byID := map[string]BatchResult{}
	for _, r := range st.Results {
		byID[r.CustomID] = r
	}
	if r := byID["job-1"]; r.Err != nil || string(r.Response.Raw) != `{"ok":true}` || r.Response.Usage.Input != 10 {
		t.Fatalf("%+v", r)
	}
	if byID["job-2"].Err == nil {
		t.Fatal("errored result without error")
	}
}

func TestAnthropicPollNotEnded(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msgbatch_01","type":"message_batch","processing_status":"in_progress","request_counts":{}}`)
	})
	st, err := NewAnthropic(rec.srv.URL, "test-key-not-real", nil).PollBatch(t.Context(), "msgbatch_01")
	if err != nil || st.Ended || len(rec.paths) != 1 {
		t.Fatal(err, st, rec.paths)
	}
}

func TestOpenRouterSubmitBatch(t *testing.T) {
	rec := newRecorder(t, func(i int, w http.ResponseWriter) {
		w.WriteHeader(http.StatusAccepted)
		io.WriteString(w, `{"id":"batch_1","status":"validating","expires_at":1796000000}`)
	})
	c := NewOpenRouterBatch(rec.srv.URL, "test-key-not-real", nil)
	b, err := c.SubmitBatch(t.Context(), batchRequests("anthropic/claude-haiku-5.5", "job-1"))
	if err != nil || b.ID != "batch_1" {
		t.Fatal(err, b)
	}
	if rec.paths[0] != "/batches" {
		t.Fatal(rec.paths)
	}
	body := rec.bodies[0]
	if body["model"] != "anthropic/claude-haiku-5.5" || body["endpoint"] != "/v1/chat/completions" ||
		body["completion_window"] != "24h" {
		t.Fatalf("%v", body)
	}
	item := body["requests"].([]any)[0].(map[string]any)
	inner := item["body"].(map[string]any)
	noTools(t, inner)
	if item["custom_id"] != "job-1" || inner["provider"] != nil || inner["stream"] != nil {
		t.Fatalf("%v", item)
	}
	if _, err := c.SubmitBatch(t.Context(), append(batchRequests("a", "x"), batchRequests("b", "y")...)); err == nil {
		t.Fatal("two models in one batch accepted")
	}
}

func TestOpenRouterSubmitErrors(t *testing.T) {
	for _, status := range []int{400, 402, 404} {
		rec := newRecorder(t, func(i int, w http.ResponseWriter) {
			w.WriteHeader(status)
			io.WriteString(w, `{"error":{"message":"no batch variant"}}`)
		})
		_, err := NewOpenRouterBatch(rec.srv.URL, "test-key-not-real", nil).SubmitBatch(t.Context(), batchRequests("m", "job-1"))
		var pe *Error
		if !errors.As(err, &pe) || pe.Status != status {
			t.Fatalf("%d: %v", status, err)
		}
	}
}

func TestOpenRouterPollInlineAndPaged(t *testing.T) {
	answer := `{"model":"m","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}],"usage":{"prompt_tokens":5,"completion_tokens":2,"cost":0.0001}}`
	inline := newRecorder(t, func(i int, w http.ResponseWriter) {
		io.WriteString(w, `{"id":"batch_1","status":"completed","results":[
			{"custom_id":"job-2","id":"r2","response":null,"error":{"type":"server_error","message":"x","param":null}},
			{"custom_id":"job-1","id":"r1","response":{"status_code":200,"request_id":null,"body":`+answer+`},"error":null}]}`)
	})
	st, err := NewOpenRouterBatch(inline.srv.URL, "", nil).PollBatch(t.Context(), "batch_1")
	if err != nil || !st.Ended || len(st.Results) != 2 {
		t.Fatal(err, st)
	}
	for _, r := range st.Results {
		switch r.CustomID {
		case "job-1":
			if r.Err != nil || r.Response.CostUSD == nil || string(r.Response.Raw) != `{"ok":true}` {
				t.Fatalf("%+v", r)
			}
		case "job-2":
			if r.Err == nil {
				t.Fatal("errored result without error")
			}
		}
	}
	paged := newRecorder(t, func(i int, w http.ResponseWriter) {
		switch i {
		case 0:
			io.WriteString(w, `{"id":"batch_1","status":"completed","results":null}`)
		case 1:
			io.WriteString(w, `{"data":[{"custom_id":"job-1","id":"r1","response":{"status_code":200,"body":`+answer+`},"error":null}],"has_more":true}`)
		default:
			io.WriteString(w, `{"data":[{"custom_id":"job-2","id":"r2","response":{"status_code":200,"body":`+answer+`},"error":null}],"has_more":false}`)
		}
	})
	st, err = NewOpenRouterBatch(paged.srv.URL, "", nil).PollBatch(t.Context(), "batch_1")
	if err != nil || len(st.Results) != 2 || !strings.HasSuffix(paged.paths[1], "/results") {
		t.Fatal(err, st, paged.paths)
	}
}

func TestOpenRouterPollStates(t *testing.T) {
	for status, want := range map[string]BatchStatus{
		"in_progress": {}, "finalizing": {}, "completed": {Ended: true},
		"expired": {Ended: true, Failed: true}, "failed": {Ended: true, Failed: true},
	} {
		rec := newRecorder(t, func(i int, w http.ResponseWriter) {
			io.WriteString(w, `{"id":"b","status":"`+status+`","results":[]}`)
		})
		st, err := NewOpenRouterBatch(rec.srv.URL, "", nil).PollBatch(t.Context(), "b")
		if err != nil || st.Ended != want.Ended || st.Failed != want.Failed {
			t.Fatalf("%s: %v %+v", status, err, st)
		}
	}
}
