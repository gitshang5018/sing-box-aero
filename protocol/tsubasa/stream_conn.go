//go:build with_tsubasa

package tsubasa

import (
	"fmt"
	"net"
	"syscall"
)

// streamConn wraps a relay stream so a peer reset is classified the same
// way sing-box classifies a TCP RST: syscall.ECONNRESET is in the
// closed-error set (common/exceptions), so route/conn logs it at trace
// level instead of ERROR. A tsubasa reset is exactly that: the far end
// aborted the stream, most often because the server could not dial the
// target (unresolvable or unreachable). Without this, every such
// connection surfaces as "connection download closed: stream: reset"
// at ERROR, even though a direct TCP connection reset by the target
// would be silent.
//
// The tsubasa module does not export its reset error type (it lives in
// internal/stream), so the reset is recognized by its message, which
// ResetError.Error returns verbatim.
type streamConn struct {
	net.Conn
	destination string
}

func (c *streamConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	return n, c.translate(err)
}

func (c *streamConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	return n, c.translate(err)
}

func (c *streamConn) translate(err error) error {
	if err == nil {
		return nil
	}
	switch err.Error() {
	case "stream: reset":
		return fmt.Errorf("tsubasa: stream to %s reset: %w", c.destination, syscall.ECONNRESET)
	case "stream: connection closed":
		// The relay session under the stream ended (reconnect, server
		// restart): same class as a TCP connection torn down locally.
		return fmt.Errorf("tsubasa: stream to %s closed: %w", c.destination, net.ErrClosed)
	}
	return err
}

var _ net.Conn = (*streamConn)(nil)
