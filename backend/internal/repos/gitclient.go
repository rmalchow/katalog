package repos

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// treeEntry is one line of `git ls-tree -r -l`: Mode as git prints it ("100644", "120000", …).
type treeEntry struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	Object string `json:"object"`
	Size   int64  `json:"size"`
}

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
