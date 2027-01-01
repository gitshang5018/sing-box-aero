package tsubasa

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
)

func baseOptions() option.TsubasaOutboundOptions {
	var options option.TsubasaOutboundOptions
	options.Server = "203.0.113.10"
	options.ServerPort = 15300
	options.Password = "test-password"
	options.Transport = "faketcp-auto"
	options.Obfs = "tls"
	options.IP = "10.9.0.5/24"
	return options
}

func TestValidateOK(t *testing.T) {
	n, err := validate(baseOptions(), "linux")
	if err != nil {
		t.Fatal(err)
	}
	if n.relayTransport() != "auto" || n.downgrade {
		t.Fatalf("transport=%q downgrade=%v", n.relayTransport(), n.downgrade)
	}
	if len(n.inner) != 1 || n.inner[0].String() != "10.9.0.5/24" {
		t.Fatalf("inner=%v", n.inner)
	}
}

func TestValidateAllFields(t *testing.T) {
	options := baseOptions()
	options.Also = []string{"203.0.113.11", "2001:db8::1"}
	options.Ports = []uint16{15300, 8443}
	n, err := validate(options, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if len(n.also) != 2 || len(n.ports) != 2 {
		t.Fatalf("also=%v ports=%v", n.also, n.ports)
	}

	options = baseOptions()
	options.Transport = "faketcp"
	options.Obfs = ""
	options.Look = "tls"
	options.SNI = "example.com"
	options.Hello = "browser"
	n, err = validate(options, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if n.relayTransport() != "faketcp" || n.Look != "tls" || n.SNI != "example.com" {
		t.Fatalf("node=%+v", n.Node)
	}

	options = baseOptions()
	options.Via = "chain-password"
	if _, err = validate(options, "linux"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAndroidDowngrade(t *testing.T) {
	n, err := validate(baseOptions(), "android")
	if err != nil {
		t.Fatal(err)
	}
	if !n.downgrade || n.Transport != "udp" || n.relayTransport() != "udp" {
		t.Fatalf("transport=%q downgrade=%v", n.Transport, n.downgrade)
	}

	options := baseOptions()
	options.Transport = "faketcp"
	if _, err = validate(options, "android"); err == nil || !strings.Contains(err.Error(), "CAP_NET_RAW") {
		t.Fatalf("explicit faketcp on android: err=%v", err)
	}
}

func TestValidateDetourRejected(t *testing.T) {
	options := baseOptions()
	options.Detour = "proxy"
	if _, err := validate(options, "linux"); err == nil || !strings.Contains(err.Error(), "does not support detour") {
		t.Fatalf("detour: err=%v", err)
	}
}

func TestValidateBadFields(t *testing.T) {
	cases := map[string]func(*option.TsubasaOutboundOptions){
		"missing server":   func(o *option.TsubasaOutboundOptions) { o.Server = "" },
		"missing port":     func(o *option.TsubasaOutboundOptions) { o.ServerPort = 0 },
		"missing password": func(o *option.TsubasaOutboundOptions) { o.Password = "" },
		"bad transport":    func(o *option.TsubasaOutboundOptions) { o.Transport = "tcp" },
		"bad obfs":         func(o *option.TsubasaOutboundOptions) { o.Obfs = "quic" },
		"bad look":         func(o *option.TsubasaOutboundOptions) { o.Look = "http" },
		"look with obfs":   func(o *option.TsubasaOutboundOptions) { o.Look = "quic" },
		"bad ip":           func(o *option.TsubasaOutboundOptions) { o.IP = "10.9.0.5" },
		"bad also":         func(o *option.TsubasaOutboundOptions) { o.Also = []string{"example.com"} },
		"also with via": func(o *option.TsubasaOutboundOptions) {
			o.Also = []string{"203.0.113.11"}
			o.Via = "chain"
		},
		"ports dup": func(o *option.TsubasaOutboundOptions) { o.Ports = []uint16{8443, 8443} },
		"bad hello": func(o *option.TsubasaOutboundOptions) { o.Hello = "curl" },
		"netns":     func(o *option.TsubasaOutboundOptions) { o.NetNs = "ns1" },
	}
	for name, mutate := range cases {
		options := baseOptions()
		mutate(&options)
		if _, err := validate(options, "linux"); err == nil {
			t.Errorf("%s: want error", name)
		} else if strings.Contains(err.Error(), options.Password) && options.Password != "" {
			t.Errorf("%s: error quotes password: %v", name, err)
		}
	}
}
