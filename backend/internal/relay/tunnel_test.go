package relay

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAdmission(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")

	// Signed in: the relay sends CONTINUE(128) on stream 0 (dialWisp checks it).
	c, id := h.open(sess)
	if c.initial != 128 {
		t.Fatalf("initial buffer %d", c.initial)
	}
	h.api.mu.Lock()
	host := h.api.hosts[0]
	h.api.mu.Unlock()
	if host != "www.katalog.test" {
		t.Fatalf("token request Host %q", host)
	}
	for name, tc := range map[string]struct {
		url    string
		header http.Header
		want   int
	}{
		"anonymous":      {h.url + uuid.NewString(), hdr(testOrigin, ""), 401},
		"unknown cookie": {h.url + uuid.NewString(), hdr(testOrigin, "nope"), 401},
		"foreign page":   {h.url + uuid.NewString(), hdr("https://evil.example", sess), 403},
		"no origin":      {h.url + uuid.NewString(), hdr("", sess), 403},
		"no tunnel id":   {h.url, hdr(testOrigin, sess), 400},
		"bad tunnel id":  {h.url + "nope", hdr(testOrigin, sess), 400},
		"tunnel in use":  {h.url + id.String(), hdr(testOrigin, sess), 400},
	} {
		if got := h.status(tc.url, tc.header); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
	// The extra origin (www.katalog.localhost) may open the second tunnel; a third is refused.
	if got := h.status(h.url+uuid.NewString(), hdr("https://www.katalog.localhost", sess)); got != 101 {
		t.Fatalf("extra origin: %d", got)
	}
	_, _ = h.open(sess) // the 101 above closed again; this is the second open tunnel
	if got := h.status(h.url+uuid.NewString(), hdr(testOrigin, sess)); got != 429 {
		t.Fatalf("third tunnel: %d", got)
	}
	// Another user is not affected.
	_, alice := h.api.user("alice")
	h.open(alice)

	h.api.mu.Lock()
	h.api.down = true
	h.api.mu.Unlock()
	if got := h.status(h.url+uuid.NewString(), hdr(testOrigin, alice)); got != 503 {
		t.Fatalf("api down: %d", got)
	}
}

func TestEgress(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)

	s := c.open(streamTCP, "API.anthropic.com", 443)
	msg := bytes.Repeat([]byte("hello relay "), 10000)
	go func() { _, _ = s.Write(msg) }()
	got := make([]byte, len(msg))
	if _, err := io.ReadFull(s, got); err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("echo: %v", err)
	}
	if a := <-h.dials; a != "93.184.215.14:443" {
		t.Fatalf("dialled %s, want the checked IPv4 address", a)
	}
	_ = s.Close()

	for name, tc := range map[string]struct {
		host string
		port uint16
		typ  byte
		want byte
	}{
		"host not listed": {"example.org", 443, streamTCP, reasonBlocked},
		"private address": {"private.example.com", 443, streamTCP, reasonBlocked},
		"other port":      {"api.anthropic.com", 80, streamTCP, reasonBlocked},
		"udp":             {"api.anthropic.com", 443, streamUDP, reasonInvalid},
		"internal ssh":    {"katalog.internal", 22, streamTCP, reasonRefused},
	} {
		r, err := c.open(tc.typ, tc.host, tc.port).waitClose(5 * time.Second)
		if err != nil || r != tc.want {
			t.Errorf("%s: reason %#x (%v), want %#x", name, r, err, tc.want)
		}
	}
	select {
	case a := <-h.dials:
		t.Fatalf("a refused stream dialled %s", a)
	default:
	}
}

func TestConnectTimeout(t *testing.T) {
	t.Parallel()
	lim := testLimits()
	lim.ConnectTimeout = 100 * time.Millisecond
	h := newHarness(t, lim)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	if r, err := c.open(streamTCP, "slow.example.net", 443).waitClose(5 * time.Second); err != nil || r != reasonTimeout {
		t.Fatalf("reason %#x %v", r, err)
	}
}

func TestStreamLimit(t *testing.T) {
	t.Parallel()
	lim := testLimits()
	lim.StreamsPerTunnel = 3
	h := newHarness(t, lim)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	var open []*wispStream
	for range 3 {
		s := c.open(streamTCP, "api.anthropic.com", 443)
		if _, err := s.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 1)
		if _, err := io.ReadFull(s, b); err != nil {
			t.Fatal(err)
		}
		open = append(open, s)
	}
	if r, err := c.open(streamTCP, "api.anthropic.com", 443).waitClose(5 * time.Second); err != nil || r != reasonThrottled {
		t.Fatalf("fourth stream: %#x %v", r, err)
	}
	// The others continue.
	if _, err := open[0].Write([]byte("y")); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := io.ReadFull(open[0], b); err != nil || b[0] != 'y' {
		t.Fatal(err)
	}
	// A closed stream frees its slot.
	_ = open[1].Close()
	eventually(t, "a free slot", func() bool {
		s := c.open(streamTCP, "api.anthropic.com", 443)
		if _, err := s.Write([]byte("z")); err != nil {
			return false
		}
		_, err := io.ReadFull(s, b)
		return err == nil
	})
}

