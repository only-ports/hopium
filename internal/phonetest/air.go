package phonetest

import (
	"math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
)

// Air carries UDP in memory, so that a test opens no port on the machine it runs on.
type Air struct {
	Loss  float64       // the part of packets that never arrive
	Delay time.Duration // one way

	mu   sync.Mutex
	ends map[netip.AddrPort]chan datagram
}

type datagram struct {
	from netip.AddrPort
	data []byte
	due  time.Time
}

type place netip.AddrPort

func (place) ClearSrc()             {}
func (place) SrcToString() string   { return "" }
func (p place) DstToString() string { return netip.AddrPort(p).String() }
func (p place) DstToBytes() []byte  { b, _ := netip.AddrPort(p).MarshalBinary(); return b }
func (p place) DstIP() netip.Addr   { return netip.AddrPort(p).Addr() }
func (place) SrcIP() netip.Addr     { return netip.Addr{} }

type bind struct {
	air  *Air
	at   netip.AddrPort
	stop chan struct{}
	once *sync.Once
}

// Bind returns the way to the air for the machine with this address.
func (a *Air) Bind(at string) conn.Bind { return &bind{air: a, at: netip.MustParseAddrPort(at)} }

func (b *bind) Open(uint16) ([]conn.ReceiveFunc, uint16, error) {
	in, stop := make(chan datagram, 8192), make(chan struct{})
	b.stop, b.once = stop, &sync.Once{}
	b.air.mu.Lock()
	defer b.air.mu.Unlock()
	if b.air.ends == nil {
		b.air.ends = map[netip.AddrPort]chan datagram{}
	}
	b.air.ends[b.at] = in
	return []conn.ReceiveFunc{func(to [][]byte, sizes []int, from []conn.Endpoint) (int, error) {
		select {
		case <-stop:
			return 0, net.ErrClosed
		case d := <-in:
			if wait := time.Until(d.due); wait > 0 {
				time.Sleep(wait)
			}
			sizes[0], from[0] = copy(to[0], d.data), place(d.from)
			return 1, nil
		}
	}}, b.at.Port(), nil
}

func (b *bind) Close() error {
	if b.stop != nil {
		b.once.Do(func() { close(b.stop) })
	}
	return nil
}

func (b *bind) Send(list [][]byte, to conn.Endpoint) error {
	b.air.mu.Lock()
	in := b.air.ends[netip.AddrPort(to.(place))]
	b.air.mu.Unlock()
	for _, data := range list {
		if b.air.Loss > 0 && rand.Float64() < b.air.Loss {
			continue
		}
		d := datagram{b.at, append([]byte{}, data...), time.Now().Add(b.air.Delay)}
		select {
		case in <- d:
		default: // lost
		}
	}
	return nil
}

func (b *bind) ParseEndpoint(s string) (conn.Endpoint, error) {
	at, err := netip.ParseAddrPort(s)
	return place(at), err
}

func (b *bind) SetMark(uint32) error { return nil }
func (b *bind) BatchSize() int       { return 1 }
