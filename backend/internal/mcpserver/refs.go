// Package mcpserver is katalog's remote MCP server: a stateless adapter that turns MCP tool calls into api calls with the caller's token.
package mcpserver

import (
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var (
	kataRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/[a-z0-9]+(-[a-z0-9]+)*$`)
	versionRe = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	commitRe  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// parseKata lowercases s and splits it into owner and name.
func parseKata(s string) (owner, name string, err error) {
	s = strings.ToLower(s)
	if len(s) > 140 || !kataRe.MatchString(s) {
		return "", "", errors.New("kata must be owner/name, like alice/go-worker-pool")
	}
	owner, name, _ = strings.Cut(s, "/")
	return owner, name, nil
}

// parseVersion maps empty to "latest" and accepts "latest" or vMAJOR.MINOR.PATCH.
func parseVersion(s string) (string, error) {
	if s == "" || s == "latest" {
		return "latest", nil
	}
	if !versionRe.MatchString(s) {
		return "", errors.New("version must be latest or like v1.2.3")
	}
	return s, nil
}

// parseID validates a UUID and returns its canonical form.
func parseID(field, s string) (string, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return "", errors.New(field + " must be a UUID")
	}
	return id.String(), nil
}

// parseCommit lowercases s and requires a 40 or 64 digit hex id.
func parseCommit(s string) (string, error) {
	s = strings.ToLower(s)
	if !commitRe.MatchString(s) {
		return "", errors.New("commit must be a 40 or 64 character hex id")
	}
	return s, nil
}
