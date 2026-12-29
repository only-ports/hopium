// Package phone plays a phone with AmneziaWG: it reads the file somebody gets and connects with nothing else. The panel
// looks this way whether an entry works, and so do the tests.
package phone

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
	"github.com/amnezia-vpn/amneziawg-go/v3/device"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
)

// Phone is a connected phone.
type Phone struct {
	net    *netstack.Net
	device *device.Device
}

var wordStart = regexp.MustCompile(`([a-z])([A-Z])`)

// Connect reads a file and turns the tunnel on.
func Connect(file string) (*Phone, error) { return ConnectBy(conn.NewDefaultBind(), file) }

// ConnectBy does it over another network.
func ConnectBy(by conn.Bind, file string) (*Phone, error) {
	about, server := map[string]string{}, map[string]string{}
	now := about
	for line := range strings.Lines(file) {
		line = strings.TrimSpace(line)
		if line == "[Peer]" {
			now = server
		}
		if name, value, ok := strings.Cut(line, " = "); ok {
			now[name] = value
		}
	}
	var b strings.Builder
	for _, part := range []map[string]string{about, server} {
		for name, value := range part {
			switch name {
			case "Address", "DNS", "MTU", "PublicKey", "PresharedKey", "Endpoint", "AllowedIPs", "PersistentKeepalive":
				continue
			case "PrivateKey", "HeaderProtectionKey":
				value = inHex(value)
			case "RandomTrailers":
				value = map[string]string{"on": "1", "off": "0"}[value]
			}
			fmt.Fprintf(&b, "%s=%s\n", strings.ToLower(wordStart.ReplaceAllString(name, "${1}_$2")), value)
		}
	}
	fmt.Fprintf(&b, "public_key=%s\npreshared_key=%s\nendpoint=%s\nallowed_ip=0.0.0.0/0\npersistent_keepalive_interval=%s\n",
		inHex(server["PublicKey"]), inHex(server["PresharedKey"]), server["Endpoint"], server["PersistentKeepalive"])
	address, err := netip.ParsePrefix(about["Address"])
	if err != nil {
		return nil, err
	}
	mtu, err := strconv.Atoi(about["MTU"])
	if err != nil {
		return nil, err
	}
	tun, stack, err := netstack.CreateNetTUN([]netip.Addr{address.Addr()}, nil, mtu)
	if err != nil {
		return nil, err
	}
	p := &Phone{stack, device.NewDevice(tun, by, device.NewLogger(device.LogLevelSilent, ""))}
	if err := p.device.IpcSet(b.String()); err != nil {
		return nil, err
	}
	return p, p.device.Up()
}

func inHex(key string) string {
	b, _ := base64.StdEncoding.DecodeString(key)
	return fmt.Sprintf("%x", b)
}

// DialContext opens a connection through the tunnel. The address has no name in it: a phone asks for names itself.
func (p *Phone) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	to, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, err
	}
	if network == "udp" {
		return p.net.DialUDPAddrPort(netip.AddrPort{}, to)
	}
	return p.net.DialContextTCPAddrPort(ctx, to)
}

// Shaken tells when the server has answered the last time, or zero.
func (p *Phone) Shaken() time.Time {
	text, _ := p.device.IpcGet()
	_, text, _ = strings.Cut(text, "last_handshake_time_sec=")
	line, _, _ := strings.Cut(text, "\n")
	if n, _ := strconv.ParseInt(line, 10, 64); n > 0 {
		return time.Unix(n, 0)
	}
	return time.Time{}
}

// Close turns the tunnel off.
func (p *Phone) Close() { _ = p.device.Down() }
