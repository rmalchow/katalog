package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxBody = 8 << 20

// apiClient talks to one instance's api. token is nil for anonymous calls; force asks for a
// refreshed token (used once after a 401).
type apiClient struct {
	base  string
	http  *http.Client
	token func(ctx context.Context, force bool) (string, error)
}

func newAPIClient(base string, token func(context.Context, bool) (string, error)) *apiClient {
	return &apiClient{base: base, http: &http.Client{Timeout: 30 * time.Second}, token: token}
}

// do sends a JSON request and decodes a 2xx JSON answer into out (nil, or *json.RawMessage for
// pass-through). Errors are *Error: api envelope (exit by status), unreachable, or the token
// func's own error unchanged.
func (a *apiClient) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	_, err := a.doStatus(ctx, method, path, query, body, out)
	return err
}

// doStatus is do that also returns the 2xx status (0 on failure), for answers whose meaning
// depends on it (202 queued vs 200 already running).
func (a *apiClient) doStatus(ctx context.Context, method, path string, query url.Values, body, out any) (int, error) {
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, failErr("encode", "encoding request: %s", err)
		}
		payload = b
	}
	force := false
	for {
		status, data, err := a.once(ctx, method, path, query, payload, force)
		if err != nil {
			return 0, err
		}
		if status == http.StatusUnauthorized && a.token != nil && !force {
			force = true
			continue
		}
		if status >= 200 && status < 300 {
			if out == nil {
				return status, nil
			}
			if !json.Valid(data) {
				return 0, unreachableErr("%s %s: the answer is not JSON (is this a Katalog instance?)", method, path)
			}
			if raw, ok := out.(*json.RawMessage); ok {
				*raw = append((*raw)[:0], data...)
				return status, nil
			}
			if err := json.Unmarshal(data, out); err != nil {
				return 0, unreachableErr("%s %s: unexpected answer: %s", method, path, err)
			}
			return status, nil
		}
		return 0, apiError(status, data)
	}
}

func (a *apiClient) once(ctx context.Context, method, path string, query url.Values, payload []byte, force bool) (int, []byte, error) {
	u := strings.TrimRight(a.base, "/") + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, failErr("request", "%s", err)
	}
	req.Header.Set("User-Agent", "katalog-cli/"+buildVersion())
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a.token != nil {
		tok, err := a.token(ctx, force)
		if err != nil {
			return 0, nil, err // already an *Error from freshToken
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	hc := a.http
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err() // Main turns a cancelled context into exit 130
		}
		// url.Error text carries the URL, never the Authorization header.
		return 0, nil, unreachableErr("cannot reach %s: %s", a.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return 0, nil, unreachableErr("reading answer from %s: %s", a.base, err)
	}
	if len(data) > maxBody {
		return 0, nil, unreachableErr("answer from %s is larger than 8 MiB", a.base)
	}
	return resp.StatusCode, data, nil
}

// apiError maps a non-2xx answer: 401 → 3, 5xx → 4, everything else → 1 (design Decision 4).
func apiError(status int, data []byte) *Error {
	var env struct {
		Error struct{ Code, Message string }
	}
	code, msg := "http_"+strconv.Itoa(status), http.StatusText(status)
	if json.Unmarshal(data, &env) == nil && env.Error.Code != "" {
		code, msg = env.Error.Code, env.Error.Message
	}
	if msg == "" {
		msg = code
	}
	exit := 1
	switch {
	case status == http.StatusUnauthorized:
		exit = 3
		code = "session_expired" // a 401 after the forced refresh: the login is no good
	case status >= 500:
		exit = 4
	}
	e := newErr(code, exit, "%s", msg)
	e.Status = status
	return e
}
