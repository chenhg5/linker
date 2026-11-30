package node

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ParseURI parses one share link: ss://, vmess://, vless://, trojan://,
// hysteria2:// (hy2://), tuic://, socks5://, http(s)://.
func ParseURI(raw string) (*Node, error) {
	raw = strings.TrimSpace(raw)
	scheme, _, ok := strings.Cut(raw, "://")
	if !ok {
		return nil, fmt.Errorf("not a share link: %q", truncate(raw))
	}
	var (
		n   *Node
		err error
	)
	switch strings.ToLower(scheme) {
	case "ss":
		n, err = parseSS(raw)
	case "vmess":
		n, err = parseVMess(raw)
	case "vless":
		n, err = parseStdURI(raw, TypeVLESS)
	case "trojan":
		n, err = parseStdURI(raw, TypeTrojan)
	case "hysteria2", "hy2":
		n, err = parseStdURI(raw, TypeHysteria2)
	case "tuic":
		n, err = parseStdURI(raw, TypeTUIC)
	case "socks", "socks5":
		n, err = parseStdURI(raw, TypeSOCKS)
	case "http", "https":
		n, err = parseStdURI(raw, TypeHTTP)
	default:
		return nil, fmt.Errorf("unsupported link scheme %q", scheme)
	}
	if err != nil {
		return nil, err
	}
	if n.Name == "" {
		n.Name = net.JoinHostPort(n.Server, strconv.Itoa(n.Port))
	}
	if err := n.Validate(); err != nil {
		return nil, err
	}
	return n, nil
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

// decodeB64 accepts standard and URL alphabets, padded or not.
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

func splitHostPort(hostport string) (string, int, error) {
	host, portStr, err := net.SplitHostPort(hostport)
	if err != nil {
		return "", 0, fmt.Errorf("bad host:port %q: %w", hostport, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, fmt.Errorf("bad port %q", portStr)
	}
	return host, port, nil
}

// parseSS handles SIP002 (ss://base64(method:pass)@host:port#name, or
// userinfo in plain method:pass) and the legacy fully-encoded form
// (ss://base64(method:pass@host:port)#name).
func parseSS(raw string) (*Node, error) {
	body := strings.TrimPrefix(raw[len("ss://"):], "//")
	name := ""
	if i := strings.IndexByte(body, '#'); i >= 0 {
		name, _ = url.PathUnescape(body[i+1:])
		body = body[:i]
	}
	query := ""
	if i := strings.IndexByte(body, '?'); i >= 0 {
		query = body[i+1:]
		body = body[:i]
	}
	body = strings.TrimSuffix(body, "/")
	n := &Node{Type: TypeShadowsocks, Name: name}
	var userinfo, hostport string
	if at := strings.LastIndexByte(body, '@'); at >= 0 {
		userinfo, hostport = body[:at], body[at+1:]
		if dec, err := decodeB64(userinfo); err == nil && strings.Contains(string(dec), ":") {
			userinfo = string(dec)
		} else if u, err := url.PathUnescape(userinfo); err == nil {
			userinfo = u
		}
	} else {
		dec, err := decodeB64(body)
		if err != nil {
			return nil, fmt.Errorf("ss link: cannot decode: %w", err)
		}
		at := strings.LastIndexByte(string(dec), '@')
		if at < 0 {
			return nil, fmt.Errorf("ss link: missing @")
		}
		userinfo, hostport = string(dec[:at]), string(dec[at+1:])
	}
	method, pass, ok := strings.Cut(userinfo, ":")
	if !ok {
		return nil, fmt.Errorf("ss link: userinfo must be method:password")
	}
	n.Method, n.Password = method, pass
	var err error
	if n.Server, n.Port, err = splitHostPort(hostport); err != nil {
		return nil, err
	}
	if query != "" {
		q, _ := url.ParseQuery(query)
		if p := q.Get("plugin"); p != "" {
			name, opts, _ := strings.Cut(p, ";")
			n.Plugin, n.PluginOp = name, opts
			if n.Plugin == "simple-obfs" {
				n.Plugin = "obfs-local"
			}
		}
		if q.Get("uot") == "1" || q.Get("udp-over-tcp") == "true" {
			n.UDPOverTCP = true
		}
	}
	return n, nil
}

// vmessJSON is the v2rayN share format (all values may be strings or numbers).
type vmessJSON struct {
	V    any    `json:"v"`
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	Aid  any    `json:"aid"`
	Scy  string `json:"scy"`
	Net  string `json:"net"`
	Type string `json:"type"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	ALPN string `json:"alpn"`
	FP   string `json:"fp"`
}

func anyInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(x))
		return i
	}
	return 0
}

func parseVMess(raw string) (*Node, error) {
	body := raw[len("vmess://"):]
	dec, err := decodeB64(body)
	if err != nil {
		// Some providers use the standard URI form for vmess too.
		return parseStdURI(raw, TypeVMess)
	}
	var v vmessJSON
	if err := json.Unmarshal(dec, &v); err != nil {
		return nil, fmt.Errorf("vmess link: bad JSON: %w", err)
	}
	n := &Node{
		Type: TypeVMess, Name: v.PS, Server: v.Add, Port: anyInt(v.Port),
		UUID: v.ID, AlterID: anyInt(v.Aid), Security: v.Scy,
	}
	if n.Security == "" {
		n.Security = "auto"
	}
	switch v.Net {
	case "", "tcp":
		if v.Type == "http" {
			n.Transport = &Transport{Type: "http", Host: v.Host, Path: v.Path}
		}
	case "ws", "httpupgrade":
		n.Transport = &Transport{Type: v.Net, Host: v.Host, Path: v.Path}
	case "grpc":
		n.Transport = &Transport{Type: "grpc", ServiceName: v.Path}
	case "h2", "http":
		n.Transport = &Transport{Type: "http", Host: v.Host, Path: v.Path}
	default:
		return nil, fmt.Errorf("vmess link: unsupported network %q", v.Net)
	}
	if v.TLS == "tls" {
		n.TLS = &TLS{Enabled: true, SNI: firstNonEmpty(v.SNI, v.Host), Fingerprint: v.FP}
		if v.ALPN != "" {
			n.TLS.ALPN = strings.Split(v.ALPN, ",")
		}
	}
	return n, nil
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func boolQ(q url.Values, keys ...string) bool {
	for _, k := range keys {
		switch strings.ToLower(q.Get(k)) {
		case "1", "true", "yes":
			return true
		}
	}
	return false
}

// parseStdURI handles scheme://user[:pass]@host:port?query#name links used by
// vless, trojan, hysteria2, tuic, socks and http.
func parseStdURI(raw, typ string) (*Node, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s link: %w", typ, err)
	}
	n := &Node{Type: typ, Name: u.Fragment, Server: u.Hostname()}
	if n.Port, err = strconv.Atoi(u.Port()); err != nil {
		switch {
		case u.Port() == "" && typ == TypeHTTP && u.Scheme == "https":
			n.Port = 443
		case u.Port() == "" && typ == TypeHTTP:
			n.Port = 80
		case u.Port() == "" && (typ == TypeTrojan || typ == TypeHysteria2):
			n.Port = 443
		default:
			return nil, fmt.Errorf("%s link: bad port %q", typ, u.Port())
		}
	}
	q := u.Query()
	user := ""
	pass, hasPass := "", false
	if u.User != nil {
		user = u.User.Username()
		pass, hasPass = u.User.Password()
	}
	switch typ {
	case TypeVLESS, TypeVMess:
		n.UUID = user
		n.Flow = q.Get("flow")
		if typ == TypeVMess {
			n.Security = firstNonEmpty(q.Get("encryption"), "auto")
		}
	case TypeTrojan, TypeHysteria2:
		n.Password = user
		if hasPass { // hy2 allows user:pass auth
			n.Password = user + ":" + pass
		}
		if typ == TypeHysteria2 {
			n.Obfs = q.Get("obfs")
			n.ObfsPassword = q.Get("obfs-password")
			n.UpMbps, _ = strconv.Atoi(q.Get("upmbps"))
			n.DownMbps, _ = strconv.Atoi(q.Get("downmbps"))
		}
	case TypeTUIC:
		n.UUID, n.Password = user, pass
		n.Congestion = q.Get("congestion_control")
		n.UDPRelayMode = q.Get("udp_relay_mode")
	case TypeSOCKS, TypeHTTP:
		n.Username, n.Password = user, pass
	}

	// Transport (vless/vmess/trojan).
	switch netType := q.Get("type"); netType {
	case "", "tcp":
		if q.Get("headerType") == "http" {
			n.Transport = &Transport{Type: "http", Host: q.Get("host"), Path: q.Get("path")}
		}
	case "ws", "httpupgrade":
		n.Transport = &Transport{Type: netType, Host: q.Get("host"), Path: q.Get("path")}
	case "grpc":
		n.Transport = &Transport{Type: "grpc", ServiceName: q.Get("serviceName")}
	case "h2", "http":
		n.Transport = &Transport{Type: "http", Host: q.Get("host"), Path: q.Get("path")}
	default:
		return nil, fmt.Errorf("%s link: unsupported transport %q", typ, netType)
	}

	// TLS.
	security := q.Get("security")
	tlsOn := security == "tls" || security == "reality" ||
		typ == TypeHysteria2 || typ == TypeTUIC ||
		(typ == TypeTrojan && security != "none") ||
		(typ == TypeHTTP && u.Scheme == "https")
	if tlsOn {
		t := &TLS{
			Enabled:     true,
			SNI:         firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("host")),
			Insecure:    boolQ(q, "allowInsecure", "insecure", "allow_insecure", "skip-cert-verify"),
			Fingerprint: q.Get("fp"),
		}
		if a := q.Get("alpn"); a != "" {
			t.ALPN = strings.Split(a, ",")
		}
		if security == "reality" {
			t.Reality = &Reality{PublicKey: q.Get("pbk"), ShortID: q.Get("sid")}
			if t.Fingerprint == "" {
				t.Fingerprint = "chrome" // REALITY requires uTLS
			}
		}
		n.TLS = t
	}
	return n, nil
}
