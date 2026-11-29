package repos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// gitClient calls the git binary's internal surface.
type gitClient struct {
	baseURL, secret string
	http            *http.Client
}

func newGitClient(baseURL, secret string) *gitClient {
	return &gitClient{baseURL: baseURL, secret: secret, http: &http.Client{Timeout: 10 * time.Second}}
}

// create asks the git binary to initialise the bare repo for id; it is idempotent there.
func (c *gitClient) create(ctx context.Context, id uuid.UUID) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.baseURL+"/internal/v1/repos/"+id.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("git create %s: status %d", id, resp.StatusCode)
	}
	return nil
}

// remove asks the git binary to delete the bare repo for id; removing a missing one succeeds there.
func (c *gitClient) remove(ctx context.Context, id uuid.UUID) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+repoPath(id, ""), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("git remove %s: status %d", id, resp.StatusCode)
	}
	return nil
}

// maxBlob is what the git binary sends at most: 1 MiB + 1 byte, enough for every consumer to see
// that its own lower limit is exceeded.
const maxBlob = 1<<20 + 1

// get calls a read endpoint. 404 → ErrNotFound, 422 → ErrNotCommit; transport errors and other
// statuses wrap ErrGitUnavailable. The caller closes the body when err is nil.
func (c *gitClient) get(ctx context.Context, path string, q url.Values) (*http.Response, error) {
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGitUnavailable, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusUnprocessableEntity:
		return nil, ErrNotCommit
	}
	return nil, fmt.Errorf("%w: GET %s: status %d", ErrGitUnavailable, path, resp.StatusCode)
}

func repoPath(id uuid.UUID, rest string) string { return "/internal/v1/repos/" + id.String() + rest }

// quarantineQuery: the optional quarantine parameter of the tree and blob endpoints.
func quarantineQuery(q url.Values, quarantine string) url.Values {
	if quarantine != "" {
		q.Set("quarantine", quarantine)
	}
	return q
}

func (c *gitClient) refs(ctx context.Context, id uuid.UUID, prefix string) ([]Ref, error) {
	resp, err := c.get(ctx, repoPath(id, "/refs"), url.Values{"prefix": {prefix}})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Refs []struct{ Ref, Object string } `json:"refs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: refs: %v", ErrGitUnavailable, err)
	}
	out := make([]Ref, len(body.Refs))
	for i, r := range body.Refs {
		out[i] = Ref{Name: r.Ref, Object: r.Object}
	}
	return out, nil
}

// Entry is one line of `git ls-tree -r -l`: Mode as git prints it ("100644", "120000", …), Object
// the blob id (a submodule's commit id), Size in bytes.
type Entry struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	Object string `json:"object"`
	Size   int64  `json:"size"`
}

type treeEntry = Entry

func (c *gitClient) tree(ctx context.Context, id uuid.UUID, rev, quarantine string) (string, []treeEntry, error) {
	resp, err := c.get(ctx, repoPath(id, "/tree"), quarantineQuery(url.Values{"rev": {rev}}, quarantine))
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Commit  string      `json:"commit"`
		Entries []treeEntry `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", nil, fmt.Errorf("%w: tree: %v", ErrGitUnavailable, err)
	}
	return body.Commit, body.Entries, nil
}

func (c *gitClient) blob(ctx context.Context, id uuid.UUID, object, quarantine string) ([]byte, error) {
	resp, err := c.get(ctx, repoPath(id, "/blobs/"+url.PathEscape(object)), quarantineQuery(url.Values{}, quarantine))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBlob))
	if err != nil {
		return nil, fmt.Errorf("%w: blob: %v", ErrGitUnavailable, err)
	}
	return data, nil
}

// fetchTimeout bounds a fork's fetch, which copies a commit and its history between repositories.
const fetchTimeout = 60 * time.Second

// postRaw sends body as JSON to a write endpoint with its own timeout and returns the status and
// the (capped) response body. Transport errors and 5xx wrap ErrGitUnavailable.
func (c *gitClient) postRaw(ctx context.Context, path string, timeout time.Duration, body any) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	req.Header.Set("Content-Type", "application/json")
	// ponytail: a copy of the shared client without its 10 s Timeout; the context carries this call's.
	client := *c.http
	client.Timeout = 0
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: POST %s: %v", ErrGitUnavailable, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return 0, nil, fmt.Errorf("%w: POST %s: status %d", ErrGitUnavailable, path, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: POST %s: %v", ErrGitUnavailable, path, err)
	}
	return resp.StatusCode, raw, nil
}

