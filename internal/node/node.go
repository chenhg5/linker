// Package node defines Linker's protocol-neutral proxy node model and the
// codecs that import nodes from share links and subscriptions.
//
// A Node is what users and agents see. The compile package turns it into
// configuration for a specific core (sing-box today).
package node

import (
	"errors"
	"fmt"
	"strings"
)

// Protocol types Linker understands.
const (
	TypeShadowsocks = "shadowsocks"
	TypeVMess       = "vmess"
	TypeVLESS       = "vless"
	TypeTrojan      = "trojan"
	TypeHysteria2   = "hysteria2"
	TypeTUIC        = "tuic"
	TypeSOCKS       = "socks"
	TypeHTTP        = "http"
)

// Types lists every supported protocol type.
var Types = []string{TypeShadowsocks, TypeVMess, TypeVLESS, TypeTrojan, TypeHysteria2, TypeTUIC, TypeSOCKS, TypeHTTP}

// Node is one proxy server.
type Node struct {
	Name   string `yaml:"name" json:"name"`
	Type   string `yaml:"type" json:"type"`
	Server string `yaml:"server" json:"server"`
	Port   int    `yaml:"port" json:"port"`

	// Credentials. Which fields apply depends on Type.
	UUID     string `yaml:"uuid,omitempty" json:"uuid,omitempty"`         // vmess, vless, tuic
	Password string `yaml:"password,omitempty" json:"password,omitempty"` // ss, trojan, hy2, tuic, socks, http
	Username string `yaml:"username,omitempty" json:"username,omitempty"` // socks, http
	Method   string `yaml:"method,omitempty" json:"method,omitempty"`     // ss cipher
	Plugin   string `yaml:"plugin,omitempty" json:"plugin,omitempty"`     // ss plugin (obfs-local, v2ray-plugin)
	PluginOp string `yaml:"plugin_opts,omitempty" json:"plugin_opts,omitempty"`

	Security string `yaml:"security,omitempty" json:"security,omitempty"` // vmess cipher (auto, aes-128-gcm, ...)
	AlterID  int    `yaml:"alter_id,omitempty" json:"alter_id,omitempty"` // vmess legacy
	Flow     string `yaml:"flow,omitempty" json:"flow,omitempty"`         // vless (xtls-rprx-vision)

	// Hysteria2 / TUIC.
	Obfs         string `yaml:"obfs,omitempty" json:"obfs,omitempty"` // hy2: salamander
	ObfsPassword string `yaml:"obfs_password,omitempty" json:"obfs_password,omitempty"`
	UpMbps       int    `yaml:"up_mbps,omitempty" json:"up_mbps,omitempty"`
	DownMbps     int    `yaml:"down_mbps,omitempty" json:"down_mbps,omitempty"`
	Congestion   string `yaml:"congestion,omitempty" json:"congestion,omitempty"` // tuic: bbr, cubic, new_reno
	UDPRelayMode string `yaml:"udp_relay_mode,omitempty" json:"udp_relay_mode,omitempty"`

	Transport *Transport `yaml:"transport,omitempty" json:"transport,omitempty"`
	TLS       *TLS       `yaml:"tls,omitempty" json:"tls,omitempty"`

	// UDPOverTCP enables UoT for shadowsocks.
	UDPOverTCP bool `yaml:"udp_over_tcp,omitempty" json:"udp_over_tcp,omitempty"`
}

// Transport is the V2Ray-style transport carried under the protocol.
type Transport struct {
	Type        string            `yaml:"type" json:"type"` // ws, grpc, http (h2), httpupgrade
	Path        string            `yaml:"path,omitempty" json:"path,omitempty"`
	Host        string            `yaml:"host,omitempty" json:"host,omitempty"`
	ServiceName string            `yaml:"service_name,omitempty" json:"service_name,omitempty"`
	Headers     map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
}

// TLS settings, including REALITY.
type TLS struct {
	Enabled     bool     `yaml:"enabled" json:"enabled"`
	SNI         string   `yaml:"sni,omitempty" json:"sni,omitempty"`
	Insecure    bool     `yaml:"insecure,omitempty" json:"insecure,omitempty"`
	ALPN        []string `yaml:"alpn,omitempty" json:"alpn,omitempty"`
	Fingerprint string   `yaml:"fingerprint,omitempty" json:"fingerprint,omitempty"` // uTLS: chrome, firefox, safari, ...
	Reality     *Reality `yaml:"reality,omitempty" json:"reality,omitempty"`
}

// Reality holds VLESS REALITY parameters.
type Reality struct {
	PublicKey string `yaml:"public_key" json:"public_key"`
	ShortID   string `yaml:"short_id,omitempty" json:"short_id,omitempty"`
}

// Validate reports the first problem that would stop the node from working.
func (n *Node) Validate() error {
	if strings.TrimSpace(n.Name) == "" {
		return errors.New("node has no name")
	}
	if n.Server == "" {
		return fmt.Errorf("node %q: server is empty", n.Name)
	}
	if n.Port <= 0 || n.Port > 65535 {
		return fmt.Errorf("node %q: port %d out of range", n.Name, n.Port)
	}
	switch n.Type {
	case TypeShadowsocks:
		if n.Method == "" || n.Password == "" {
			return fmt.Errorf("node %q: shadowsocks needs method and password", n.Name)
		}
	case TypeVMess, TypeVLESS:
		if n.UUID == "" {
			return fmt.Errorf("node %q: %s needs a uuid", n.Name, n.Type)
		}
	case TypeTrojan, TypeHysteria2:
		if n.Password == "" {
			return fmt.Errorf("node %q: %s needs a password", n.Name, n.Type)
		}
	case TypeTUIC:
		if n.UUID == "" {
			return fmt.Errorf("node %q: tuic needs a uuid", n.Name)
		}
	case TypeSOCKS, TypeHTTP:
	default:
		return fmt.Errorf("node %q: unsupported type %q", n.Name, n.Type)
	}
	if n.TLS != nil && n.TLS.Reality != nil && n.TLS.Reality.PublicKey == "" {
		return fmt.Errorf("node %q: reality needs a public key", n.Name)
	}
	return nil
}

// Redacted returns a copy with secrets masked, for logs and API output
// where the caller did not ask for secrets.
func (n Node) Redacted() Node {
	mask := func(s string) string {
		if s == "" {
			return ""
		}
		return "***"
	}
	n.UUID = mask(n.UUID)
	n.Password = mask(n.Password)
	n.ObfsPassword = mask(n.ObfsPassword)
	return n
}
