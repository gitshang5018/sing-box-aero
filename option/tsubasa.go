package option

// TsubasaOutboundOptions is a tsubasa node (share-link fields) as an outbound.
// Transport is "udp" (default), "faketcp" or "faketcp-auto"; Obfs is "",
// "none" or "tls"; Look is "", "quic" or "tls" with SNI as its site name;
// IP is the client's address in the tunnel as a prefix (10.9.0.5/24);
// Also is further ways to the server (IP or IP:PORT each); Ports is the
// server UDP ports to use and no others; Via is the password of a chain of
// relays carrying the session, Server then being its first relay.
type TsubasaOutboundOptions struct {
	DialerOptions
	ServerOptions
	Password  string   `json:"password,omitempty"`
	Transport string   `json:"transport,omitempty"`
	Obfs      string   `json:"obfs,omitempty"`
	Look      string   `json:"look,omitempty"`
	SNI       string   `json:"sni,omitempty"`
	Hello     string   `json:"hello,omitempty"`
	IP        string   `json:"ip,omitempty"`
	Also      []string `json:"also,omitempty"`
	Ports     []uint16 `json:"ports,omitempty"`
	Via       string   `json:"via,omitempty"`
}
