package gitserver

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/cgi"
	"regexp"
	"strings"
)

var segmentRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// route is a parsed smart HTTP request: /git/<owner>/<name>[.git]/<rest>.
type route struct {
	owner, name, rest string
	dotGit, write     bool // dotGit: the name carried the .git suffix
}

// parseRoute accepts exactly the four smart HTTP requests; anything else is not matched.
func parseRoute(method, path, service string) (route, bool) {
	p := strings.Split(strings.TrimPrefix(path, "/git/"), "/")
	if !strings.HasPrefix(path, "/git/") || len(p) < 3 || len(p) > 4 {
		return route{}, false
	}
	rt := route{owner: p[0], name: strings.TrimSuffix(p[1], ".git"), rest: strings.Join(p[2:], "/"), dotGit: strings.HasSuffix(p[1], ".git")}
	if len(rt.owner) < 2 || len(rt.owner) > 39 || !segmentRE.MatchString(rt.owner) ||
		len(rt.name) > 100 || !segmentRE.MatchString(rt.name) {
		return route{}, false
	}
	switch {
	case method == http.MethodGet && rt.rest == "info/refs" && service == "git-upload-pack":
	case method == http.MethodGet && rt.rest == "info/refs" && service == "git-receive-pack":
		rt.write = true
	case method == http.MethodPost && rt.rest == "git-upload-pack":
	case method == http.MethodPost && rt.rest == "git-receive-pack":
		rt.write = true
	default:
		return route{}, false
	}
	return rt, true
}

const msgAuthRequired = "authentication required: use a Katalog access token as the password"

func (s *Server) gitHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, ok := parseRoute(r.Method, r.URL.Path, r.URL.Query().Get("service"))
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		op := map[bool]string{false: "read", true: "write"}[rt.write]
		handle := ""
		answer := func(status int, msg, outcome string) {
			// Never log the Authorization header or the token.
			slog.Info("git request", "op", op, "owner", rt.owner, "name", rt.name, "user", handle, "outcome", outcome)
			if status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Basic realm="Katalog"`)
			}
			if status != http.StatusOK {
				http.Error(w, msg, status)
			}
		}
		_, token, ok := r.BasicAuth()
		if !ok || token == "" {
			answer(http.StatusUnauthorized, msgAuthRequired, "no credentials")
			return
		}
		ctx := r.Context()
		userID, h, scopes, err := s.api().tokenInfo(ctx, token)
		switch {
		case errors.Is(err, errUnauthenticated):
			answer(http.StatusUnauthorized, "authentication failed: invalid or expired access token", "bad token")
			return
		case err != nil:
			slog.Error("git token info", "err", err)
			answer(http.StatusServiceUnavailable, "service unavailable, try again", "api unavailable")
			return
		}
		handle = h
		if !hasScope(scopes, rt.write) {
			answer(http.StatusForbidden, "access token lacks the git:"+op+" scope", "missing scope")
			return
		}
		repoID, canWrite, err := s.api().access(ctx, userID, rt.owner, rt.name)
		var rd *redirectError
		outcome := "ok"
		if errors.As(err, &rd) && r.Method == http.MethodPost {
			// git applies a redirect only to a request's first attempt: when info/refs went out
			// anonymously (401), was retried with credentials and then got our 302, git (2.56) sends
			// the POST to the old name anyway. Serve it as for the current name, with the access
			// (read, or write for receive-pack) checked again on that name.
			repoID, canWrite, err = s.api().access(ctx, userID, rd.owner, rd.name)
			rd, outcome = nil, "redirect-served"
		}
		switch {
		case errors.As(err, &rd) && r.Method == http.MethodGet:
			// git follows the 302 of info/refs on a first attempt and sends the POST to the new base
			// URL, printing "warning: redirecting to …".
			loc := "/git/" + rd.owner + "/" + rd.name
			if rt.dotGit {
				loc += ".git"
			}
			w.Header().Set("Location", loc+"/"+rt.rest+"?"+r.URL.RawQuery)
			answer(http.StatusFound, "repository renamed", "redirect")
			return
		case errors.Is(err, errNotFound), rd != nil:
			answer(http.StatusNotFound, "repository not found", "not found")
			return
		case err != nil:
			slog.Error("git access", "err", err)
			answer(http.StatusServiceUnavailable, "service unavailable, try again", "api unavailable")
			return
		case rt.write && !canWrite:
			answer(http.StatusForbidden, "you may not push to this repository", "no write permission")
			return
		}
		answer(http.StatusOK, "", outcome)

		r2 := r.Clone(ctx)
		r2.URL.Path, r2.URL.RawPath = "/"+repoID.String()+".git/"+rt.rest, ""
		// net/http/cgi refuses chunked bodies (git sends them above http.postBuffer). Without
		// Transfer-Encoding and with ContentLength -1 it sets no CONTENT_LENGTH and streams the body,
		// which http-backend then reads to EOF.
		r2.TransferEncoding = nil
		h2 := &cgi.Handler{
			Path: s.git,
			Args: []string{"http-backend"},
			Env: append([]string{
				"GIT_PROJECT_ROOT=" + s.o.RepoRoot,
				"GIT_HTTP_EXPORT_ALL=1",
				"REMOTE_USER=" + handle,
				"KATALOG_REPO_ID=" + repoID.String(),
				"KATALOG_USER_ID=" + userID.String(),
				"KATALOG_API_INTERNAL_URL=" + s.o.APIURL,
				"KATALOG_INTERNAL_SECRET=" + s.o.Secret,
			}, s.gitConfigEnv()...),
			Stderr: stderrLog{},
		}
		h2.ServeHTTP(w, r2)
	})
}

// stderrLog sends git http-backend's stderr to the logger.
type stderrLog struct{}

func (stderrLog) Write(p []byte) (int, error) {
	if msg := strings.TrimSpace(string(p)); msg != "" {
		slog.Warn("git http-backend", "stderr", msg)
	}
	return len(p), nil
}
