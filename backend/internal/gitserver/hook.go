package gitserver

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

const (
	msgUnreachable = "katalog: push rejected: could not reach the server, try again"
	msgNotNotified = "katalog: warning: the server was not notified of this push"
)

// RunHook runs the pre-receive or post-receive hook and returns the process exit code. Context
// comes from the KATALOG_* variables the git binary put into the CGI environment. client may be nil.
func RunHook(name string, stdin io.Reader, stderr io.Writer, getenv func(string) string, client *http.Client) int {
	if name != "pre-receive" && name != "post-receive" {
		fmt.Fprintf(stderr, "katalog: unknown hook %q\n", name)
		return 1
	}
	fail := func() int {
		if name == "pre-receive" {
			fmt.Fprintln(stderr, msgUnreachable)
			return 1
		}
		fmt.Fprintln(stderr, msgNotNotified)
		return 0
	}
	body := pushBody{RepositoryID: getenv("KATALOG_REPO_ID"), UserID: getenv("KATALOG_USER_ID")}
	base, secret := getenv("KATALOG_API_INTERNAL_URL"), getenv("KATALOG_INTERNAL_SECRET")
	if body.RepositoryID == "" || body.UserID == "" || base == "" || secret == "" {
		return fail()
	}
	if q := getenv("GIT_QUARANTINE_PATH"); name == "pre-receive" && q != "" {
		body.Quarantine = filepath.Base(q)
	}
	body.Updates = []update{}
	sc := bufio.NewScanner(stdin)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		if len(f) != 3 {
			return fail()
		}
		body.Updates = append(body.Updates, update{Ref: f[2], Old: f[0], New: f[1]})
	}
	if sc.Err() != nil {
		return fail()
	}
	if client == nil {
		timeout := 10 * time.Second
		if name == "pre-receive" {
			// ponytail: the api validates the pushed tags (tree and blob reads) before answering.
			timeout = 60 * time.Second
		}
		client = &http.Client{Timeout: timeout}
	}
	c := apiClient{base, secret, client}
	ctx := context.Background()

	if name == "post-receive" {
		if err := c.postReceive(ctx, body); err != nil {
			return fail()
		}
		return 0
	}
	rej, err := c.preReceive(ctx, body)
	if err != nil {
		return fail()
	}
	for _, r := range rej {
		if r.Ref == "" {
			fmt.Fprintf(stderr, "katalog: %s\n", r.Reason)
		} else {
			fmt.Fprintf(stderr, "katalog: %s: %s\n", r.Ref, r.Reason)
		}
	}
	if len(rej) > 0 {
		return 1
	}
	return 0
}
