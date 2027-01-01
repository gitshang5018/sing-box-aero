// Package tsubasa is the tsubasa outbound (build tag with_tsubasa), embedding
// github.com/AFK-in-RL/tsubasa (PolyForm Noncommercial 1.0.0; see LICENSE and
// NOTICE in this directory and THIRD_PARTY at the repository root).
package tsubasa

import (
	"net"
	"net/netip"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/AFK-in-RL/tsubasa/subscribe"
)

// node is a validated tsubasa node with the platform transport decision made.
type node struct {
	subscribe.Node
	inner     []netip.Prefix
	also      []netip.AddrPort
	ports     []uint16
	downgrade bool // faketcp-auto fell back to udp on this platform
}

// relayTransport maps the share-link transport to relay.Config.Transport.
func (n node) relayTransport() string {
	switch n.Transport {
	case "faketcp":
		return "faketcp"
	case "faketcp-auto":
		return "auto"
	default:
		return "udp"
	}
}

// validate checks the options and resolves the platform transport rule:
// Android has no CAP_NET_RAW for the fake-TCP raw socket, so faketcp-auto
// downgrades to udp (downgrade set, caller logs) and explicit faketcp is an
// error instead of a session that can never come up.
func validate(options option.TsubasaOutboundOptions, goos string) (node, error) {
	if options.Detour != "" {
		return node{}, E.New("tsubasa outbound does not support detour: the wire is dialed directly, use bind_interface/routing_mark/auto_detect_interface to keep it out of the tunnel")
	}
	if options.NetNs != "" {
		return node{}, E.New("tsubasa outbound does not support netns")
	}
	if options.Server == "" {
		return node{}, E.New("tsubasa outbound: missing server")
	}
	if options.ServerPort == 0 {
		return node{}, E.New("tsubasa outbound: missing server_port")
	}
	if options.Password == "" {
		return node{}, E.New("tsubasa outbound: missing password")
	}
	transport := strings.ToLower(strings.TrimSpace(options.Transport))
	if transport == "" {
		transport = "udp"
	}
	switch transport {
	case "udp", "faketcp", "faketcp-auto":
	default:
		return node{}, E.New("tsubasa outbound: bad transport ", strconv.Quote(transport), ": want udp, faketcp or faketcp-auto")
	}
	var downgrade bool
	if goos == "android" {
		switch transport {
		case "faketcp":
			return node{}, E.New("tsubasa outbound: transport faketcp needs a raw socket (CAP_NET_RAW), which Android does not give an app; use faketcp-auto or udp")
		case "faketcp-auto":
			transport = "udp"
			downgrade = true
			// A tls look rides under TCP headers; over udp it is quic.
			if strings.EqualFold(options.Look, "tls") {
				options.Look = "quic"
			}
		}
	}
	ports := make([]string, len(options.Ports))
	for i, p := range options.Ports {
		ports[i] = strconv.Itoa(int(p))
	}
	share := subscribe.Node{
		Server:     net.JoinHostPort(options.Server, strconv.Itoa(int(options.ServerPort))),
		Password:   options.Password,
		Transport:  transport,
		Obfs:       options.Obfs != "" && !strings.EqualFold(options.Obfs, "none"),
		ObfsPrefix: strings.ToLower(strings.TrimSpace(options.Obfs)),
		SNI:        options.SNI,
		Look:       strings.ToLower(strings.TrimSpace(options.Look)),
		Hello:      strings.ToLower(strings.TrimSpace(options.Hello)),
		Also:       strings.Join(options.Also, ","),
		Ports:      strings.Join(ports, ","),
		Via:        options.Via,
		IP:         options.IP,
	}
	if share.Hello != "" && share.Hello != "browser" {
		return node{}, E.New("tsubasa outbound: bad hello ", strconv.Quote(share.Hello), ": want \"browser\" or empty")
	}
	// Reuse the share-link validation for field combinations (also/ports
	// only over udp/faketcp-auto and not beside via, look vs obfs/transport,
	// obfs values, port range/dedup). Its errors never quote the password.
	parsed, err := subscribe.ParseURI(share.URI())
	if err != nil {
		return node{}, E.Cause(err, "tsubasa outbound")
	}
	n := node{Node: parsed, downgrade: downgrade}
	if parsed.IP != "" {
		prefix, err := netip.ParsePrefix(parsed.IP)
		if err != nil {
			return node{}, E.Cause(err, "tsubasa outbound: bad ip")
		}
		n.inner = []netip.Prefix{prefix}
	}
	n.also = parsed.Ways()
	if parsed.Ports != "" {
		n.ports, err = subscribe.ParsePorts(strings.Split(parsed.Ports, ","))
		if err != nil {
			return node{}, E.Cause(err, "tsubasa outbound")
		}
	}
	return n, nil
}
