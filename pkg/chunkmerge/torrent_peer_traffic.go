package chunkmerge

import (
	"net"
	"sync/atomic"
)

// torrentTrafficConn measures bytes accepted by net.Conn Read/Write
// calls (including the 68-byte handshake, control messages and wire
// framing). This is NOT total IP-layer or ISP-billed traffic.
type torrentTrafficConn struct {
	net.Conn
	rx atomic.Int64
	tx atomic.Int64
}

func (c *torrentTrafficConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 {
		c.rx.Add(int64(n))
	}
	return n, err
}
func (c *torrentTrafficConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	if n > 0 {
		c.tx.Add(int64(n))
	}
	return n, err
}
func (c *torrentTrafficConn) totals() (received, written int64) {
	return c.rx.Load(), c.tx.Load()
}