// errorEnvelope decodes {"error":{"code","message"}}; success bodies decode to zero values.
func errorEnvelope(raw []byte) (code, message string) {
	var env struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	_ = json.Unmarshal(raw, &env)
	return env.Error.Code, env.Error.Message
}

// post is postRaw reduced to the error envelope's code.
func (c *gitClient) post(ctx context.Context, path string, timeout time.Duration, body any) (int, string, error) {
	status, raw, err := c.postRaw(ctx, path, timeout, body)
	if err != nil {
		return 0, "", err
	}
	code, _ := errorEnvelope(raw)
	return status, code, nil
}

// commitTimeout bounds a commit: the git binary's own deadline is 60 s, plus transport.
const commitTimeout = 70 * time.Second

// commit has the git binary write files and deletions onto ref as one commit.
func (c *gitClient) commit(ctx context.Context, id uuid.UUID, body commitRequest) (CommitResult, error) {
	status, raw, err := c.postRaw(ctx, repoPath(id, "/commits"), commitTimeout, body)
	if err != nil {
		return CommitResult{}, err
	}
	switch status {
	case http.StatusOK, http.StatusCreated:
		var out CommitResult
		if err := json.Unmarshal(raw, &out); err != nil {
			return CommitResult{}, fmt.Errorf("%w: commit: %v", ErrGitUnavailable, err)
		}
		return out, nil
	case http.StatusConflict:
		return CommitResult{}, ErrRefMoved
	}
	code, msg := errorEnvelope(raw)
	return CommitResult{}, fmt.Errorf("git commit in %s: status %d %s: %s", id, status, code, msg)
}

// fetch has the git binary copy object (and its history) from source into id and point ref at it.
// Anything but 200/201 that is not ErrGitUnavailable is a plain error: the caller passes a stored
// commit, so 404/409/422 mean a bug or a corrupted repository.
func (c *gitClient) fetch(ctx context.Context, id, source uuid.UUID, object, ref string) error {
	status, code, err := c.post(ctx, repoPath(id, "/fetch"), fetchTimeout,
		map[string]string{"source": source.String(), "object": object, "ref": ref})
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return fmt.Errorf("git fetch %s into %s: status %d %s", object, id, status, code)
	}
	return nil
}

// createRef has the git binary create ref at object, optionally only if object is reachable from
// reachableFrom. created is false when ref already pointed at object.
func (c *gitClient) createRef(ctx context.Context, id uuid.UUID, ref, object, reachableFrom string) (bool, error) {
	body := map[string]string{"ref": ref, "object": object}
	if reachableFrom != "" {
		body["reachableFrom"] = reachableFrom
	}
	status, code, err := c.post(ctx, repoPath(id, "/refs"), 10*time.Second, body)
	if err != nil {
		return false, err
	}
	switch {
	case status == http.StatusCreated:
		return true, nil
	case status == http.StatusOK:
		return false, nil
	case status == http.StatusConflict:
		return false, ErrRefExists
	case status == http.StatusUnprocessableEntity && code == "not_a_commit":
		return false, ErrNotCommit
	case status == http.StatusUnprocessableEntity && code == "not_reachable":
		return false, ErrNotReachable
	}
	return false, fmt.Errorf("git create-ref %s in %s: status %d %s", ref, id, status, code)
}

// Commit is one commit of a Log: short id, author time (UTC), subject and the changed paths (at
// most 20; More counts the rest).
type Commit struct {
	Short   string    `json:"short"`
	Time    time.Time `json:"time"`
	Subject string    `json:"subject"`
	Paths   []string  `json:"paths"`
	More    int       `json:"more"`
}

func (c *gitClient) log(ctx context.Context, id uuid.UUID, from, to string, max int) ([]Commit, int, error) {
	resp, err := c.get(ctx, repoPath(id, "/log"), url.Values{"from": {from}, "to": {to}, "max": {strconv.Itoa(max)}})
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	var body struct {
		Commits []Commit `json:"commits"`
		Total   int      `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, 0, fmt.Errorf("%w: log: %v", ErrGitUnavailable, err)
	}
	return body.Commits, body.Total, nil
}
