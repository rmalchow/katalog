package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// wispClient is a minimal Wisp v1 client for the tests, speaking what unkernel's wispBackend
// speaks: it waits for CONTINUE on stream 0, sends CONNECT and then DATA within its credit.
type wispClient struct {
	c       *websocket.Conn
	initial uint32

	mu      sync.Mutex
	streams map[uint32]*wispStream
	next    uint32
	closed  chan struct{}
	err     error
}

// dialWisp opens a tunnel; header carries Origin and Cookie; hc may be nil.
func dialWisp(ctx context.Context, url string, header http.Header, hc *http.Client) (*wispClient, *http.Response, error) {
	c, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header, HTTPClient: hc})
	if err != nil {
		return nil, resp, err
	}
	c.SetReadLimit(1 << 20)
	typ, b, err := c.Read(ctx)
	if err != nil {
		return nil, resp, err
	}
	p, err := decodePacket(b)
	if err != nil || typ != websocket.MessageBinary || p.Type != typeContinue || p.Stream != 0 || len(p.Payload) != 4 {
		return nil, resp, fmt.Errorf("handshake: %v %x", err, b)
	}
	w := &wispClient{c: c, initial: uint32(p.Payload[0]) | uint32(p.Payload[1])<<8 | uint32(p.Payload[2])<<16 | uint32(p.Payload[3])<<24,
		streams: map[uint32]*wispStream{}, next: 1, closed: make(chan struct{})}
	go w.readLoop()
	return w, resp, nil
}

func (w *wispClient) readLoop() {
	defer close(w.closed)
	for {
		_, b, err := w.c.Read(context.Background())
		if err != nil {
			w.mu.Lock()
			w.err = err
			for _, s := range w.streams {
				s.push(item{closed: true, reason: 0})
			}
			w.mu.Unlock()
			return
		}
		p, err := decodePacket(b)
		if err != nil {
			continue
		}
		w.mu.Lock()
		s := w.streams[p.Stream]
		w.mu.Unlock()
		if s == nil {
			continue
		}
		switch p.Type {
		case typeData:
			s.push(item{data: p.Payload})
		case typeContinue:
			s.cmu.Lock()
			s.credit = int64(uint32(p.Payload[0]) | uint32(p.Payload[1])<<8 | uint32(p.Payload[2])<<16 | uint32(p.Payload[3])<<24)
			s.continues++
			s.cond.Broadcast()
			s.cmu.Unlock()
		case typeClose:
			w.mu.Lock()
			delete(w.streams, p.Stream)
			w.mu.Unlock()
			s.push(item{closed: true, reason: p.Payload[0]})
		}
	}
}

func (w *wispClient) close() { _ = w.c.Close(websocket.StatusNormalClosure, "") }

// open sends a CONNECT and returns the stream; the relay answers only when it refuses or closes.
func (w *wispClient) open(typ byte, host string, port uint16) *wispStream {
	w.mu.Lock()
	id := w.next
	w.next++
	s := &wispStream{w: w, id: id, items: make(chan item, 1<<14), credit: int64(w.initial)}
	s.cond = sync.NewCond(&s.cmu)
	w.streams[id] = s
	w.mu.Unlock()
	_ = w.c.Write(context.Background(), websocket.MessageBinary, encodeConnect(id, connectInfo{Type: typ, Port: port, Host: host}))
	return s
}

type item struct {
	data   []byte
	closed bool
	reason byte
}

// wispStream is a client stream as a net.Conn (no deadlines), so http.Transport and git can use it.
type wispStream struct {
	w     *wispClient
	id    uint32
	items chan item
	rest  []byte
	eof   bool
	// reason is the close reason received, once Read returned the end.
	reason byte

	cmu       sync.Mutex
	cond      *sync.Cond
	credit    int64
	continues int
	ignore    bool // send without waiting for credit (to test the relay's bound)
}

func (s *wispStream) push(it item) {
	select {
	case s.items <- it:
	default:
	}
}

func (s *wispStream) Read(b []byte) (int, error) {
	for len(s.rest) == 0 {
		if s.eof {
			return 0, io.EOF
		}
		it := <-s.items
		if it.closed {
			s.eof, s.reason = true, it.reason
			continue
		}
		s.rest = it.data
	}
	n := copy(b, s.rest)
	s.rest = s.rest[n:]
	return n, nil
}

// waitClose reads until the stream ends and returns the close reason.
func (s *wispStream) waitClose(d time.Duration) (byte, error) {
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, s); close(done) }()
	select {
	case <-done:
		return s.reason, nil
	case <-time.After(d):
		return 0, errors.New("stream still open")
	}
}

func (s *wispStream) Write(b []byte) (int, error) {
	n := 0
	for len(b) > 0 {
		chunk := b[:min(len(b), 65536)]
		s.cmu.Lock()
		for !s.ignore && s.credit <= 0 {
			s.cond.Wait()
		}
		s.credit--
		s.cmu.Unlock()
		if err := s.w.c.Write(context.Background(), websocket.MessageBinary, encodePacket(typeData, s.id, chunk)); err != nil {
			return n, err
		}
		n += len(chunk)
		b = b[len(chunk):]
	}
	return n, nil
}

func (s *wispStream) Close() error {
	return s.w.c.Write(context.Background(), websocket.MessageBinary, encodeClose(s.id, reasonVoluntary))
}

func (s *wispStream) LocalAddr() net.Addr              { return bridgeAddr{} }
func (s *wispStream) RemoteAddr() net.Addr             { return bridgeAddr{} }
func (s *wispStream) SetDeadline(time.Time) error      { return nil }
func (s *wispStream) SetReadDeadline(time.Time) error  { return nil }
func (s *wispStream) SetWriteDeadline(time.Time) error { return nil }

// httpClient sends requests through the tunnel, every one on a fresh stream to katalog.internal:80.
func (w *wispClient) httpClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
			host, port, _ := net.SplitHostPort(addr)
			var p uint16
			fmt.Sscan(port, &p)
			return w.open(streamTCP, host, p), nil
		},
		DisableKeepAlives: true,
	}}
}
