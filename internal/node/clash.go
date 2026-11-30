package node

import (
	"fmt"
	"strconv"
	"strings"
)

// ClashProxy is one entry of a Clash / mihomo `proxies:` list. Fields are
// kept as a generic map because Clash proxy schemas vary per type.
type ClashProxy map[string]any

func (p ClashProxy) str(key string) string {
	switch v := p[key].(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func (p ClashProxy) int(key string) int {
	switch v := p[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	case string:
		// Clash allows "100 Mbps" style bandwidth strings.
		f := strings.Fields(v)
		if len(f) > 0 {
			i, _ := strconv.Atoi(f[0])
			return i
		}
	}
	return 0
}

func (p ClashProxy) bool(key string) bool {
	switch v := p[key].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

func (p ClashProxy) sub(key string) ClashProxy {
	switch m := p[key].(type) {
	case ClashProxy: // yaml.v3 decodes nested maps with the parent's map type
		return m
	case map[string]any:
		return ClashProxy(m)
	}
	return ClashProxy{}
}

func (p ClashProxy) strs(key string) []string {
	switch v := p[key].(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if v == "" {
			return nil
		}
		return strings.Split(v, ",")
	}
	return nil
}

// FromClash converts a Clash proxy entry into a Node.
func FromClash(p ClashProxy) (*Node, error) {
	n := &Node{Name: p.str("name"), Server: p.str("server"), Port: p.int("port")}
	typ := p.str("type")
	switch typ {
	case "ss":
		n.Type = TypeShadowsocks
		n.Method = p.str("cipher")
		n.Password = p.str("password")
		n.UDPOverTCP = p.bool("udp-over-tcp")
		if plugin := p.str("plugin"); plugin != "" {
			opts := p.sub("plugin-opts")
			switch plugin {
			case "obfs":
				n.Plugin = "obfs-local"
				n.PluginOp = "obfs=" + firstNonEmpty(opts.str("mode"), "http")
				if h := opts.str("host"); h != "" {
					n.PluginOp += ";obfs-host=" + h
				}
			case "v2ray-plugin":
				n.Plugin = "v2ray-plugin"
				parts := []string{"mode=" + firstNonEmpty(opts.str("mode"), "websocket")}
				if opts.bool("tls") {
					parts = append(parts, "tls")
				}
				if h := opts.str("host"); h != "" {
					parts = append(parts, "host="+h)
				}
				if path := opts.str("path"); path != "" {
					parts = append(parts, "path="+path)
				}
				n.PluginOp = strings.Join(parts, ";")
			default:
				return nil, fmt.Errorf("clash proxy %q: unsupported ss plugin %q", n.Name, plugin)
			}
		}
	case "vmess":
		n.Type = TypeVMess
		n.UUID = p.str("uuid")
		n.AlterID = p.int("alterId")
		n.Security = firstNonEmpty(p.str("cipher"), "auto")
	case "vless":
		n.Type = TypeVLESS
		n.UUID = p.str("uuid")
		n.Flow = p.str("flow")
	case "trojan":
		n.Type = TypeTrojan
		n.Password = p.str("password")
	case "hysteria2", "hy2":
		n.Type = TypeHysteria2
		n.Password = p.str("password")
		n.Obfs = p.str("obfs")
		n.ObfsPassword = p.str("obfs-password")
		n.UpMbps = p.int("up")
		n.DownMbps = p.int("down")
	case "tuic":
		n.Type = TypeTUIC
		n.UUID = p.str("uuid")
		n.Password = p.str("password")
		n.Congestion = p.str("congestion-controller")
		n.UDPRelayMode = p.str("udp-relay-mode")
	case "socks5":
		n.Type = TypeSOCKS
		n.Username, n.Password = p.str("username"), p.str("password")
	case "http":
		n.Type = TypeHTTP
		n.Username, n.Password = p.str("username"), p.str("password")
	default:
		return nil, fmt.Errorf("clash proxy %q: unsupported type %q", n.Name, typ)
	}

	switch network := p.str("network"); network {
	case "", "tcp":
	case "ws":
		ws := p.sub("ws-opts")
		n.Transport = &Transport{Type: "ws", Path: ws.str("path"), Host: ws.sub("headers").str("Host")}
		if ws.bool("v2ray-http-upgrade") {
			n.Transport.Type = "httpupgrade"
		}
	case "grpc":
		n.Transport = &Transport{Type: "grpc", ServiceName: p.sub("grpc-opts").str("grpc-service-name")}
	case "h2":
		h2 := p.sub("h2-opts")
		hosts := h2.strs("host")
		n.Transport = &Transport{Type: "http", Path: h2.str("path")}
		if len(hosts) > 0 {
			n.Transport.Host = hosts[0]
		}
	case "http":
		h := p.sub("http-opts")
		paths := h.strs("path")
		n.Transport = &Transport{Type: "http"}
		if len(paths) > 0 {
			n.Transport.Path = paths[0]
		}
	default:
		return nil, fmt.Errorf("clash proxy %q: unsupported network %q", n.Name, network)
	}

	tlsOn := p.bool("tls") || n.Type == TypeTrojan || n.Type == TypeHysteria2 || n.Type == TypeTUIC
	if tlsOn {
		n.TLS = &TLS{
			Enabled:     true,
			SNI:         firstNonEmpty(p.str("servername"), p.str("sni")),
			Insecure:    p.bool("skip-cert-verify"),
			ALPN:        p.strs("alpn"),
			Fingerprint: p.str("client-fingerprint"),
		}
		if r := p.sub("reality-opts"); len(r) > 0 {
			n.TLS.Reality = &Reality{PublicKey: r.str("public-key"), ShortID: r.str("short-id")}
			if n.TLS.Fingerprint == "" {
				n.TLS.Fingerprint = "chrome"
			}
		}
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	return n, nil
}