// The relay refills credit so a client sending far more than one buffer of packets keeps going.
func TestCreditRefill(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	s := c.open(streamTCP, "api.anthropic.com", 443)
	const packets = 1000
	go func() {
		for i := range packets {
			_, _ = s.Write([]byte{byte(i)})
		}
	}()
	got := make([]byte, packets)
	if _, err := io.ReadFull(s, got); err != nil {
		t.Fatalf("%v reason %#x", err, s.reason)
	}
	for i := range got {
		if got[i] != byte(i) {
			t.Fatalf("byte %d is %d", i, got[i])
		}
	}
	s.cmu.Lock()
	defer s.cmu.Unlock()
	if s.continues < packets/128 {
		t.Fatalf("%d CONTINUE packets for %d packets", s.continues, packets)
	}
}

// A client ignoring its credit while the stream is still dialling overflows the stream's queue:
// that stream is closed 0x49, the tunnel stays.
func TestCreditOverrun(t *testing.T) {
	t.Parallel()
	lim := testLimits()
	lim.ConnectTimeout = 3 * time.Second
	h := newHarness(t, lim)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	s := c.open(streamTCP, "slow.example.net", 443)
	s.ignore = true
	for range lim.QueueCap + 1 {
		_, _ = s.Write([]byte("x"))
	}
	if r, err := s.waitClose(2 * time.Second); err != nil || r != reasonThrottled {
		t.Fatalf("reason %#x %v", r, err)
	}
	ok := c.open(streamTCP, "api.anthropic.com", 443)
	_, _ = ok.Write([]byte("k"))
	if _, err := io.ReadFull(ok, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
}

func TestThroughputLimit(t *testing.T) {
	t.Parallel()
	lim := testLimits()
	lim.BytesPerSecond = 64 << 10
	h := newHarness(t, lim)
	_, sess := h.api.user("bob")
	c, _ := h.open(sess)
	s := c.open(streamTCP, "api.anthropic.com", 443)
	msg := make([]byte, 192<<10) // three seconds' worth; the burst covers the first
	start := time.Now()
	go func() { _, _ = s.Write(msg) }()
	if _, err := io.ReadFull(s, make([]byte, len(msg))); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 1800*time.Millisecond {
		t.Fatalf("192 KiB at 64 KiB/s took %v", d)
	}
}

func TestIdleAndLifetime(t *testing.T) {
	t.Parallel()
	for name, mod := range map[string]func(*Limits){
		"idle":     func(l *Limits) { l.IdleTimeout = 200 * time.Millisecond },
		"lifetime": func(l *Limits) { l.Lifetime = 300 * time.Millisecond },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lim := testLimits()
			mod(lim)
			h := newHarness(t, lim)
			_, sess := h.api.user("bob")
			c, id := h.open(sess)
			tok := h.tunnelToken(id)
			s := c.open(streamTCP, "api.anthropic.com", 443)
			if name == "lifetime" { // traffic does not keep it alive past its lifetime
				go func() {
					for range 100 {
						_, _ = s.Write([]byte("x"))
						time.Sleep(10 * time.Millisecond)
					}
				}()
			}
			select {
			case <-c.closed:
			case <-time.After(5 * time.Second):
				t.Fatal("tunnel still open")
			}
			eventually(t, "the token revoked", func() bool { return !h.api.live(tok) })
			eventually(t, "the tunnel released", func() bool { return !h.relay.inUse(id) })
		})
	}
}

func TestTokenRevokedOnClose(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, id := h.open(sess)
	tok := h.tunnelToken(id)
	if !h.api.live(tok) {
		t.Fatal("no live token")
	}
	c.close()
	eventually(t, "the token revoked", func() bool { return !h.api.live(tok) })
	eventually(t, "the slot freed", func() bool { return !h.relay.inUse(id) })
}

func TestShutdownClosesTunnels(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	_, sess := h.api.user("bob")
	c, id := h.open(sess)
	tok := h.tunnelToken(id)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h.relay.Shutdown(ctx)
	select {
	case <-c.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel still open")
	}
	if h.api.live(tok) {
		t.Fatal("token not revoked by shutdown")
	}
	if got := h.status(h.url+uuid.NewString(), hdr(testOrigin, sess)); got != 503 {
		t.Fatalf("after shutdown: %d", got)
	}
}
