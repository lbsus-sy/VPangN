package parser

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/vpangn/vpangn/core/schema"
)

// ExportNodeURI encodes a VPangN NodeConfig back into a standard shareable proxy URI
// compatible with v2rayN, Hiddify, Shadowrocket, Nekoray, and QR scanning.
func ExportNodeURI(n *schema.NodeConfig) (string, error) {
	if n == nil {
		return "", fmt.Errorf("node must not be nil")
	}
	hostPort := net.JoinHostPort(n.Server, strconv.Itoa(n.Port))
	frag := url.QueryEscape(n.Tag)

	switch n.Type {
	case schema.NodeVLESS:
		q := url.Values{}
		q.Set("encryption", "none")
		if n.Auth.Flow != "" {
			q.Set("flow", n.Auth.Flow)
		}
		if n.Transport.Type != "" {
			q.Set("type", n.Transport.Type)
		}
		if n.Transport.Path != "" {
			exportPath := n.Transport.Path
			if n.Transport.Type == schema.TransportWS && n.Transport.MaxEarlyData > 0 && !strings.Contains(exportPath, "ed=") {
				sep := "?"
				if strings.Contains(exportPath, "?") {
					sep = "&"
				}
				exportPath = fmt.Sprintf("%s%sed=%d", exportPath, sep, n.Transport.MaxEarlyData)
			}
			q.Set("path", exportPath)
		}
		if n.Transport.Host != "" {
			q.Set("host", n.Transport.Host)
		}
		if n.Transport.ServiceName != "" {
			q.Set("serviceName", n.Transport.ServiceName)
		}
		applyTLSQuery(q, &n.TLS)
		return fmt.Sprintf("vless://%s@%s?%s#%s", url.PathEscape(n.Auth.UUID), hostPort, q.Encode(), frag), nil

	case schema.NodeVMess:
		payload := map[string]any{
			"v":    "2",
			"ps":   n.Tag,
			"add":  n.Server,
			"port": strconv.Itoa(n.Port),
			"id":   n.Auth.UUID,
			"aid":  strconv.Itoa(n.Auth.AlterID),
			"scy":  defaultStr(n.Auth.Security, "auto"),
			"net":  defaultStr(n.Transport.Type, "tcp"),
			"type": "none",
			"host": n.Transport.Host,
			"path": n.Transport.Path,
			"sni":  n.TLS.ServerName,
			"fp":   n.TLS.UTLSFingerprint,
			"alpn": strings.Join(n.TLS.ALPN, ","),
		}
		if n.TLS.Enabled {
			payload["tls"] = "tls"
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		return "vmess://" + base64.StdEncoding.EncodeToString(raw), nil

	case schema.NodeTrojan:
		q := url.Values{}
		if n.Transport.Type != "" && n.Transport.Type != schema.TransportTCP {
			q.Set("type", n.Transport.Type)
		}
		if n.Transport.Path != "" {
			exportPath := n.Transport.Path
			if n.Transport.Type == schema.TransportWS && n.Transport.MaxEarlyData > 0 && !strings.Contains(exportPath, "ed=") {
				sep := "?"
				if strings.Contains(exportPath, "?") {
					sep = "&"
				}
				exportPath = fmt.Sprintf("%s%sed=%d", exportPath, sep, n.Transport.MaxEarlyData)
			}
			q.Set("path", exportPath)
		}
		if n.Transport.Host != "" {
			q.Set("host", n.Transport.Host)
		}
		if n.Transport.ServiceName != "" {
			q.Set("serviceName", n.Transport.ServiceName)
		}
		applyTLSQuery(q, &n.TLS)
		return fmt.Sprintf("trojan://%s@%s?%s#%s", url.PathEscape(n.Auth.Password), hostPort, q.Encode(), frag), nil

	case schema.NodeShadowsocks:
		creds := base64.RawURLEncoding.EncodeToString([]byte(n.Auth.Method + ":" + n.Auth.Password))
		return fmt.Sprintf("ss://%s@%s#%s", creds, hostPort, frag), nil

	case schema.NodeHysteria2:
		q := url.Values{}
		if n.TLS.ServerName != "" {
			q.Set("sni", n.TLS.ServerName)
		}
		if n.TLS.Insecure {
			q.Set("insecure", "1")
		}
		if n.Auth.ObfsType != "" {
			q.Set("obfs", n.Auth.ObfsType)
			q.Set("obfs-password", n.Auth.ObfsPassword)
		}
		if n.Auth.UpMbps > 0 {
			q.Set("upmbps", strconv.Itoa(n.Auth.UpMbps))
		}
		if n.Auth.DownMbps > 0 {
			q.Set("downmbps", strconv.Itoa(n.Auth.DownMbps))
		}
		return fmt.Sprintf("hysteria2://%s@%s?%s#%s", url.PathEscape(n.Auth.Password), hostPort, q.Encode(), frag), nil

	case schema.NodeTUIC:
		q := url.Values{}
		q.Set("congestion_control", defaultStr(n.Auth.CongestionControl, "bbr"))
		if n.TLS.ServerName != "" {
			q.Set("sni", n.TLS.ServerName)
		}
		if len(n.TLS.ALPN) > 0 {
			q.Set("alpn", strings.Join(n.TLS.ALPN, ","))
		}
		if n.TLS.Insecure {
			q.Set("allow_insecure", "1")
		}
		return fmt.Sprintf("tuic://%s:%s@%s?%s#%s", url.PathEscape(n.Auth.UUID), url.PathEscape(n.Auth.Password), hostPort, q.Encode(), frag), nil

	case schema.NodeWireGuard:
		q := url.Values{}
		q.Set("publickey", n.Auth.WGPublicKey)
		if len(n.Auth.WGLocalAddresses) > 0 {
			q.Set("address", strings.Join(n.Auth.WGLocalAddresses, ","))
		}
		if n.Auth.WGMTU > 0 {
			q.Set("mtu", strconv.Itoa(n.Auth.WGMTU))
		}
		if len(n.Auth.WGReserved) > 0 {
			parts := make([]string, len(n.Auth.WGReserved))
			for i, b := range n.Auth.WGReserved {
				parts[i] = strconv.Itoa(int(b))
			}
			q.Set("reserved", strings.Join(parts, ","))
		}
		return fmt.Sprintf("wireguard://%s@%s?%s#%s", url.QueryEscape(n.Auth.WGPrivateKey), hostPort, q.Encode(), frag), nil

	default:
		return "", fmt.Errorf("URI export not supported for protocol %q", n.Type)
	}
}

func applyTLSQuery(q url.Values, t *schema.NodeTLSConfig) {
	if t == nil || !t.Enabled {
		q.Set("security", "none")
		return
	}
	if t.Reality.Enabled {
		q.Set("security", "reality")
		if t.Reality.PublicKey != "" {
			q.Set("pbk", t.Reality.PublicKey)
		}
		if t.Reality.ShortID != "" {
			q.Set("sid", t.Reality.ShortID)
		}
		if t.Reality.SpiderX != "" {
			q.Set("spx", t.Reality.SpiderX)
		}
	} else {
		q.Set("security", "tls")
	}
	if t.ServerName != "" {
		q.Set("sni", t.ServerName)
	}
	if t.UTLSFingerprint != "" {
		q.Set("fp", t.UTLSFingerprint)
	}
	if len(t.ALPN) > 0 {
		q.Set("alpn", strings.Join(t.ALPN, ","))
	}
	if t.Insecure {
		q.Set("allowInsecure", "1")
	}
}

// GenerateQRCodePNG encodes text (such as a proxy share URI) into a crisp PNG QR image.
func GenerateQRCodePNG(content string, size int) ([]byte, error) {
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("QR content must not be empty")
	}
	if size <= 0 {
		size = 320
	}
	return qrcode.Encode(content, qrcode.Medium, size)
}

// GenerateQRCodeBase64 returns a Base64-encoded PNG QR image for cross-platform WinUI 3 / Android Compose display.
func GenerateQRCodeBase64(content string, size int) (string, error) {
	raw, err := GenerateQRCodePNG(content, size)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}
