package gate

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/phone"
	"github.com/only-ports/hopium/modules"
)

// xrayStand answers instead of Xray. The port of a request says what to do: 7 repeats everything, 9 sends
// without an end, 80 tells who has come and closes.
func xrayStand(t testing.TB) string {
	dir, err := os.MkdirTemp("", "x") // the path of a socket has to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				head := make([]byte, 1+16+1+1+2+1+4)
				if _, err := io.ReadFull(c, head); err != nil {
					return
				}
				_, _ = c.Write([]byte{0, 0})
				switch binary.BigEndian.Uint16(head[19:]) {
				case 7:
					_, _ = io.Copy(struct{ io.Writer }{c}, c)
				case 9:
					for b := make([]byte, 32<<10); err == nil; {
						_, err = c.Write(b)
					}
				case 80:
					fmt.Fprintf(c, "%x to %s", head[1:17], netip.AddrFrom4([4]byte(head[22:])))
				}
			}()
		}
	}()
	return path
}

const home = "203.0.113.10:443"

// site is a server with an entry of AmneziaWG and people.
type site struct {
	testing.TB
	air   *phone.Air
	fleet *fleet.Fleet
	entry *module.Entry
	gate  *amneziaServer
	lists *lists
}

func newSite(t testing.TB) *site {
	f, err := fleet.Parse("hopium.yaml", []byte(`version: 1
nodes:
  one: {address: 203.0.113.10, entries: {a: {protocol: amneziawg, port: 443}}}
routes:
  home: {places: [one], number: 1}
profiles:
  anna: {routes: [home], number: 1}
  boris: {routes: [home], number: 2}
`))
	if err != nil {
		t.Fatal(err)
	}
	mods, err := module.Load(modules.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := &site{TB: t, air: &phone.Air{}, fleet: f, lists: newLists(gateconfig.Config{}, "")}
	if s.entry, err = mods.Bind(keys.Seed{7}, f.Nodes[0], f.Nodes[0].Entries[0]); err != nil {
		t.Fatal(err)
	}
	settings, err := s.entry.Config()
	if err != nil {
		t.Fatal(err)
	}
	if s.gate, err = newAmneziaBy(s.air.Bind(home), gateconfig.Entry{ID: "a", Port: 443, Settings: settings}, xrayStand(t), s.lists); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *site) run() {
	ctx, cancel := context.WithCancel(s.Context())
	done := make(chan error, 1)
	go func() { done <- s.gate.serve(ctx) }()
	s.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			s.Error(err)
		}
	})
}

// users are the people the gate should know.
func (s *site) users(names ...string) []gateconfig.User {
	var out []gateconfig.User
	for _, name := range names {
		u := fleet.Use{Profile: s.fleet.Profile(name), Route: s.fleet.Routes[0]}
		phones, err := s.entry.Users(u)
		if err != nil {
			s.Fatal(err)
		}
		for _, settings := range phones {
			out = append(out, gateconfig.User{Name: u.Name(), Account: account(name), Settings: settings})
		}
	}
	return out
}

func account(name string) string {
	return fmt.Sprintf("%08x-0000-0000-0000-000000000000", map[string]int{"anna": 1, "boris": 2}[name])
}

var machine int
var machines sync.Mutex

func (s *site) phone(name string, number int) *phone.Phone {
	s.Helper()
	file, err := s.entry.Link(fleet.Use{Profile: s.fleet.Profile(name), Route: s.fleet.Routes[0]}, number, "Home")
	if err != nil {
		s.Fatal(err)
	}
	machines.Lock()
	machine++
	at := fmt.Sprintf("198.51.100.%d:5000", machine%250+1)
	machines.Unlock()
	p, err := phone.ConnectBy(s.air.Bind(at), file)
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(p.Close)
	return p
}

// ask tells who the phone is to Xray.
func ask(p *phone.Phone, wait time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	c, err := p.DialContext(ctx, "tcp", "192.0.2.1:80")
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(wait))
	b, err := io.ReadAll(c)
	return string(b), err
}

func works(t testing.TB, p *phone.Phone, name string) {
	t.Helper()
	want := strings.ReplaceAll(account(name), "-", "") + " to 192.0.2.1"
	if got, err := ask(p, 10*time.Second); got != want {
		t.Errorf("%s: %q, %v", name, got, err)
	}
}

func shut(t testing.TB, p *phone.Phone, name string) {
	t.Helper()
	if got, err := ask(p, 1500*time.Millisecond); err == nil {
		t.Errorf("%s still gets through: %q", name, got)
	}
}

