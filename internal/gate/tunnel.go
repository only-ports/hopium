package gate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

const (
	nic          = 1
	flowsOfPeer  = 256  // over UDP: they keep datagrams in memory, and one phone must not take all of it
	flowsOfAll   = 4096 // of everybody together
	flowIdle     = 2 * time.Minute
	handshakes   = 1024     // TCP connections that wait for an answer
	usualWindow  = 1 << 20  // of a new TCP connection
	widestWindow = 16 << 20 // enough for 100 MB/s over 150 ms
)

// tunnel is the network behind AmneziaWG. To the device it is an interface with packets. Every connection
// and flow inside goes on through the local Xray under the name of its phone.
type tunnel struct {
	stack  *stack.Stack
	link   *channel.Endpoint
	events chan tun.Event // always silent: the port opens only when the gate starts to serve
	mtu    int
	xray   string
	list   func(c net.Conn, p *peer) // answers a phone that asks for its list
	flows  chan struct{}

	ctx  context.Context
	stop context.CancelFunc
	once sync.Once

	mu  sync.RWMutex
	who map[netip.Addr]*peer
}

func newTunnel(mtu int, xray string) (*tunnel, error) {
	t := &tunnel{mtu: mtu, xray: xray, events: make(chan tun.Event), flows: make(chan struct{}, flowsOfAll), who: map[netip.Addr]*peer{}}
	t.ctx, t.stop = context.WithCancel(context.Background())
	t.link = channel.New(1024, uint32(mtu), "")
	t.stack = stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	sack, moderate, reno := tcpip.TCPSACKEnabled(true), tcpip.TCPModerateReceiveBufferOption(true), tcpip.CongestionControlOption("reno")
	// Reno is faster than cubic here: on a way of 20-100 ms with a few lost packets cubic grows too slowly.
	recovery := tcpip.TCPRecovery(0) // without RACK: in gVisor one lost packet can stop a connection for seconds with it
	receive := tcpip.TCPReceiveBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: usualWindow, Max: widestWindow}
	send := tcpip.TCPSendBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: usualWindow, Max: widestWindow}
	for _, err := range []tcpip.Error{
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &sack),
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &moderate),
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &reno),
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &recovery),
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &receive),
		t.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &send),
		t.stack.CreateNIC(nic, t.link),
		t.stack.SetPromiscuousMode(nic, true), // it answers for every address
		t.stack.SetSpoofing(nic, true),
	} {
		if err != nil {
			t.Close()
			return nil, errors.New(err.String())
		}
	}
	t.stack.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: nic}})
	t.stack.SetTransportProtocolHandler(tcp.ProtocolNumber, tcp.NewForwarder(t.stack, usualWindow, handshakes, t.tcp).HandlePacket)
	t.stack.SetTransportProtocolHandler(udp.ProtocolNumber, udp.NewForwarder(t.stack, t.udp).HandlePacket)
	return t, nil
}

func (t *tunnel) know(p *peer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.who[p.address] = p
}

func (t *tunnel) forget(p *peer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.who[p.address] == p {
		delete(t.who, p.address)
	}
}

// ends returns whose packet it is and where it goes. The device has checked that the address belongs to the key.
func (t *tunnel) ends(id stack.TransportEndpointID) (*peer, string) {
	from, _ := netip.AddrFromSlice(id.RemoteAddress.AsSlice())
	to, _ := netip.AddrFromSlice(id.LocalAddress.AsSlice())
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.who[from], netip.AddrPortFrom(to, id.LocalPort).String()
}

// The device side.

func (t *tunnel) File() *os.File           { return nil }
func (t *tunnel) MTU() (int, error)        { return t.mtu, nil }
func (t *tunnel) Name() (string, error)    { return "hopium", nil }
func (t *tunnel) Events() <-chan tun.Event { return t.events }
func (t *tunnel) BatchSize() int           { return conn.IdealBatchSize }

func (t *tunnel) Close() error {
	t.once.Do(func() {
		t.stop()
		close(t.events)
		t.stack.Close()
	})
	return nil
}

