//go:build with_tsubasa

package tsubasa

import (
	"net"

	boxlog "github.com/sagernet/sing-box/log"
	"os"
	"sync"
	"time"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/AFK-in-RL/tsubasa/relay"
)

// udpPacketConn demultiplexes one sing-box UDP packet connection onto one
// tsubasa datagram flow per destination: WriteTo opens (or reuses) the flow
// for that destination, each flow has a reader goroutine feeding ReadFrom
// with the destination as the source address.
type udpPacketConn struct {
	client *relay.Client
	logger boxlog.ContextLogger

	mu     sync.Mutex
	flows  map[string]relay.DatagramFlow
	closed bool

	incoming chan udpPacket
	done     chan struct{}
	once     sync.Once

	deadlineMu   sync.Mutex
	readDeadline time.Time
}

type udpPacket struct {
	data []byte
	addr net.Addr
}

func newUDPPacketConn(client *relay.Client, logger boxlog.ContextLogger) *udpPacketConn {
	return &udpPacketConn{
		client:   client,
		logger:   logger,
		flows:    make(map[string]relay.DatagramFlow),
		incoming: make(chan udpPacket, 64),
		done:     make(chan struct{}),
	}
}

func (c *udpPacketConn) flowFor(destination M.Socksaddr) (relay.DatagramFlow, error) {
	key := destination.String()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errClosed
	}
	if flow, ok := c.flows[key]; ok {
		return flow, nil
	}
	flow, err := c.client.OpenUDP(key)
	if err != nil {
		c.logger.Debug("tsubasa: open UDP flow to ", key, ": ", err)
		return nil, err
	}
	c.logger.Debug("tsubasa: opened UDP flow to ", key)
	c.flows[key] = flow
	go c.readFlow(flow, destination.UDPAddr())
	return flow, nil
}

func (c *udpPacketConn) readFlow(flow relay.DatagramFlow, addr net.Addr) {
	for {
		data, err := flow.ReadDatagram()
		if err != nil {
			c.logger.Debug("tsubasa: UDP flow read from ", addr, ": ", err)
			return
		}
		select {
		case c.incoming <- udpPacket{data: data, addr: addr}:
		case <-c.done:
			return
		}
	}
}

func (c *udpPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	c.deadlineMu.Lock()
	deadline := c.readDeadline
	c.deadlineMu.Unlock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case packet := <-c.incoming:
		return copy(p, packet.data), packet.addr, nil
	case <-c.done:
		return 0, nil, errClosed
	case <-timeout:
		return 0, nil, os.ErrDeadlineExceeded
	}
}

func (c *udpPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	destination := M.SocksaddrFromNet(addr)
	flow, err := c.flowFor(destination)
	if err != nil {
		return 0, err
	}
	if err := flow.SendDatagram(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *udpPacketConn) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		flows := c.flows
		c.flows = make(map[string]relay.DatagramFlow)
		c.mu.Unlock()
		close(c.done)
		for _, flow := range flows {
			flow.Close()
		}
	})
	return nil
}

func (c *udpPacketConn) LocalAddr() net.Addr {
	return &net.UDPAddr{}
}

func (c *udpPacketConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *udpPacketConn) SetReadDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	c.deadlineMu.Unlock()
	return nil
}

func (c *udpPacketConn) SetWriteDeadline(time.Time) error {
	return nil
}

// datagramConn is a connected UDP net.Conn over one datagram flow.
type datagramConn struct {
	flow   relay.DatagramFlow
	remote net.Addr

	mu     sync.Mutex
	buffer []byte
}

func (c *datagramConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buffer) == 0 {
		data, err := c.flow.ReadDatagram()
		if err != nil {
			return 0, err
		}
		c.buffer = data
	}
	n := copy(p, c.buffer)
	c.buffer = c.buffer[n:]
	return n, nil
}

func (c *datagramConn) Write(p []byte) (int, error) {
	if err := c.flow.SendDatagram(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *datagramConn) Close() error                      { return c.flow.Close() }
func (c *datagramConn) LocalAddr() net.Addr               { return &net.UDPAddr{} }
func (c *datagramConn) RemoteAddr() net.Addr              { return c.remote }
func (c *datagramConn) SetDeadline(t time.Time) error     { return c.flow.SetReadDeadline(t) }
func (c *datagramConn) SetReadDeadline(t time.Time) error { return c.flow.SetReadDeadline(t) }
func (c *datagramConn) SetWriteDeadline(time.Time) error  { return nil }
