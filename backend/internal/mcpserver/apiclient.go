package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

const maxAnswer = 8 << 20

var errUnavailable = errors.New("api_unavailable: the Katalog api could not be reached; try again later")

var errUnexpected = errors.New("api_unavailable: unexpected answer from the Katalog api")

// ponytail: three hints in a map; add one when a code keeps confusing agents.
var hints = map[string]string{
	"unknown_commit":       "Push the commit to the attempt's repository (git push) before submitting.",
	"commit_not_on_branch": "Submit a commit that is on the attempt's main branch.",
	"already_submitted":    "This commit is already a submission; commit your corrections and submit the new commit.",
}

// apiError is an error envelope of the api.
type apiError struct {
	Status        int
	Code, Message string
}

func (e *apiError) Error() string {
	s := fmt.Sprintf("%s: %s (HTTP %d)", e.Code, e.Message, e.Status)
	if h := hints[e.Code]; h != "" {
		s += " " + h
	}
	return s
}

// defaultTimeout is how long one api call may take unless a tool asks for longer.
const defaultTimeout = 30 * time.Second

type apiClient struct {
	base string
	http *http.Client // no Client.Timeout: every call gets its deadline through its context
	// timeout is the default per-call limit; waitUnit and waitGrace turn wait_for_questionnaire's and wait_for_review's
	// `wait` seconds into its limit (wait*waitUnit + waitGrace). Fields so tests can shorten them.
	timeout, waitUnit, waitGrace time.Duration
}

func newAPIClient(base string) *apiClient {
	return &apiClient{base: base, http: &http.Client{}, timeout: defaultTimeout, waitUnit: time.Second, waitGrace: 10 * time.Second}
}

// do calls the api with the caller's Authorization header value, verbatim, and returns the JSON object answered.
// The call is limited to the default timeout.
func (c *apiClient) do(ctx context.Context, authorization, method, path string, query url.Values, body any) (map[string]any, error) {
	return c.doWithin(ctx, c.timeout, authorization, method, path, query, body)
}

// doWithin is do with limit d for this one call. A context that already carries an earlier deadline
// wins, and the caller's cancellation still aborts the request.
func (c *apiClient) doWithin(ctx context.Context, d time.Duration, authorization, method, path string, query url.Values, body any) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "katalog-mcp")
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("api request failed", "method", method, "path", path, "err", err)
		return nil, errUnavailable
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil || len(b) > maxAnswer {
		slog.Warn("api answer unreadable or too large", "method", method, "path", path, "status", resp.StatusCode, "err", err)
		return nil, errUnavailable
	}
	if resp.StatusCode/100 == 2 {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var m map[string]any
		if err := dec.Decode(&m); err != nil || m == nil {
			slog.Warn("api answer is not a JSON object", "method", method, "path", path, "status", resp.StatusCode, "err", err)
			return nil, errUnexpected
		}
		return m, nil
	}
	var env struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if json.Unmarshal(b, &env) != nil || env.Error.Code == "" {
		slog.Warn("api answered without an error envelope", "method", method, "path", path, "status", resp.StatusCode)
		return nil, errUnavailable
	}
	return nil, &apiError{resp.StatusCode, env.Error.Code, env.Error.Message}
}
