package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// normalizeInstance applies the URL rules of design.md Decision 5: a missing scheme becomes
// https://, one trailing "/" goes, and the result is an origin only (https, or http for loopback).
func normalizeInstance(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", usageErr("empty instance URL")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	s = strings.TrimSuffix(s, "/")
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", usageErr("invalid instance URL %q", raw)
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", usageErr("instance URL %q must be an origin only (no path, query or fragment)", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		switch u.Hostname() {
		case "localhost", "127.0.0.1", "::1":
		default:
			return "", usageErr("instance URL %q must use https", raw)
		}
	default:
		return "", usageErr("instance URL %q must use https", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// workspaceFile is .katalog/workspace.json.
type workspaceFile struct {
	FormatVersion int    `json:"formatVersion"`
	InstanceURL   string `json:"instanceUrl"`
	Workspace     string `json:"workspace"`
}

// findWorkspace walks up from dir to the filesystem root for .katalog/workspace.json. Not found
// returns "", nil, nil. A broken file is an error naming it: skipping it could route the learner
// to another instance.
func findWorkspace(dir string) (root string, ws *workspaceFile, err error) {
	for d := dir; ; {
		p := filepath.Join(d, ".katalog", "workspace.json")
		b, rerr := os.ReadFile(p)
		switch {
		case rerr == nil:
			var w workspaceFile
			if err := json.Unmarshal(b, &w); err != nil {
				return "", nil, failErr("bad_workspace", "%s: invalid JSON: %v", p, err)
			}
			if w.FormatVersion != 1 {
				return "", nil, failErr("bad_workspace", "%s: unsupported formatVersion %d", p, w.FormatVersion)
			}
			if w.InstanceURL == "" {
				return "", nil, failErr("bad_workspace", "%s: instanceUrl is empty", p)
			}
			return d, &w, nil
		case !errors.Is(rerr, fs.ErrNotExist) && !errors.Is(rerr, fs.ErrPermission) && !isNotDir(rerr):
			return "", nil, failErr("bad_workspace", "%s: %v", p, rerr)
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", nil, nil
		}
		d = parent
	}
}

// isNotDir: ".katalog" exists as a file, so there is no workspace file below it.
func isNotDir(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && strings.Contains(pe.Err.Error(), "not a directory")
}

// instance resolves the instance: --instance, KATALOG_INSTANCE, the nearest workspace file, then
// current (the credentials file's, passed by the caller). The result is normalised.
func (c *ctx) instance(current string) (string, error) {
	if c.instanceFlag != "" {
		return normalizeInstance(c.instanceFlag)
	}
	if v := c.Getenv("KATALOG_INSTANCE"); v != "" {
		return normalizeInstance(v)
	}
	if _, ws, err := findWorkspace(c.Dir); err != nil {
		return "", err
	} else if ws != nil {
		return normalizeInstance(ws.InstanceURL)
	}
	if current != "" {
		return normalizeInstance(current)
	}
	return "", newErr("no_instance", 2, "no Katalog instance known").
		withHint("run katalog login --instance <url>")
}
