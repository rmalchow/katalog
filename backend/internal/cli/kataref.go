package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Kata reference clones (local-layout design.md Decision 7): with a base, start and resume keep
// <base>/<host>/<author>/katas/<kata> as a read-only clone of the attempted kata holding only the
// version tags of the learner's attempts, HEAD detached at one. The attempt is the product; every
// failure here is a warning.

// kataRefDir is where a's kata lives in l.
func kataRefDir(l layout, a attemptItem) string {
	return filepath.Join(l.katas(a.Kata.Owner), a.Kata.Name)
}

// kataCloneURL is the kata's git URL, next to the attempt's (<public URL>/git/<owner>/<name>.git).
func kataCloneURL(instance string, a attemptItem) string {
	prefix := strings.TrimRight(instance, "/") + "/git/"
	if i := strings.LastIndex(a.CloneURL, "/git/"); i >= 0 {
		prefix = a.CloneURL[:i+len("/git/")]
	}
	return prefix + a.Kata.Owner + "/" + a.Kata.Name + ".git"
}

// refHook is the pre-commit and pre-push hook of a reference clone.
func refHook(kata string) string {
	return fmt.Sprintf("#!/bin/sh\necho \"read-only reference of %s; work in your attempt (katalog attempts)\" >&2\nexit 1\n", kata)
}

// ensureKataRef makes sure a's kata is in the layout after its attempt was cloned or updated and
// returns a line saying where ("" when nothing is there). Problems are warnings.
func (c *ctx) ensureKataRef(s *session, l layout, a attemptItem) string {
	dir, ref := kataRefDir(l, a), a.kataRef()
	if a.Kata.Available != nil && !*a.Kata.Available {
		c.warn("kata reference skipped: %s is not available", ref)
		return ""
	}
	origin, url := originOf(s.instance), kataCloneURL(s.instance, a)
	if a.Kata.Owner == a.Learner { // the learner's own kata: their authoring clone
		if exists(dir) {
			return fmt.Sprintf("Kata: %s (your own kata, left as it is).", dir)
		}
		if err := c.cloneOwnKata(s, origin, url, dir); err != nil {
			c.warn("could not clone your kata %s into %s: %s", ref, dir, err)
			return ""
		}
		return fmt.Sprintf("Kata: %s (your own kata, cloned).", dir)
	}
	fresh := !exists(dir)
	if fresh {
		if err := c.initKataRef(origin, url, ref, dir); err != nil {
			os.RemoveAll(dir) // only what initKataRef itself created
			c.warn("kata reference skipped: could not create %s: %s", dir, err)
			return ""
		}
	} else if out, err := c.quietGit(dir, "config", "--get", "katalog.reference"); err != nil || strings.TrimSpace(out) != "true" {
		c.warn("kata reference skipped: %s exists and is not a Katalog kata reference; left as it is", dir)
		return ""
	}
	tag := "refs/tags/" + a.Version
	if _, err := s.fresh(c.Ctx, false); err != nil {
		c.warn("kata reference not updated: %s", err)
		return c.refLine(dir, a, fresh)
	}
	if _, err := c.quietGit(dir, "fetch", "-q", "--no-tags", "origin", "+"+tag+":"+tag); err != nil {
		if fresh {
			os.RemoveAll(dir)
			c.warn("kata reference skipped: could not fetch %s %s", ref, a.Version)
			return ""
		}
		c.warn("kata reference %s: could not fetch %s; left as it is", dir, a.Version)
		return c.refLine(dir, a, false)
	}
	if !fresh && !c.refCheckoutMovable(dir) {
		c.warn("kata reference %s has changes or is not at a version; fetched %s but left its checkout as it is", dir, a.Version)
		return c.refLine(dir, a, false)
	}
	if _, err := c.quietGit(dir, "-c", "advice.detachedHead=false", "checkout", "-q", "--detach", tag); err != nil {
		c.warn("kata reference %s: could not check out %s", dir, a.Version)
	}
	return c.refLine(dir, a, true)
}

func (c *ctx) refLine(dir string, a attemptItem, at bool) string {
	if at {
		return fmt.Sprintf("Kata reference: %s (%s, read-only).", dir, a.Version)
	}
	return fmt.Sprintf("Kata reference: %s (read-only).", dir)
}

// initKataRef creates an empty reference clone: origin without fetch refspecs, the credential
// helper, the katalog.reference mark and the hooks refusing commits and pushes.
func (c *ctx) initKataRef(origin, url, ref, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q", dir},
		{"-C", dir, "remote", "add", "origin", url},
		{"-C", dir, "config", "--unset-all", "remote.origin.fetch"},
		{"-C", dir, "config", "katalog.reference", "true"},
	} {
		if _, err := c.quietGit("", args...); err != nil {
			return err
		}
	}
	if err := c.configureHelperQuiet(dir, origin); err != nil {
		return err
	}
	hooks := filepath.Join(dir, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return err
	}
	for _, h := range []string{"pre-commit", "pre-push"} {
		if err := os.WriteFile(filepath.Join(hooks, h), []byte(refHook(ref)), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (c *ctx) configureHelperQuiet(dir, origin string) error {
	q := *c
	q.Stderr = io.Discard
	return q.configureHelper(dir, origin)
}

// refCheckoutMovable: the working tree is clean and HEAD is detached at a tag.
func (c *ctx) refCheckoutMovable(dir string) bool {
	if out, err := c.quietGit(dir, "status", "--porcelain"); err != nil || strings.TrimSpace(out) != "" {
		return false
	}
	if _, err := c.quietGit(dir, "symbolic-ref", "-q", "HEAD"); err == nil {
		return false // on a branch
	}
	_, err := c.quietGit(dir, "describe", "--tags", "--exact-match", "HEAD")
	return err == nil
}

// cloneOwnKata clones the learner's own kata as an ordinary authoring clone, as kata create does.
func (c *ctx) cloneOwnKata(s *session, origin, url, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if _, err := s.fresh(c.Ctx, false); err != nil {
		return err
	}
	return c.cloneRepo(origin, url, dir)
}

// kataRefHere is the kata's folder in the known layout when it exists, for status ("" otherwise).
func (c *ctx) kataRefHere(s *session, a attemptItem) string {
	l, ok, err := c.knownLayout(s)
	if err != nil || !ok {
		return ""
	}
	if d := kataRefDir(l, a); exists(d) {
		return d
	}
	return ""
}
