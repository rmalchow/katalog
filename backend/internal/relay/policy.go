package relay

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// DefaultEgress is the allowlist without KATALOG_RELAY_EGRESS (design.md Decision 6): Claude
// Code's API and OAuth token exchange, the Go module proxy and checksum database (and the
// toolchain downloads on storage.googleapis.com), Alpine's package mirror, and the package
// registries katas install dependencies from: PyPI (index and files), Maven Central, npm,
// crates.io (API, sparse index, crate files).
var DefaultEgress = []string{
	"api.anthropic.com", "console.anthropic.com", "platform.claude.com", "claude.ai", "*.claude.ai", "claude.com",
	"proxy.golang.org", "sum.golang.org", "storage.googleapis.com", "dl-cdn.alpinelinux.org",
	"pypi.org", "files.pythonhosted.org", "repo.maven.apache.org", "repo1.maven.org", "registry.npmjs.org",
	"crates.io", "index.crates.io", "static.crates.io",
}

// egressPort is the only port a guest may reach outside katalog.internal.
const egressPort = 443

// Policy decides and dials egress streams: an allowlisted name, port 443, and only public
// addresses, dialled exactly as checked.
type Policy struct {
	exact    map[string]bool
	suffixes []string // ".claude.ai" for "*.claude.ai"
	// Resolve and Dial are net.DefaultResolver.LookupNetIP and a net.Dialer unless a test sets them.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	Dial    func(ctx context.Context, network, addr string) (net.Conn, error)
}

// NewPolicy builds a policy from allowlist entries (host names or "*."-prefixed suffixes, as
// config.LoadRelay validated them); nil or empty means DefaultEgress.
func NewPolicy(entries []string) *Policy {
	if len(entries) == 0 {
		entries = DefaultEgress
	}
	p := &Policy{exact: map[string]bool{}}
	for _, e := range entries {
		e = normalizeHost(e)
		if strings.HasPrefix(e, "*.") {
			p.suffixes = append(p.suffixes, e[1:])
		} else {
			p.exact[e] = true
		}
	}
	var d net.Dialer
	p.Dial = d.DialContext
	p.Resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	return p
}

func normalizeHost(h string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
}

// Allowed reports whether a normalized host name is on the allowlist. "*.claude.ai" matches one or
// more labels before claude.ai, not claude.ai itself. IP literals never match.
func (p *Policy) Allowed(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if p.exact[host] {
		return true
	}
	for _, s := range p.suffixes {
		if strings.HasSuffix(host, s) && len(host) > len(s) {
			return true
		}
	}
	return false
}

// Connect opens an egress stream, or returns the Wisp close reason it is refused with: 0x48 by
// policy, 0x42 unreachable, 0x43 timed out, 0x44 refused. ctx carries the connect timeout.
func (p *Policy) Connect(ctx context.Context, host string, port uint16) (net.Conn, byte) {
	if port != egressPort || !p.Allowed(host) {
		return nil, reasonBlocked
	}
	addrs, err := p.Resolve(ctx, host)
	if err != nil || len(addrs) == 0 {
		if ctx.Err() != nil {
			return nil, reasonTimeout
		}
		return nil, reasonUnreachable
	}
	for i, a := range addrs {
		a = a.Unmap()
		addrs[i] = a
		if !PublicAddr(a) {
			return nil, reasonBlocked
		}
	}
	// IPv4 first: containers often have no IPv6 route.
	slices.SortStableFunc(addrs, func(a, b netip.Addr) int {
		switch {
		case a.Is4() == b.Is4():
			return 0
		case a.Is4():
			return -1
		}
		return 1
	})
	reason := reasonUnreachable
	for _, a := range addrs {
		c, err := p.Dial(ctx, "tcp", net.JoinHostPort(a.String(), strconv.Itoa(int(port))))
		if err == nil {
			return c, 0
		}
		switch {
		case ctx.Err() != nil:
			return nil, reasonTimeout
		case errors.Is(err, syscall.ECONNREFUSED):
			reason = reasonRefused
		}
	}
	return nil, reason
}

// Prefixes that are never dialled besides what netip classifies (loopback, private, link-local,
// multicast, unspecified): shared address space (CGNAT), benchmarking (unkernel's fake DNS
// range), "this network", IETF protocol assignments, documentation, reserved and broadcast, and
// their IPv6 counterparts (NAT64, discard, documentation, 6to4 and Teredo, which embed IPv4).
var nonPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// PublicAddr reports whether a may be dialled: not loopback, private, link-local, shared,
// benchmarking, multicast, unspecified or otherwise reserved.
func PublicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
