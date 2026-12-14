package inbound

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
)

const VMessWebSocketPath = "/om-ws"
const SS2022Method = "2022-blake3-aes-128-gcm"

var BuiltinSNIDomains = []string{
	"www.microsoft.com", "www.apple.com", "itunes.apple.com", "dl.google.com",
	"aws.amazon.com", "www.cloudflare.com", "www.yahoo.com", "www.nvidia.com",
	"www.oracle.com", "cdn.jsdelivr.net", "www.amazon.com", "www.sony.com",
}

func validX25519Pair(priv, pub string) bool {
	if priv == "" || pub == "" {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(priv)
	if err != nil {
		return false
	}
	k, err := ecdh.X25519().NewPrivateKey(raw)
	return err == nil && base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()) == pub
}

func GenerateX25519Keypair() (string, string, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()), base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

func formatUUID(b []byte) string {
	b[6], b[8] = (b[6]&0x0f)|0x40, (b[8]&0x3f)|0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func GenerateUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return formatUUID(b[:])
}

func RandomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func RandomSS2022Password() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return base64.StdEncoding.EncodeToString(b[:])
}

func RandomToken(prefix string, nBytes int) string { return prefix + RandomHex(nBytes) }

func RandomSNI() string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return BuiltinSNIDomains[int(binary.BigEndian.Uint16(b[:]))%len(BuiltinSNIDomains)]
}

func RandomFreePort(usedPorts map[int]bool) int {
	for i := 0; i < 128; i++ {
		var b [2]byte
		_, _ = rand.Read(b[:])
		if p := 10000 + int(binary.BigEndian.Uint16(b[:]))%50000; !usedPorts[p] {
			return p
		}
	}
	return 44300
}

// HTTP Basic separates login and password with a colon. Encode identifiers for that protocol.
func SubscriptionLogin(protocol, id string) string {
	if protocol == "http" {
		return "om_" + base64.RawURLEncoding.EncodeToString([]byte(id))
	}
	return "sub:" + id
}

func DeriveSubUUID(subToken, nodeID string) string {
	sum := sha256.Sum256([]byte("openmili-sub-uuid:" + subToken + ":" + nodeID))
	return formatUUID(sum[:])
}

func DeriveSubPassword(subToken, nodeID string, port int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("openmili-sub-pass:%s:%s:%d", subToken, nodeID, port)))
	return "om_" + hex.EncodeToString(sum[:8])
}

func DeriveSubSS2022Password(subToken, nodeID string) string {
	sum := sha256.Sum256([]byte("openmili-sub-ss2022:" + subToken + ":" + nodeID))
	return base64.StdEncoding.EncodeToString(sum[:16])
}

// SS2022ServerKey derives an independent identity key for multi-user mode.
func SS2022ServerKey(nodePSK string) string {
	sum := sha256.Sum256([]byte("openmili-ss2022-server:" + nodePSK))
	return base64.StdEncoding.EncodeToString(sum[:16])
}

func NodeShareCredentials(node model.ProxyNode, subs []model.Subscription) model.NodeCredentials {
	credentials := node.Credentials
	if node.Protocol == "shadowsocks-2022" {
		for _, sub := range subs {
			if sub.Enabled && slices.Contains(sub.NodeIds, node.ID) {
				credentials.Password = SS2022ServerKey(credentials.Password) + ":" + credentials.Password
				break
			}
		}
	}
	return credentials
}

func FormatHostPort(host string, port int) string {
	clean := strings.Trim(strings.TrimSpace(host), "[]")
	if strings.Contains(clean, ":") {
		return fmt.Sprintf("[%s]:%d", clean, port)
	}
	return fmt.Sprintf("%s:%d", clean, port)
}

