package cli

import (
	"net/url"
	"strings"
)

// Bridged mode (workbench-bridged-cli design.md Decisions 1–3): inside the browser workbench the
// CLI reaches Katalog only through the relay's auth bridge, which adds the learner's token. The
// instance stays the public URL (layout, workspace.json, links); only the transport changes.

// bridgedMsg is the message of a refused credentials command in bridged mode.
const bridgedMsg = "this machine is signed in to %s through your browser (bridged); there is nothing to %s"

// bridgeEnv reads and validates KATALOG_BRIDGE: "" when unset, else an absolute http(s) URL
// without a trailing slash, query or fragment.
func bridgeEnv(getenv func(string) string) (string, error) {
	raw := strings.TrimSpace(getenv("KATALOG_BRIDGE"))
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", usageErr("KATALOG_BRIDGE=%q must be an absolute http(s) URL such as http://katalog.internal", raw)
	}
	return strings.TrimRight(u.Scheme+"://"+strings.ToLower(u.Host)+u.Path, "/"), nil
}

// isBridged reports whether this invocation runs in bridged mode.
func (c *ctx) isBridged() bool { return c.bridge != "" }

// apiBase is where api requests for inst go: the bridge in bridged mode, else inst itself.
func (c *ctx) apiBase(inst string) string {
	if c.isBridged() {
		return c.bridge
	}
	return inst
}

// refuseBridged fails a credentials command (login, logout, setup-git, update) in bridged mode
// with code bridged, before it has any effect. what completes "there is nothing to …".
func (c *ctx) refuseBridged(what string) error {
	if !c.isBridged() {
		return nil
	}
	inst := c.knownInstance()
	return failErr("bridged", bridgedMsg, inst, what)
}

// rewriteKey and rewriteValue are the git insteadOf entry sending the instance's /git/ URLs to
// the bridge: url.<bridge>/git/.insteadOf = <origin>/git/.
func (c *ctx) rewriteKey() string       { return "url." + c.bridge + "/git/.insteadOf" }
func rewriteValue(origin string) string { return origin + "/git/" }

// rewriteArgs are the -c pair putting the rewrite in front of a git command; none outside
// bridged mode or before the instance is known.
func (c *ctx) rewriteArgs() []string {
	if !c.isBridged() || c.bridgeOrigin == "" {
		return nil
	}
	return []string{"-c", c.rewriteKey() + "=" + rewriteValue(c.bridgeOrigin)}
}
