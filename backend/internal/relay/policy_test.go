package relay

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"testing"
	"time"
)

func TestAllowlist(t *testing.T) {
	p := NewPolicy(nil)
	for host, want := range map[string]bool{
		"api.anthropic.com": true, "claude.ai": true, "a.claude.ai": true, "a.b.claude.ai": true,
		"proxy.golang.org": true, "dl-cdn.alpinelinux.org": true, "storage.googleapis.com": true,
		"pypi.org": true, "files.pythonhosted.org": true, "repo.maven.apache.org": true, "repo1.maven.org": true,
		"registry.npmjs.org": true, "evil.pypi.org": false, "npmjs.org": false,
		"crates.io": true, "index.crates.io": true, "static.crates.io": true, "evil.crates.io": false,
		"example.org": false, "evilclaude.ai": false, "api.anthropic.com.evil.org": false, "anthropic.com": false,
		"93.184.215.14": false, "": false,
	} {
		if got := p.Allowed(host); got != want {
			t.Errorf("%q: %v, want %v", host, got, want)
		}
	}
	q := NewPolicy([]string{"*.Example.NET.", "one.example.org"})
	if !q.Allowed("x.example.net") || q.Allowed("example.net") || !q.Allowed("one.example.org") || q.Allowed("api.anthropic.com") {
		t.Fatal("configured list")
	}
}

func TestPublicAddr(t *testing.T) {
	for s, want := range map[string]bool{
		"93.184.215.14": true, "2606:2800:21f:cb07:6820:80da:af6b:8b2c": true, "1.1.1.1": true,
		"127.0.0.1": false, "10.0.0.5": false, "172.16.3.4": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "198.18.0.1": false, "198.19.255.254": false, "224.0.0.1": false, "0.0.0.0": false,
		"255.255.255.255": false, "::1": false, "::": false, "fe80::1": false, "fd00::1": false, "ff02::1": false,
		"::ffff:10.0.0.1": false, "::ffff:93.184.215.14": true, "64:ff9b::a00:1": false, "2002:a00:1::": false,
	} {
		if got := PublicAddr(netip.MustParseAddr(s)); got != want {
			t.Errorf("%s: %v, want %v", s, got, want)
		}
	}
}

func TestPolicyConnect(t *testing.T) {
	p := NewPolicy([]string{"api.anthropic.com", "private.example.com", "mixed.example.com", "refused.example.com", "slow.example.com", "nxdomain.example.com"})
	p.Resolve = func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "private.example.com":
			return []netip.Addr{netip.MustParseAddr("10.0.0.5")}, nil
		case "mixed.example.com":
			return []netip.Addr{netip.MustParseAddr("93.184.215.14"), netip.MustParseAddr("127.0.0.1")}, nil
		case "nxdomain.example.com":
			return nil, errors.New("no such host")
		}
		return []netip.Addr{netip.MustParseAddr("2606:2800::1"), netip.MustParseAddr("93.184.215.14")}, nil
	}
	var dialled []string
	p.Dial = func(ctx context.Context, _, addr string) (net.Conn, error) {
		dialled = append(dialled, addr)
		switch {
		case ctx.Value("refuse") != nil:
			return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
		case ctx.Value("slow") != nil:
			<-ctx.Done()
			return nil, ctx.Err()
		}
		a, b := net.Pipe()
		b.Close()
		return a, nil
	}
	ctx := context.Background()
	for _, tc := range []struct {
		host string
		port uint16
		want byte
	}{
		{"example.org", 443, reasonBlocked},
		{"api.anthropic.com", 80, reasonBlocked},
		{"private.example.com", 443, reasonBlocked},
		{"mixed.example.com", 443, reasonBlocked},
		{"nxdomain.example.com", 443, reasonUnreachable},
	} {
		dialled = nil
		if c, r := p.Connect(ctx, tc.host, tc.port); c != nil || r != tc.want || len(dialled) != 0 {
			t.Errorf("%s:%d: reason %#x, dialled %v", tc.host, tc.port, r, dialled)
		}
	}
	dialled = nil
	c, r := p.Connect(ctx, "api.anthropic.com", 443)
	if c == nil || r != 0 || len(dialled) != 1 || dialled[0] != "93.184.215.14:443" {
		t.Fatalf("allowed: %v %#x %v", c, r, dialled)
	}
	c.Close()
	if _, r := p.Connect(context.WithValue(ctx, "refuse", 1), "api.anthropic.com", 443); r != reasonRefused {
		t.Errorf("refused: %#x", r)
	}
	tctx, cancel := context.WithTimeout(context.WithValue(ctx, "slow", 1), 50*time.Millisecond)
	defer cancel()
	if _, r := p.Connect(tctx, "api.anthropic.com", 443); r != reasonTimeout {
		t.Errorf("timeout: %#x", r)
	}
}
