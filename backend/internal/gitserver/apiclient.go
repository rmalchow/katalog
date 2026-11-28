package gitserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/google/uuid"
)

var (
	errUnauthenticated = errors.New("gitserver: token rejected")
	errNotFound        = errors.New("gitserver: repository not found")
	errUnavailable     = errors.New("gitserver: api unavailable")
)

// update is one ref change of a push; an all-zero old or new means created or deleted.
type update struct {
	Ref string `json:"ref"`
	Old string `json:"old"`
	New string `json:"new"`
}

// pushBody is the body of both hook endpoints.
type pushBody struct {
	RepositoryID string   `json:"repositoryId"`
	UserID       string   `json:"userId"`
	Updates      []update `json:"updates"`
	Quarantine   string   `json:"quarantine,omitempty"` // pre-receive only: name of the quarantine directory under objects/
}

// redirectError: the access answer for an old name of a renamed repository the user may read.
type redirectError struct{ owner, name string }

func (e *redirectError) Error() string { return "gitserver: renamed to " + e.owner + "/" + e.name }

type rejection struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

// apiClient talks to the api; secret is only used for /internal/ calls.
type apiClient struct {
	base, secret string
	http         *http.Client
}

func (s *Server) api() apiClient { return apiClient{s.o.APIURL, s.o.Secret, s.http} }

// do sends the request and returns status and (bounded) body; transport errors are errUnavailable.
func (c apiClient) do(ctx context.Context, method, path, bearer string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", errUnavailable, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", errUnavailable, err)
	}
	return resp.StatusCode, b, nil
}

func (c apiClient) tokenInfo(ctx context.Context, token string) (userID uuid.UUID, handle string, scopes []string, err error) {
	status, b, err := c.do(ctx, http.MethodGet, "/api/v1/auth/token", token, nil)
	if err != nil {
		return uuid.Nil, "", nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return uuid.Nil, "", nil, errUnauthenticated
	default:
		return uuid.Nil, "", nil, fmt.Errorf("%w: token info status %d", errUnavailable, status)
	}
	var r struct {
		User struct {
			ID     uuid.UUID `json:"id"`
			Handle string    `json:"handle"`
		} `json:"user"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.User.ID == uuid.Nil {
		return uuid.Nil, "", nil, fmt.Errorf("%w: bad token info", errUnavailable)
	}
	return r.User.ID, r.User.Handle, r.Scopes, nil
}

// access: errNotFound, errUnavailable, or a *redirectError for an old name.
func (c apiClient) access(ctx context.Context, userID uuid.UUID, owner, name string) (repoID uuid.UUID, canWrite bool, err error) {
	status, b, err := c.do(ctx, http.MethodPost, "/internal/v1/git/access", c.secret,
		map[string]string{"userId": userID.String(), "owner": owner, "name": name})
	if err != nil {
		return uuid.Nil, false, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return uuid.Nil, false, errNotFound
	default:
		return uuid.Nil, false, fmt.Errorf("%w: access status %d", errUnavailable, status)
	}
	var r struct {
		RepositoryID uuid.UUID                     `json:"repositoryId"`
		CanWrite     bool                          `json:"canWrite"`
		Redirect     *struct{ Owner, Name string } `json:"redirect"`
	}
	err = json.Unmarshal(b, &r)
	if err == nil && r.Redirect != nil && segmentRE.MatchString(r.Redirect.Owner) && segmentRE.MatchString(r.Redirect.Name) {
		return uuid.Nil, false, &redirectError{r.Redirect.Owner, r.Redirect.Name}
	}
	if err != nil || r.RepositoryID == uuid.Nil {
		return uuid.Nil, false, fmt.Errorf("%w: bad access response", errUnavailable)
	}
	return r.RepositoryID, r.CanWrite, nil
}

func (c apiClient) preReceive(ctx context.Context, body pushBody) ([]rejection, error) {
	status, b, err := c.do(ctx, http.MethodPost, "/internal/v1/git/pre-receive", c.secret, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w: pre-receive status %d", errUnavailable, status)
	}
	var r struct {
		Rejections []rejection `json:"rejections"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%w: bad pre-receive response", errUnavailable)
	}
	return r.Rejections, nil
}

func (c apiClient) postReceive(ctx context.Context, body pushBody) error {
	status, _, err := c.do(ctx, http.MethodPost, "/internal/v1/git/post-receive", c.secret, body)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return fmt.Errorf("%w: post-receive status %d", errUnavailable, status)
	}
	return nil
}

// hasScope: git:write implies git:read.
func hasScope(scopes []string, write bool) bool {
	return slices.Contains(scopes, "git:write") || (!write && slices.Contains(scopes, "git:read"))
}
