//go:build with_tsubasa

package tsubasa

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	boxlog "github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.TsubasaOutboundOptions](registry, C.TypeTsubasa, NewOutbound)
}

const (
	keepalive      = 15 * time.Second
	dialWait       = 30 * time.Second
	resolveWait    = 10 * time.Second
	defaultMaxWire = 1452
)

type Outbound struct {
	outbound.Adapter
	ctx     context.Context
	logger  boxlog.ContextLogger
	options option.TsubasaOutboundOptions
	node    node
	control func(network, address string, c syscall.RawConn) error

	mu     sync.Mutex
	client *relay.Client
	cancel context.CancelFunc
	done   chan struct{}
	err    error // terminal start error (resolve/validate), if any
}

func NewOutbound(ctx context.Context, router adapter.Router, logger boxlog.ContextLogger, tag string, options option.TsubasaOutboundOptions) (adapter.Outbound, error) {
	n, err := validate(options, runtime.GOOS)
	if err != nil {
		return nil, err
	}
	if n.downgrade {
		logger.Warn("tsubasa: transport faketcp-auto downgraded to udp on Android (no raw socket); the session goes over UDP only")
	}
	out := &Outbound{
		Adapter: outbound.NewAdapter(C.TypeTsubasa, tag, []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:     ctx,
		logger:  logger,
		options: options,
		node:    n,
	}
	// The wire sockets must not ride in the tunnel this outbound feeds:
	// relay.Config.Control runs on every UDP socket the client opens to its
	// server, so give it the DefaultDialer's listener control (routing
	// mark, bind interface/address, auto-detect interface bind on Android
	// via the platform interface monitor). Detour is rejected in validate:
	// a relay session cannot be carried by another outbound.
	defaultDialer, err := dialer.NewDefault(ctx, options.DialerOptions)
	if err != nil {
		return nil, err
	}
	control, _ := defaultDialer.UDPListenerControl()
	out.control = control
	return out, nil
}

func (o *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	ctx, cancel := context.WithCancel(o.ctx)
	o.mu.Lock()
	o.cancel = cancel
	o.done = make(chan struct{})
	done := o.done
	o.mu.Unlock()
	scope.Add(func() error {
		cancel()
		<-done
		return nil
	})
	go o.run(ctx, done)
	return nil
}

// run resolves the server (if a domain), builds the relay client and starts
// it. Client.Start retries the handshake until ctx ends, so it runs in this
// goroutine: box start never blocks on an unreachable server, and dials wait
// for the session in waitClient.
func (o *Outbound) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	server, err := o.resolveServer(ctx)
	if err != nil {
		o.setErr(err)
		o.logger.Error("tsubasa: ", err)
		return
	}
	client := o.buildClient(server)
	o.mu.Lock()
	o.client = client
	o.mu.Unlock()
	if err := client.Start(ctx); err != nil && ctx.Err() == nil {
		o.setErr(err)
		o.logger.Error("tsubasa: client stopped: ", err)
	}
}

func (o *Outbound) setErr(err error) {
	o.mu.Lock()
	o.err = err
	o.mu.Unlock()
}

func (o *Outbound) resolveServer(ctx context.Context) (*net.UDPAddr, error) {
	host := o.options.Server
	port := int(o.options.ServerPort)
	if addr, err := netip.ParseAddr(host); err == nil {
		return net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr.Unmap(), uint16(port))), nil
	}
	dnsRouter := service.FromContext[adapter.DNSRouter](o.ctx)
	if dnsRouter == nil {
		return nil, E.New("tsubasa: missing DNS router to resolve server ", host)
	}
	queryOptions, err := dialer.NewDNSQueryOptions(o.ctx, o.options.DomainResolver, true)
	if err != nil {
		return nil, err
	}
	lookupCtx, cancel := context.WithTimeout(ctx, resolveWait)
	defer cancel()
	addresses, err := dnsRouter.Lookup(lookupCtx, host, queryOptions)
	if err != nil {
		return nil, E.Cause(err, "tsubasa: resolve server ", host)
	}
	if len(addresses) == 0 {
		return nil, E.New("tsubasa: resolve server ", host, ": no addresses")
	}
	return net.UDPAddrFromAddrPort(netip.AddrPortFrom(addresses[0].Unmap(), uint16(port))), nil
}

