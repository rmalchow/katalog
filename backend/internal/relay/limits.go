package relay

import "time"

// Limits bounds what one learner's tunnels may use (design.md Decision 8). DefaultLimits are the
// production values; tests shrink them.
type Limits struct {
	TunnelsPerUser   int           // open tunnels per user; one more is refused 429
	StreamsPerTunnel int           // open streams per tunnel; one more is closed 0x49
	BytesPerSecond   int           // per tunnel and direction (token bucket, burst of one second)
	ConnectTimeout   time.Duration // dialling an egress host; then 0x43
	IdleTimeout      time.Duration // no DATA either way: the WebSocket is closed
	Lifetime         time.Duration // every tunnel is closed after this
	PingInterval     time.Duration // WebSocket pings keep proxies from timing the tunnel out; 0 = none

	// Credit is the stream buffer announced to the client, in packets: CONTINUE(Credit) on stream 0
	// at the handshake, refilled when the client's remaining credit drops below half.
	Credit uint32
	// QueueCap bounds the packets held per stream. The credit keeps a well-behaved client below
	// Credit plus the half in flight during a refill; a client beyond that is closed 0x49.
	QueueCap int

	RenewBefore  time.Duration // a workbench token with less left is renewed before use
	SessionCheck time.Duration // the bridge re-checks the tunnel's session at most this often
}

// DefaultLimits are the values of design.md Decision 8.
func DefaultLimits() Limits {
	return Limits{
		TunnelsPerUser:   2,
		StreamsPerTunnel: 64,
		BytesPerSecond:   4 << 20,
		ConnectTimeout:   10 * time.Second,
		IdleTimeout:      30 * time.Minute,
		Lifetime:         12 * time.Hour,
		PingInterval:     30 * time.Second,
		Credit:           128,
		QueueCap:         256,
		RenewBefore:      5 * time.Minute,
		SessionCheck:     time.Minute,
	}
}