func fallback(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func BuildShareURI(hostAddr, protocol string, port int, remark string, creds model.NodeCredentials) string {
	if remark == "" {
		remark = fmt.Sprintf("%s-%d", protocol, port)
	}
	label, hp, rawHost := url.QueryEscape(remark), FormatHostPort(hostAddr, port), strings.Trim(strings.TrimSpace(hostAddr), "[]")
	switch protocol {
	case "vless-reality":
		return fmt.Sprintf("vless://%s@%s?encryption=none&flow=xtls-rprx-vision&security=reality&sni=%s&fp=%s&pbk=%s&sid=%s&type=tcp#%s",
			creds.UUID, hp, url.QueryEscape(fallback(creds.SNI, "www.microsoft.com")), url.QueryEscape(fallback(creds.Fingerprint, "chrome")),
			url.QueryEscape(creds.PublicKey), url.QueryEscape(fallback(creds.ShortID, "a7f39c12")), label)
	case "hysteria2":
		return fmt.Sprintf("hysteria2://%s@%s/?sni=%s&alpn=h3#%s", url.User(creds.Password).String(), hp, url.QueryEscape(fallback(creds.SNI, "www.apple.com")), label)
	case "trojan":
		return fmt.Sprintf("trojan://%s@%s?security=tls&sni=%s#%s", url.User(creds.Password).String(), hp, url.QueryEscape(fallback(creds.SNI, "www.cloudflare.com")), label)
	case "vmess":
		payload, _ := json.Marshal(map[string]any{"v": "2", "ps": remark, "add": rawHost, "port": port, "id": creds.UUID, "aid": "0", "net": "ws", "path": VMessWebSocketPath, "tls": "tls", "sni": fallback(creds.SNI, "www.cloudflare.com")})
		return "vmess://" + base64.StdEncoding.EncodeToString(payload)
	case "shadowsocks-2022":
		return fmt.Sprintf("ss://%s@%s#%s", url.UserPassword(SS2022Method, creds.Password).String(), hp, label)
	case "socks5", "http":
		if creds.AuthEnabled && creds.Username != "" {
			return fmt.Sprintf("%s://%s@%s", protocol, url.UserPassword(creds.Username, creds.Password).String(), hp)
		}
		return fmt.Sprintf("%s://%s", protocol, hp)
	default:
		return fmt.Sprintf("%s://%s", protocol, hp)
	}
}

func FillNodeDefaults(node *model.ProxyNode, shareHost string, usedPorts map[int]bool) error {
	node.Protocol = fallback(node.Protocol, "vless-reality")
	node.IPStack = fallback(node.IPStack, "dual")
	if node.IPStack == "v4" {
		node.Listen = "0.0.0.0"
	} else {
		node.Listen = "::"
	}
	if node.Port < 1 || node.Port > 65535 {
		node.Port = RandomFreePort(usedPorts)
	}
	node.OutboundTag = fallback(node.OutboundTag, "direct")
	if node.RuleIds == nil {
		node.RuleIds = []string{}
	}
	prefix := strings.Split(node.Protocol, "-")[0]
	node.Tag = fallback(node.Tag, fmt.Sprintf("%s-%d", prefix, node.Port))
	node.Remark = fallback(node.Remark, fmt.Sprintf("%s-%d", strings.ToUpper(prefix), node.Port))

	c := &node.Credentials
	switch node.Protocol {
	case "vless-reality":
		c.UUID = fallback(c.UUID, GenerateUUIDv4())
		if !validX25519Pair(c.PrivateKey, c.PublicKey) {
			priv, pub, err := GenerateX25519Keypair()
			if err != nil {
				return err
			}
			c.PrivateKey, c.PublicKey = priv, pub
		}
		c.ShortID, c.SNI, c.Fingerprint, c.Transport = fallback(c.ShortID, RandomHex(4)), fallback(c.SNI, "www.microsoft.com"), fallback(c.Fingerprint, "chrome"), fallback(c.Transport, "TCP · Vision")
		c.Username, c.Password, c.AuthEnabled = "", "", false
	case "hysteria2", "trojan":
		c.Password, c.SNI = fallback(c.Password, RandomToken("om_pass_", 8)), fallback(c.SNI, "www.apple.com")
		if node.Protocol == "hysteria2" {
			c.Transport = fallback(c.Transport, "UDP · QUIC")
		} else {
			c.Transport = fallback(c.Transport, "TCP · TLS 1.3")
		}
		c.UUID, c.PublicKey, c.PrivateKey, c.ShortID, c.Username, c.AuthEnabled = "", "", "", "", "", false
	case "vmess":
		c.UUID, c.SNI, c.Transport = fallback(c.UUID, GenerateUUIDv4()), fallback(c.SNI, "www.cloudflare.com"), fallback(c.Transport, "WebSocket · TLS")
		c.Password, c.PublicKey, c.PrivateKey, c.ShortID, c.Username, c.AuthEnabled = "", "", "", "", "", false
	case "shadowsocks-2022":
		if raw, err := base64.StdEncoding.DecodeString(c.Password); err != nil || len(raw) != 16 {
			c.Password = RandomSS2022Password()
		}
		c.Transport = fallback(c.Transport, "2022-blake3-aes-128-gcm")
		c.UUID, c.PublicKey, c.PrivateKey, c.ShortID, c.SNI, c.Username, c.AuthEnabled = "", "", "", "", "", "", false
	case "socks5", "http":
		if c.AuthEnabled {
			c.Username, c.Password = fallback(c.Username, "om_"+RandomHex(3)), fallback(c.Password, RandomHex(6))
		}
		if node.Protocol == "socks5" {
			c.Transport = fallback(c.Transport, "TCP + UDP")
		} else {
			c.Transport = fallback(c.Transport, "HTTP / CONNECT")
		}
		c.UUID, c.PublicKey, c.PrivateKey, c.ShortID, c.SNI = "", "", "", "", ""
	}
	node.ShareURI = BuildShareURI(fallback(shareHost, "127.0.0.1"), node.Protocol, node.Port, node.Remark, node.Credentials)
	return nil
}