func (o *Outbound) buildClient(server *net.UDPAddr) *relay.Client {
	n := o.node
	cfg := relay.Config{
		PSK:        crypto.DerivePSK(n.Password),
		MaxWire:    defaultMaxWire,
		Calibrate:  true,
		FEC:        relay.FECConfig{Enabled: true, HARQ: true},
		Reorder:    true,
		Obfs:       n.Obfs,
		ObfsPrefix: n.ObfsPrefix,
		Look:       n.Look,
		LookName:   n.SNI,
		TwoKeys:    n.Hello == "browser",
		Also:       n.also,
		Ports:      n.ports,
		Transport:  n.relayTransport(),
		Control:    o.control,
		Inner:      n.inner,
		Logger:     log.New(logWriter{o.logger}, "tsubasa ", 0),
		OnSession: func(server string, streams bool) {
			o.logger.Info("tsubasa: session with ", server, " streams=", streams)
		},
	}
	cfg.Calib.DiscoverMTU = true
	serverAddr := server.AddrPort().Addr()
	cfg.Servers = func(addr netip.Addr) bool { return addr.Unmap() == serverAddr }
	app := newSinkPacketIO(o.logger)
	if n.Via != "" {
		// Server is the chain's first relay; transport/obfs/look are the
		// first hop's, the session under Password is with the far server.
		hop := cfg
		hop.PSK = crypto.DerivePSK(n.Via)
		hop.Inner = nil
		inner := cfg
		inner.MaxWire, _ = relay.CarriedSizes(cfg.MostUp())
		return relay.NewCarriedClientVia(app, []*net.UDPAddr{server}, hop, inner, keepalive)
	}
	return relay.NewPacketClient(app, []*net.UDPAddr{server}, cfg, keepalive)
}

// waitClient waits for the session to carry streams/datagrams.
func (o *Outbound) waitClient(ctx context.Context, datagrams bool) (*relay.Client, error) {
	deadline := time.Now().Add(dialWait)
	for {
		o.mu.Lock()
		client, startErr, done := o.client, o.err, o.done
		o.mu.Unlock()
		if startErr != nil {
			return nil, startErr
		}
		if client != nil && client.StreamsAvailable() && (!datagrams || client.DatagramsAvailable()) {
			return client, nil
		}
		if done != nil {
			select {
			case <-done:
				o.mu.Lock()
				startErr = o.err
				o.mu.Unlock()
				if startErr != nil {
					return nil, startErr
				}
				return nil, E.New("tsubasa: client stopped")
			default:
			}
		}
		if time.Now().After(deadline) {
			return nil, E.New("tsubasa: session not established within ", dialWait.String(), " (server unreachable or password/transport mismatch)")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (o *Outbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Outbound = o.Tag()
	metadata.Destination = destination
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		o.logger.InfoContext(ctx, "outbound connection to ", destination)
		client, err := o.waitClient(ctx, false)
		if err != nil {
			return nil, err
		}
		conn, err := client.OpenStream(destination.String())
		if err != nil {
			return nil, err
		}
		return &streamConn{Conn: conn, destination: destination.String()}, nil
	case N.NetworkUDP:
		o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
		client, err := o.waitClient(ctx, true)
		if err != nil {
			return nil, err
		}
		flow, err := client.OpenUDP(destination.String())
		if err != nil {
			return nil, err
		}
		return &datagramConn{flow: flow, remote: destination.UDPAddr()}, nil
	}
	return nil, os.ErrInvalid
}

func (o *Outbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Outbound = o.Tag()
	metadata.Destination = destination
	o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	client, err := o.waitClient(ctx, true)
	if err != nil {
		return nil, err
	}
	return newUDPPacketConn(client, o.logger), nil
}

// sinkPacketIO is the relay client's application side. This outbound carries
// streams and datagram flows only, never tunnel IP packets, so reads block
// until close and writes (packets the server sent into the tunnel) drop.
type sinkPacketIO struct {
	mu     sync.Mutex
	wake   chan struct{}
	closed chan struct{}
	once   sync.Once
	logger boxlog.ContextLogger
	warned sync.Once
}

func newSinkPacketIO(logger boxlog.ContextLogger) *sinkPacketIO {
	return &sinkPacketIO{wake: make(chan struct{}), closed: make(chan struct{}), logger: logger}
}

// ReadPacket blocks until WakeRead or Close. WakeRead only ends the current
// wait with ErrNoPacket (the relay pumps call it when a session context ends
// and then read again for the next session); it must not poison later reads.
func (s *sinkPacketIO) ReadPacket() ([]byte, error) {
	s.mu.Lock()
	wake := s.wake
	s.mu.Unlock()
	select {
	case <-wake:
		return nil, relay.ErrNoPacket
	case <-s.closed:
		return nil, io.EOF
	}
}

func (s *sinkPacketIO) WakeRead() {
	s.mu.Lock()
	close(s.wake)
	s.wake = make(chan struct{})
	s.mu.Unlock()
}

func (s *sinkPacketIO) WritePacket(pkt []byte) error {
	s.warned.Do(func() {
		s.logger.Debug("tsubasa: dropping tunnel packet from server (streams-only outbound)")
	})
	return nil
}

func (s *sinkPacketIO) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}

type logWriter struct{ logger boxlog.ContextLogger }

func (w logWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\n")
	if msg != "" {
		w.logger.Debug(msg)
	}
	return len(p), nil
}

var errClosed = errors.New("tsubasa: packet connection closed")
