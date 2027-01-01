//go:build with_tsubasa

package tsubasa

import (
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

type fakeConn struct {
	readErr  error
	writeErr error
}

func (c *fakeConn) Read([]byte) (int, error)         { return 0, c.readErr }
func (c *fakeConn) Write(b []byte) (int, error)      { return 0, c.writeErr }
func (c *fakeConn) Close() error                     { return nil }
func (c *fakeConn) LocalAddr() net.Addr              { return nil }
func (c *fakeConn) RemoteAddr() net.Addr             { return nil }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

func TestStreamConnResetClassifiedClosed(t *testing.T) {
	reset := errors.New("stream: reset")
	conn := &streamConn{Conn: &fakeConn{readErr: reset, writeErr: reset}, destination: "doh.pubdefault:443"}

	_, err := conn.Read(make([]byte, 1))
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("read err = %v, want ECONNRESET", err)
	}
	if !E.IsClosedOrCanceled(err) {
		t.Fatalf("read err %v not classified closed/canceled", err)
	}
	_, err = conn.Write([]byte{1})
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("write err = %v, want ECONNRESET", err)
	}
}

func TestStreamConnSessionClosedClassifiedClosed(t *testing.T) {
	conn := &streamConn{Conn: &fakeConn{readErr: errors.New("stream: connection closed")}, destination: "example.com:443"}
	_, err := conn.Read(make([]byte, 1))
	if !errors.Is(err, net.ErrClosed) || !E.IsClosedOrCanceled(err) {
		t.Fatalf("read err = %v, want net.ErrClosed classified closed", err)
	}
}

func TestStreamConnOtherErrorsUntouched(t *testing.T) {
	boom := errors.New("boom")
	conn := &streamConn{Conn: &fakeConn{readErr: boom}, destination: "example.com:443"}
	_, err := conn.Read(make([]byte, 1))
	if err != boom {
		t.Fatalf("read err = %v, want untouched %v", err, boom)
	}
}
