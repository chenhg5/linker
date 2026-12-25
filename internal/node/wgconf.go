package node

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// FormatWireGuard is a WireGuard .conf file ([Interface] and [Peer]).
const FormatWireGuard = "wireguard"

// amneziaKeys are the [Interface] keys AmneziaWG adds to WireGuard
// (1.0: Jc Jmin Jmax S1 S2 H1-H4; 1.5: I1-I5 J1-J3 Itime; 2.0: S3 S4;
// 3.x: more), lower-cased.
var amneziaKeys = map[string]bool{
	"jc": true, "jmin": true, "jmax": true,
	"s1": true, "s2": true, "s3": true, "s4": true,
	"h1": true, "h2": true, "h3": true, "h4": true,
	"i1": true, "i2": true, "i3": true, "i4": true, "i5": true,
	"j1": true, "j2": true, "j3": true, "itime": true,
}

// looksLikeWireGuardConf is true when the first section of body is
// [Interface], as in a wg-quick or AmneziaWG .conf file.
func looksLikeWireGuardConf(body []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		return strings.EqualFold(line, "[Interface]")
	}
	return false
}

// parseWireGuardConf reads a wg-quick .conf: one line with each [Peer].
// An AmneziaWG file (any obfuscation setting that is not WireGuard's own
// value) is reported as skipped, not read as WireGuard: its server would
// not answer plain WireGuard.
func parseWireGuardConf(body []byte) (*ImportResult, error) {
	type section struct {
		name string
		kv   [][2]string
	}
	var secs []section
	sc := bufio.NewScanner(bytes.NewReader(body))
	for ln := 1; sc.Scan(); ln++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			secs = append(secs, section{name: strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))})
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || len(secs) == 0 {
			return nil, fmt.Errorf("wireguard configuration, line %d: expected key = value", ln)
		}
		secs[len(secs)-1].kv = append(secs[len(secs)-1].kv, [2]string{strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("wireguard configuration: %w", err)
	}

	w := &WireGuard{}
	amnezia := false
	n := &Node{Type: TypeWireGuard, WireGuard: w}
	for _, s := range secs {
		switch s.name {
		case "interface":
			for _, kv := range s.kv {
				k, v := kv[0], kv[1]
				switch {
				case k == "privatekey":
					w.PrivateKey = v
				case k == "address":
					w.LocalAddress = append(w.LocalAddress, splitList(v)...)
				case k == "mtu":
					w.MTU, _ = strconv.Atoi(v)
				case amneziaKeys[k]:
					if amneziaValue(k, v) {
						amnezia = true
					}
				}
				// DNS, ListenPort, Table, PreUp/PostUp...: wg-quick's
				// own settings, not the tunnel's.
			}
		case "peer":
			var p WireGuardPeer
			for _, kv := range s.kv {
				k, v := kv[0], kv[1]
				switch k {
				case "publickey":
					p.PublicKey = v
				case "presharedkey":
					p.PreSharedKey = v
				case "allowedips":
					p.AllowedIPs = append(p.AllowedIPs, splitList(v)...)
				case "endpoint":
					host, port, err := net.SplitHostPort(v)
					if err != nil {
						return nil, fmt.Errorf("wireguard configuration: endpoint %q: %w", v, err)
					}
					p.Server = host
					if p.Port, err = strconv.Atoi(port); err != nil {
						return nil, fmt.Errorf("wireguard configuration: endpoint %q: bad port", v)
					}
				}
			}
			w.Peers = append(w.Peers, p)
		}
	}
	if len(w.Peers) == 0 {
		return nil, fmt.Errorf("wireguard configuration has no [Peer]")
	}
	// The node's server is the first peer with an endpoint; peers at the
	// same place leave theirs empty.
	for _, p := range w.Peers {
		if p.Server != "" {
			n.Server, n.Port = p.Server, p.Port
			break
		}
	}
	if n.Server == "" {
		return nil, fmt.Errorf("wireguard configuration: no [Peer] has an Endpoint")
	}
	for i := range w.Peers {
		if w.Peers[i].Server == n.Server && w.Peers[i].Port == n.Port {
			w.Peers[i].Server, w.Peers[i].Port = "", 0
		}
	}
	label := net.JoinHostPort(n.Server, strconv.Itoa(n.Port))
	res := &ImportResult{Format: FormatWireGuard}
	if amnezia {
		res.Skipped = append(res.Skipped, SkippedItem{
			Item:   label,
			Code:   SkipAmneziaWGConf,
			Reason: "this is an AmneziaWG configuration; Linker can't connect with AmneziaWG yet (plain WireGuard and VLESS lines work)",
		})
		return res, nil
	}
	n.Name = "WireGuard " + label
	if err := n.Validate(); err != nil {
		return nil, fmt.Errorf("wireguard configuration: %w", err)
	}
	res.Nodes = append(res.Nodes, *n)
	return res, nil
}

// amneziaValue is true when an AmneziaWG setting changes the wire format:
// no junk packets or padding, and H1-H4 of 1-4 (WireGuard's own message
// types), are plain WireGuard.
func amneziaValue(k, v string) bool {
	switch k {
	case "jc", "s1", "s2", "s3", "s4":
		return v != "" && v != "0"
	case "jmin", "jmax": // junk sizes: nothing without Jc
		return false
	case "h1", "h2", "h3", "h4":
		return v != "" && v != k[1:]
	}
	return v != "" // I1-I5, J1-J3, Itime: set means used
}