// Read waits for a packet and takes the others that are ready.
func (t *tunnel) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	p := t.link.ReadContext(t.ctx)
	if p == nil {
		return 0, os.ErrClosed
	}
	n := 0
	for {
		size := 0
		for _, part := range p.AsSlices() {
			size += copy(bufs[n][offset+size:], part)
		}
		p.DecRef()
		sizes[n] = size
		if n++; n == len(bufs) {
			return n, nil
		}
		if p = t.link.Read(); p == nil {
			return n, nil
		}
	}
}

func (t *tunnel) Write(bufs [][]byte, offset int) (int, error) {
	for _, b := range bufs {
		if b = b[offset:]; len(b) == 0 || b[0]>>4 != 4 {
			continue // phones have only IPv4 addresses here
		}
		p := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(slices.Clone(b))})
		t.link.InjectInbound(header.IPv4ProtocolNumber, p)
		p.DecRef()
	}
	return len(bufs), nil
}

// The side of the stack.

func (t *tunnel) tcp(r *tcp.ForwarderRequest) {
	p, to := t.ends(r.ID())
	if p == nil {
		r.Complete(true)
		return
	}
	var queue waiter.Queue
	if to == listAddress && t.list != nil {
		end, terr := r.CreateEndpoint(&queue)
		r.Complete(terr != nil)
		if terr == nil {
			t.list(gonet.NewTCPConn(&queue, end), p)
		}
		return
	}
	remote, err := dial(p.ctx, t.xray, p.account, overTCP, to)
	if err != nil {
		r.Complete(true) // refused
		return
	}
	defer remote.Close()
	end, terr := r.CreateEndpoint(&queue)
	r.Complete(terr != nil)
	if terr != nil {
		return
	}
	end.SocketOptions().SetKeepAlive(true)
	local := gonet.NewTCPConn(&queue, end)
	defer local.Close()
	defer context.AfterFunc(p.ctx, func() { end.Abort(); remote.Close() })()

	type half interface {
		io.ReadWriter
		CloseWrite() error
	}
	pipe := func(to, from half) {
		if _, err := io.Copy(to, from); err != nil {
			remote.Close()
			end.Abort()
			return
		}
		_ = to.CloseWrite()
	}
	var both sync.WaitGroup
	both.Go(func() { pipe(remote, local) })
	both.Go(func() { pipe(local, remote) })
	both.Wait()
}

func (t *tunnel) udp(r *udp.ForwarderRequest) bool {
	p, to := t.ends(r.ID())
	if p == nil {
		return true
	}
	if p.flows.Add(1) > flowsOfPeer {
		p.flows.Add(-1)
		return true // lost, as on any busy network
	}
	select {
	case t.flows <- struct{}{}:
	default:
		p.flows.Add(-1)
		return true
	}
	leave := func() { <-t.flows; p.flows.Add(-1) }
	var queue waiter.Queue
	end, terr := r.CreateEndpoint(&queue)
	if terr != nil {
		leave()
		return true
	}
	go func() {
		defer leave()
		t.flow(p, gonet.NewUDPConn(&queue, end), to)
	}()
	return true
}

// flow carries datagrams until nobody sends any.
func (t *tunnel) flow(p *peer, local net.Conn, to string) {
	defer local.Close()
	up, err := dial(p.ctx, t.xray, p.account, overUDP, to)
	if err != nil {
		return
	}
	remote := datagrams{up}
	end := func() { local.Close(); remote.Close() }
	defer end()
	defer context.AfterFunc(p.ctx, end)()
	idle := time.AfterFunc(flowIdle, end)
	defer idle.Stop()
	pipe := func(to io.Writer, from io.Reader) {
		defer end()
		b := make([]byte, 64<<10)
		for {
			n, err := from.Read(b)
			if err != nil {
				return
			}
			idle.Reset(flowIdle)
			// One datagram that did not fit is not the end.
			if _, err := to.Write(b[:n]); errors.Is(err, net.ErrClosed) {
				return
			}
		}
	}
	var both sync.WaitGroup
	both.Go(func() { pipe(remote, local) })
	both.Go(func() { pipe(local, remote) })
	both.Wait()
}