func TestAmneziaWG(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		t.Fatal(err)
	}
	s.run()
	one, three := s.phone("anna", 1), s.phone("anna", 3)
	works(t, one, "anna")
	works(t, three, "anna")

	datagram, err := one.DialContext(t.Context(), "udp", "192.0.2.1:7")
	if err != nil {
		t.Fatal(err)
	}
	defer datagram.Close()
	_ = datagram.SetDeadline(time.Now().Add(5 * time.Second))
	for _, text := range []string{"one", "two"} {
		if _, err := datagram.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 100)
		if n, err := datagram.Read(b); err != nil || string(b[:n]) != text {
			t.Errorf("over UDP came %q, %v", b[:n], err)
		}
	}

	// Somebody comes and goes while Anna downloads.
	download, err := one.DialContext(t.Context(), "tcp", "192.0.2.1:9")
	if err != nil {
		t.Fatal(err)
	}
	defer download.Close()
	goesOn := func() error {
		// Little is enough: the network stack is thousands of times slower under the race detector.
		_ = download.SetDeadline(time.Now().Add(10 * time.Second))
		_, err := io.CopyN(io.Discard, download, 64<<10)
		return err
	}
	boris := s.phone("boris", 1)
	shut(t, boris, "boris before he was added")
	if err := s.gate.access(s.users("anna", "boris"), nil); err != nil {
		t.Fatal(err)
	}
	works(t, boris, "boris")
	open, err := boris.DialContext(t.Context(), "tcp", "192.0.2.1:7")
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	if _, err := open.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := goesOn(); err != nil {
		t.Error("the download was cut when somebody came:", err)
	}
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		t.Fatal(err)
	}
	shut(t, boris, "removed boris")
	if err := goesOn(); err != nil {
		t.Error("the download was cut when somebody left:", err)
	}

	// Access ends by itself.
	end := map[string]time.Time{"anna|home": time.Now().Add(time.Second)}
	if err := s.gate.access(s.users("anna"), end); err != nil {
		t.Fatal(err)
	}
	time.Sleep(6200 * time.Millisecond) // it looks at the clock every 5 seconds
	shut(t, one, "anna after the end")
	for i := range 2 { // the first time it is what the phone had already
		_ = download.SetDeadline(time.Now().Add(time.Second))
		if n, _ := io.Copy(io.Discard, download); i == 1 && n > 0 {
			t.Error("the download goes on after the end")
		}
	}
}

// A phone with old keys and one with new ones have different addresses, so nobody gets the traffic of the other.
func TestReplacedKeys(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		t.Fatal(err)
	}
	s.run()
	old := s.phone("anna", 1)
	works(t, old, "anna")
	s.fleet.Profile("anna").Revision++
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		t.Fatal(err)
	}
	fresh := s.phone("anna", 1)
	works(t, fresh, "anna")
	shut(t, old, "the old key")
}

func TestAmneziaWGConfig(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	settings, err := s.entry.Config()
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(map[string]any){
		"key":       func(x map[string]any) { x["private_key"] = "short" },
		"mtu":       func(x map[string]any) { x["mtu"] = 100.0 },
		"parameter": func(x map[string]any) { x["params"].(map[string]any)["Unknown"] = 1 },
	} {
		data, _ := json.Marshal(settings)
		var broken map[string]any
		_ = json.Unmarshal(data, &broken)
		change(broken)
		if _, err := newAmneziaWG(gateconfig.Entry{ID: "a", Port: 443, Settings: broken}, gateconfig.Config{}, nil); err == nil {
			t.Errorf("a wrong %s was taken", name)
		}
	}
	if err := s.gate.access([]gateconfig.User{{Name: "x", Settings: map[string]any{"public_key": "?"}}}, nil); err == nil {
		t.Error("a wrong person was taken")
	}
	s.gate.close()
}

// A phone in a train: every hundredth packet is lost.
// A new config is checked while the old gate still works on the same port.
func TestCheckOnBusyPort(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	defer s.gate.close()
	settings, err := s.entry.Config()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(settings)
	_ = json.Unmarshal(data, &settings)
	busy, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.LocalAddr().(*net.UDPAddr).Port
	for range 200 {
		one, err := newAmneziaWG(gateconfig.Entry{ID: "a", Port: port, Settings: settings}, gateconfig.Config{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		one.(*amneziaServer).close()
	}
}

func TestLoss(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.air.Loss, s.air.Delay = 0.01, 5*time.Millisecond
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		t.Fatal(err)
	}
	s.run()
	c, err := s.phone("anna", 1).DialContext(t.Context(), "tcp", "192.0.2.1:9")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.CopyN(io.Discard, c, 64<<10); err != nil {
		t.Error(err)
	}
}

func BenchmarkAmneziaWG(b *testing.B) {
	s := newSite(b)
	if err := s.gate.access(s.users("anna"), nil); err != nil {
		b.Fatal(err)
	}
	s.run()
	c, err := s.phone("anna", 1).DialContext(b.Context(), "tcp", "192.0.2.1:9")
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	buf := make([]byte, 64<<10)
	b.SetBytes(int64(len(buf)))
	for b.Loop() {
		if _, err := io.ReadFull(c, buf); err != nil {
			b.Fatal(err)
		}
	}
}
