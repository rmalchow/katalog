package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAPIClientDo(t *testing.T) {
	var got struct {
		auth, ct, query, body string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.auth, got.ct, got.query, got.body = r.Header.Get("Authorization"), r.Header.Get("Content-Type"), r.URL.RawQuery, string(b)
		switch r.URL.Path {
		case "/ok":
			io.WriteString(w, `{"n":12345678901234567}`)
		case "/nf":
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"code":"not_found","message":"not found"}}`)
		case "/unk":
			w.WriteHeader(422)
			io.WriteString(w, `{"error":{"code":"unknown_commit","message":"commit not found"}}`)
		case "/html":
			w.WriteHeader(502)
			io.WriteString(w, `<html>bad gateway</html>`)
		case "/arr":
			io.WriteString(w, `[]`)
		case "/big":
			io.WriteString(w, strings.Repeat(" ", 9<<20)+`{}`)
		}
	}))
	defer srv.Close()
	c := newAPIClient(srv.URL)
	ctx := context.Background()

	m, err := c.do(ctx, "Bearer abc", "POST", "/ok", url.Values{"q": {"a b"}}, map[string]int{"x": 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.auth != "Bearer abc" || got.ct != "application/json" || got.query != "q=a+b" || got.body != `{"x":1}` {
		t.Fatalf("request: %+v", got)
	}
	if n, ok := m["n"].(json.Number); !ok || n.String() != "12345678901234567" {
		t.Fatalf("number: %#v", m["n"])
	}

	_, err = c.do(ctx, "", "GET", "/nf", nil, nil)
	var ae *apiError
	if !errors.As(err, &ae) || err.Error() != "not_found: not found (HTTP 404)" || got.auth != "" {
		t.Fatalf("404: %v", err)
	}
	_, err = c.do(ctx, "x", "GET", "/unk", nil, nil)
	if err == nil || !strings.HasSuffix(err.Error(), "before submitting.") {
		t.Fatalf("hint: %v", err)
	}
	if _, err = c.do(ctx, "x", "GET", "/html", nil, nil); err != errUnavailable {
		t.Fatalf("html: %v", err)
	}
	if _, err = c.do(ctx, "x", "GET", "/arr", nil, nil); err == nil || !strings.Contains(err.Error(), "unexpected answer") {
		t.Fatalf("array: %v", err)
	}
	if _, err = c.do(ctx, "x", "GET", "/big", nil, nil); err != errUnavailable {
		t.Fatalf("big: %v", err)
	}
	srv.Close()
	if _, err = c.do(ctx, "x", "GET", "/ok", nil, nil); err != errUnavailable {
		t.Fatalf("closed: %v", err)
	}
}

func TestAPIClientTimeouts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	c := newAPIClient(srv.URL)
	if c.http.Timeout != 0 || c.timeout != 30*time.Second {
		t.Fatalf("defaults: client timeout %v, per call %v", c.http.Timeout, c.timeout)
	}
	c.timeout = 50 * time.Millisecond
	if _, err := c.do(context.Background(), "", "GET", "/", nil, nil); err != errUnavailable {
		t.Fatalf("default limit: %v", err)
	}
	if _, err := c.doWithin(context.Background(), time.Second, "", "GET", "/", nil, nil); err != nil {
		t.Fatalf("longer limit: %v", err)
	}
	// an earlier deadline of the caller wins over the longer limit
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.doWithin(ctx, time.Second, "", "GET", "/", nil, nil); err != errUnavailable {
		t.Fatalf("caller deadline: %v", err)
	}
	// cancelling the caller aborts the call
	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	if _, err := c.doWithin(ctx, time.Second, "", "GET", "/", nil, nil); err != errUnavailable || time.Since(start) > 120*time.Millisecond {
		t.Fatalf("cancel: %v after %v", err, time.Since(start))
	}
}
