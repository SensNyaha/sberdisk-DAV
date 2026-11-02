package chunkmerge

import (
	"errors"
	"net"
	"sync/atomic"
)

// ErrTorrentWireReadLimit denotes exhaustion of a configured userspace
// socket RX budget. It is distinct from a corrupt peer response.
var ErrTorrentWireReadLimit = errors.New("torrent peer socket read budget exhausted")

// ErrTorrentWireWriteLimit denotes exhaustion of the userspace socket
// TX allowance. The rejected Write does not transmit a partial frame.
var ErrTorrentWireWriteLimit = errors.New("torrent peer socket write budget exhausted")

// MaxTorrentWireReadLimit is the largest allowed explicit RX budget.
// A zero limit preserves legacy unbounded Go API behavior; the CLI
// always supplies a positive bound.
const MaxTorrentWireReadLimit int64 = 16 << 20

// MaxTorrentWireWriteLimit is the largest permitted explicit TX allowance.
const MaxTorrentWireWriteLimit int64 = 16 << 20

// torrentTrafficConn counts actual net.Conn Read/Write bytes and
// optionally clamps every incoming Read to remaining RX allowance.
// It does not count IP headers or TCP retransmissions.
type torrentTrafficConn struct {
	net.Conn
	maxRead  int64
	maxWrite int64
	rx       atomic.Int64
	tx       atomic.Int64
}

func (c *torrentTrafficConn) Read(b []byte) (int, error) {
	if c.maxRead > 0 {
		remaining := c.maxRead - c.rx.Load()
		if remaining <= 0 {
			return 0, ErrTorrentWireReadLimit
		}
		if int64(len(b)) > remaining {
			b = b[:int(remaining)]
		}
	}
	n, err := c.Conn.Read(b)
	if n > 0 {
		c.rx.Add(int64(n))
	}
	return n, err
}
func (c *torrentTrafficConn) Write(b []byte) (int, error) {
	// Reject the complete Write atomically if it cannot fit. The peer
	// protocol must not receive a truncated handshake/request frame.
	if c.maxWrite > 0 && int64(len(b)) > c.maxWrite-c.tx.Load() {
		return 0, ErrTorrentWireWriteLimit
	}
	n, err := c.Conn.Write(b)
	if n > 0 {
		c.tx.Add(int64(n))
	}
	return n, err
}
func (c *torrentTrafficConn) totals() (received, written int64) {
	return c.rx.Load(), c.tx.Load()
}
