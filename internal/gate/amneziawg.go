package gate

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
	"github.com/amnezia-vpn/amneziawg-go/v3/device"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// amneziaServer is AmneziaWG. Packets end in a network stack of the gate itself, so it needs neither a module
// of the kernel nor rights nor rules of a firewall.
type amneziaServer struct {
	device *device.Device
	tunnel *tunnel

	mu     sync.Mutex
	wanted []*peer // everybody from the config
	ends   map[string]time.Time
	known  map[string]*peer // whom the device knows now, by the public key
}

// peer is one phone of a profile.
type peer struct {
	name, account  string
	public, shared string // in hex, as the device wants them
	phone          int    // from 1
	address        netip.Addr

	flows atomic.Int32 // open ones over UDP
	ctx   context.Context
	leave context.CancelFunc // breaks everything it has open
}

func newAmneziaWG(e gateconfig.Entry, c gateconfig.Config, l *lists) (server, error) {
	return newAmneziaBy(conn.NewDefaultBind(), e, c.Xray, l)
}

func newAmneziaBy(network conn.Bind, e gateconfig.Entry, xray string, l *lists) (*amneziaServer, error) {
	private, err := hexKey(e.Settings["private_key"])
	if err != nil {
		return nil, err
	}
	mtu, _ := e.Settings["mtu"].(float64)
	if mtu < 576 || mtu > 1500 {
		return nil, errors.New("the MTU has to be from 576 to 1500")
	}
	params, _ := e.Settings["params"].(map[string]any)
	config, err := deviceConfig(params)
	if err != nil {
		return nil, err
	}
	s := &amneziaServer{known: map[string]*peer{}}
	if s.tunnel, err = newTunnel(int(mtu), xray); err != nil {
		return nil, err
	}
	s.tunnel.list = func(c net.Conn, p *peer) {
		secret, _ := hex.DecodeString(p.shared)
		l.answer(c, asked{entry: e.ID, name: p.name, secret: secret, phone: p.phone})
	}
	s.device = device.NewDevice(s.tunnel, network, device.NewLogger(device.LogLevelError, "amneziawg: "))
	if err := s.device.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=%d\n%s", private, e.Port, config)); err != nil {
		s.device.Close()
		return nil, err
	}
	return s, nil
}

func hexKey(v any) (string, error) {
	s, _ := v.(string)
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return "", errors.New("a key is damaged")
	}
	return hex.EncodeToString(b), nil
}

var wordStart = regexp.MustCompile(`([a-z])([A-Z])`)

// deviceConfig turns parameters with the names of a config file, like RekeyAfterTime, into what the device reads.
func deviceConfig(params map[string]any) (string, error) {
	var b strings.Builder
	for name, v := range params {
		value := fmt.Sprint(v)
		switch {
		case name == "HeaderProtectionKey":
			var err error
			if value, err = hexKey(v); err != nil {
				return "", err
			}
		case value == "on":
			value = "1"
		case value == "off":
			value = "0"
		}
		fmt.Fprintf(&b, "%s=%s\n", strings.ToLower(wordStart.ReplaceAllString(name, "${1}_$2")), value)
	}
	return b.String(), nil
}

func (s *amneziaServer) access(users []gateconfig.User, ends map[string]time.Time) error {
	var wanted []*peer
	phones := map[string]int{}
	for _, u := range users {
		phones[u.Name]++
		p := &peer{name: u.Name, account: u.Account, phone: phones[u.Name]}
		var errs [3]error
		p.public, errs[0] = hexKey(u.Settings["public_key"])
		p.shared, errs[1] = hexKey(u.Settings["shared_key"])
		text, _ := u.Settings["address"].(string)
		p.address, errs[2] = netip.ParseAddr(text)
		if err := errors.Join(errs[:]...); err != nil {
			return fmt.Errorf("%s: %w", u.Name, err)
		}
		wanted = append(wanted, p)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wanted, s.ends = wanted, ends
	return s.refresh(time.Now())
}

// refresh brings the wanted people whose access has not ended into the device. It touches nobody else.
func (s *amneziaServer) refresh(now time.Time) error {
	stay := map[string]*peer{}
	var fresh []*peer
	for _, p := range s.wanted {
		if ended(s.ends, p.name, now) {
			continue
		}
		if old := s.known[p.public]; old != nil && old.same(p) {
			stay[p.public] = old
		} else {
			fresh = append(fresh, p)
		}
	}
	for public, p := range s.known {
		if stay[public] == p {
			continue
		}
		if err := s.device.IpcSet("public_key=" + public + "\nremove=true\n"); err != nil {
			return err
		}
		s.tunnel.forget(p)
		p.leave()
		delete(s.known, public)
	}
	for _, p := range fresh {
		p.ctx, p.leave = context.WithCancel(context.Background())
		s.tunnel.know(p) // first, its packets may come at once
		if err := s.device.IpcSet(fmt.Sprintf("public_key=%s\npreshared_key=%s\nreplace_allowed_ips=true\nallowed_ip=%s/32\n",
			p.public, p.shared, p.address)); err != nil {
			s.tunnel.forget(p)
			p.leave()
			return err
		}
		s.known[p.public] = p
	}
	return nil
}

func (p *peer) same(o *peer) bool {
	return p.name == o.name && p.account == o.account && p.shared == o.shared && p.address == o.address && p.phone == o.phone
}

// next tells how long nobody's access ends. The clock of a machine may jump, so it is never long.
func (s *amneziaServer) next(now time.Time) time.Duration {
	wait := time.Minute
	for _, at := range s.ends {
		if left := at.Sub(now); left > 0 {
			wait = min(wait, left)
		}
	}
	return max(wait, 100*time.Millisecond)
}

func (s *amneziaServer) serve(ctx context.Context) error {
	defer s.close()
	if err := s.device.Up(); err != nil {
		return err
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.device.Wait():
			return errors.New("the tunnel has stopped")
		case <-timer.C:
			s.mu.Lock()
			now := time.Now()
			if err := s.refresh(now); err != nil {
				log.Println("access that has ended may still work:", err)
			}
			// A new list may bring an earlier end than the one it waits for.
			timer.Reset(min(s.next(now), 5*time.Second))
			s.mu.Unlock()
		}
	}
}

func (s *amneziaServer) close() {
	s.device.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.known {
		p.leave()
	}
}
