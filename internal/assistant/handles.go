package assistant

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Handles keep secrets a person pastes into the chat on this computer:
// share links, addresses with a token, keys. The model sees ⟨secret:N⟩;
// when it passes one back in a tool call, Linker puts the value in.

var (
	// Share links of every scheme Linker reads, and other non-web links.
	shareLink = regexp.MustCompile(`\b(?:ss|ssr|vmess|vless|trojan|hysteria2?|hy2|tuic|anytls|wireguard|wg|socks5?|naive\+https?|ssh|http2|mieru|juicity|shadowtls)://[^\s"'<>]+`)
	// Web addresses; kept only when they look like they carry no token.
	webURL = regexp.MustCompile(`\bhttps?://[^\s"'<>]+`)
	// UUIDs (VMess, VLESS and TUIC use them as passwords).
	uuidRe = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	// Long random-looking strings: keys, tokens, passwords.
	tokenRe = regexp.MustCompile(`[A-Za-z0-9+/_=.-]{24,}`)
	// A path segment that looks like a token.
	tokenSegment = regexp.MustCompile(`[A-Za-z0-9_-]{16,}`)
	handleRe     = regexp.MustCompile(`⟨secret:(\d+)⟩`)
)

func handleText(n int) string { return "⟨secret:" + strconv.Itoa(n) + "⟩" }

// Handles maps handle numbers to the values they stand for.
type Handles map[int]string

// add returns the handle for v, making one when v has none yet.
func (h Handles) add(v string) string {
	for n, x := range h {
		if x == v {
			return handleText(n)
		}
	}
	n := len(h) + 1
	h[n] = v
	return handleText(n)
}

// webTokenish says a web address may carry a token: a query, a user
// part, or a path segment that looks random.
func webTokenish(u string) bool {
	rest := u[strings.Index(u, "://")+3:]
	if strings.ContainsAny(rest, "?@#") {
		return true
	}
	for _, seg := range strings.Split(rest, "/")[1:] {
		if tokenSegment.MatchString(seg) && looksRandom(seg) {
			return true
		}
	}
	return false
}

// looksRandom: letters and digits mixed, as keys and tokens are; not a
// long ordinary word or a domain name.
func looksRandom(s string) bool {
	var lower, upper, digit bool
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		}
	}
	n := 0
	for _, b := range []bool{lower, upper, digit} {
		if b {
			n++
		}
	}
	return n >= 2 && digit || n == 3
}

// Mask replaces the secrets in text with handles, adding them to h. It
// returns the text to send and how many handles it used.
func (h Handles) Mask(text string) (string, int) {
	count := 0
	repl := func(v string) string {
		count++
		return h.add(v)
	}
	text = shareLink.ReplaceAllStringFunc(text, repl)
	// Web addresses without a token stay, untouched by the checks below.
	var kept []string
	text = webURL.ReplaceAllStringFunc(text, func(u string) string {
		if webTokenish(u) {
			return repl(u)
		}
		kept = append(kept, u)
		return "\x00" + strconv.Itoa(len(kept)-1) + "\x00"
	})
	text = uuidRe.ReplaceAllStringFunc(text, repl)
	text = tokenRe.ReplaceAllStringFunc(text, func(s string) string {
		if !looksRandom(s) || strings.Count(s, ".") >= 2 {
			return s // a domain name like a.b.example.com
		}
		return repl(s)
	})
	for i, u := range kept {
		text = strings.Replace(text, "\x00"+strconv.Itoa(i)+"\x00", u, 1)
	}
	return text, count
}

// Fill puts the values back for the handles in a tool call's arguments.
// An unknown handle is an error: the model made one up.
func (h Handles) Fill(args map[string]any) error {
	var bad error
	var walk func(v any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case string:
			return handleRe.ReplaceAllStringFunc(x, func(m string) string {
				n, _ := strconv.Atoi(handleRe.FindStringSubmatch(m)[1])
				val, ok := h[n]
				if !ok {
					bad = fmt.Errorf("%s is not a link or key the person gave in this conversation", m)
					return m
				}
				return val
			})
		case []any:
			for i := range x {
				x[i] = walk(x[i])
			}
			return x
		case map[string]any:
			for k := range x {
				x[k] = walk(x[k])
			}
			return x
		}
		return v
	}
	walk(args)
	return bad
}

// seal encrypts the handles with key (32 bytes, hex) for the
// conversation's .secrets file.
func (h Handles) seal(keyHex string) ([]byte, error) {
	gcm, err := handleCipher(keyHex)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func openHandles(keyHex string, b []byte) (Handles, error) {
	gcm, err := handleCipher(keyHex)
	if err != nil {
		return nil, err
	}
	if len(b) < gcm.NonceSize() {
		return nil, errors.New("damaged")
	}
	plain, err := gcm.Open(nil, b[:gcm.NonceSize()], b[gcm.NonceSize():], nil)
	if err != nil {
		return nil, err
	}
	h := Handles{}
	return h, json.Unmarshal(plain, &h)
}

func handleCipher(keyHex string) (cipher.AEAD, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return nil, errors.New("bad key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func newKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
