package repos

import (
	"context"
	"fmt"
	"io"
	"net/http"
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
