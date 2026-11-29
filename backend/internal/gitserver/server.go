// Package gitserver is the git binary's HTTP side: it authenticates smart HTTP requests against the
// api, hands them to git http-backend and creates bare repositories on request.
package gitserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

type Options struct {
	RepoRoot     string // absolute, must exist and be writable
	APIURL       string // KATALOG_API_INTERNAL_URL
	Secret       string // KATALOG_INTERNAL_SECRET
	MaxPushBytes int64
	HookCommand  []string // main: {os.Executable(), "hook"}; tests: their own binary
	HTTP         *http.Client
}

type Server struct {
	o        Options
	git      string // path of the git executable
	hooksDir string
	http     *http.Client

	// ponytail: exists for tests only (the commit race test moves the ref here); nil in production.
	beforeUpdateRef func()
}

func New(o Options) (*Server, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("gitserver: git not found on PATH: %w", err)
	}
	if err := checkDir(o.RepoRoot); err != nil {
		return nil, err
	}
	if len(o.HookCommand) == 0 {
		return nil, errors.New("gitserver: HookCommand is required")
	}
	probe, err := os.CreateTemp(o.RepoRoot, ".tmp-probe-")
	if err != nil {
		return nil, fmt.Errorf("gitserver: repo root not writable: %w", err)
	}
	probe.Close()
	os.Remove(probe.Name())

	dir, err := os.MkdirTemp("", "katalog-hooks-")
	if err != nil {
		return nil, err
	}
	script := "#!/bin/sh\nexec"
	for _, a := range o.HookCommand {
		script += " " + shQuote(a)
	}
	for _, name := range []string{"pre-receive", "post-receive"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script+" "+shQuote(name)+"\n"), 0o755); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	c := o.HTTP
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	return &Server{o: o, git: git, hooksDir: dir, http: c}, nil
}

func checkDir(p string) error {
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return fmt.Errorf("gitserver: repo root %q is not an existing directory", p)
	}
	return nil
}

// shQuote single-quotes s for /bin/sh.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s *Server) Mux() *http.ServeMux {
	m := http.NewServeMux()
	m.Handle("PUT /internal/v1/repos/{id}", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.createRepo)))
	m.Handle("DELETE /internal/v1/repos/{id}", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.removeRepo)))
	m.Handle("POST /internal/v1/repos/{id}/refs", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.createRefHandler)))
	m.Handle("POST /internal/v1/repos/{id}/fetch", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.fetchHandler)))
	m.Handle("POST /internal/v1/repos/{id}/commits", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.commit)))
	m.Handle("GET /internal/v1/repos/{id}/refs", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.refs)))
	m.Handle("GET /internal/v1/repos/{id}/tree", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.tree)))
	m.Handle("GET /internal/v1/repos/{id}/blobs/{object}", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.blob)))
	m.Handle("GET /internal/v1/repos/{id}/log", httpx.InternalOnly(s.o.Secret, http.HandlerFunc(s.log)))
	m.Handle("/git/", s.gitHandler())
	return m
}

func (s *Server) Close() error { return os.RemoveAll(s.hooksDir) }

// Ready reports whether the repo root is still a directory.
func (s *Server) Ready(context.Context) error { return checkDir(s.o.RepoRoot) }

func (s *Server) repoPath(id uuid.UUID) string {
	return filepath.Join(s.o.RepoRoot, id.String()+".git")
}

// gitConfigEnv is the hermetic git configuration every git process of the server runs with.
func (s *Server) gitConfigEnv() []string {
	kv := [][2]string{
		{"core.hooksPath", s.hooksDir},
		{"receive.maxInputSize", strconv.FormatInt(s.o.MaxPushBytes, 10)},
		{"receive.fsckObjects", "true"},
	}
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(kv)), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	for i, p := range kv {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, p[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, p[1]))
	}
	return env
}
