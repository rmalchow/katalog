package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestOK(t *testing.T) {
	rec := httptest.NewRecorder()
	ok(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestReadyz(t *testing.T) {
	for name, c := range map[string]struct {
		ready func(context.Context) error
		code  int
	}{
		"nil":     {nil, 200},
		"passing": {func(context.Context) error { return nil }, 200},
		"failing": {func(context.Context) error { return errors.New("down") }, 503},
	} {
		rec := httptest.NewRecorder()
		readyz(c.ready)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != c.code {
			t.Errorf("%s: got %d", name, rec.Code)
		}
		if c.code == 503 && rec.Body.String() != "not ready\n" {
			t.Errorf("%s: body %q", name, rec.Body.String())
		}
	}
}

// A handler that only returns once OnShutdown runs lets the drain finish well under Grace.
func TestOnShutdownEndsDrain(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	release, entered := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /block", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
	})
	done := make(chan error, 1)
	go func() {
		done <- Run(Options{Addr: addr, Grace: 30 * time.Second, OnShutdown: func() { close(release) }}, mux)
	}()
	for i := 0; ; i++ { // wait for the listener
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			break
		}
		if i > 100 {
			t.Fatal("server did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	go func() {
		if resp, err := http.Get("http://" + addr + "/block"); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered
	start := time.Now()
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	select {
	case err := <-done:
		if err != nil || time.Since(start) > 5*time.Second {
			t.Fatalf("Run: %v after %v", err, time.Since(start))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("drain did not finish")
	}
}
