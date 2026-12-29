package gate

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// link carries the traffic of the local Xray to the next server through Placebo. Xray comes here with SOCKS, inside of
// the machine only and with a password: other programs live here too.
type link struct {
	listen         string
	user, password string
	client         *placebo.Client
}

const mostFlows = 512 // of UDP in one association

func newLink(l gateconfig.Link) (server, error) {
	about, err := placebo.ParseLink(l.Text)
	if err != nil {
		return nil, err
	}
	c, err := placebo.NewClient(placebo.ClientFrom(about))
	return &link{l.Listen, l.User, l.Password, c}, err
}

func (l *link) access([]gateconfig.User, map[string]time.Time) error { return nil }

func (l *link) serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", l.listen)
	if err != nil {
		return err
	}
	defer l.client.Close()
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	go func() { _ = l.client.Warm(ctx) }()
	for {
		c, err := ln.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		go func() {
			defer c.Close()
			if l.talk(ctx, c) != nil {
				_ = c.(*net.TCPConn).SetLinger(0) // the app has to see a break, not an end
			}
		}()
	}
}

var errSocks = errors.New("this is not SOCKS")

// talk reads a request of SOCKS 5 and carries it out.
func (l *link) talk(ctx context.Context, c net.Conn) error {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	read := func(n int) ([]byte, error) { // exactly: what follows belongs to the traffic
		b := make([]byte, n)
		_, err := io.ReadFull(c, b)
		return b, err
	}
	head, err := read(2)
	if err != nil || head[0] != 5 {
		return errSocks
	}
	if _, err := read(int(head[1])); err != nil {
		return err
	}
	if _, err := c.Write([]byte{5, 2}); err != nil { // a login is needed
		return err
	}
	if head, err = read(2); err != nil {
		return err
	}
	user, err := read(int(head[1]))
	if err != nil {
		return err
	}
	if head, err = read(1); err != nil {
		return err
	}
	password, err := read(int(head[0]))
	if err != nil {
		return err
	}
	if string(user) != l.user || string(password) != l.password {
		_, _ = c.Write([]byte{1, 1})
		return errSocks
	}
	if _, err := c.Write([]byte{1, 0}); err != nil {
		return err
	}
	if head, err = read(3); err != nil || head[0] != 5 {
		return errSocks
	}
	target, err := readAddress(c)
	if err != nil {
		return err
	}
	switch head[1] {
	case 1:
		// Before the other side has connected: the first data of the app goes along with the request.
		if _, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
			return err
		}
		_ = c.SetDeadline(time.Time{})
		return l.client.Splice(ctx, c, "tcp", target)
	case 3:
		return l.associate(ctx, c)
	}
	_, err = c.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}

func readAddress(r io.Reader) (string, error) {
	var kind [1]byte
	if _, err := io.ReadFull(r, kind[:]); err != nil {
		return "", err
	}
	size := map[byte]int{1: 4, 4: 16}[kind[0]]
	if kind[0] == 3 {
		var n [1]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return "", err
		}
		size = int(n[0])
	}
	if size == 0 {
		return "", errSocks
	}
	b := make([]byte, size+2)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	host, port := string(b[:size]), strconv.Itoa(int(binary.BigEndian.Uint16(b[size:])))
	if kind[0] != 3 {
		ip, _ := netip.AddrFromSlice(b[:size])
		host = ip.String()
	}
	return net.JoinHostPort(host, port), nil
}

func writeAddress(to []byte, a netip.AddrPort) []byte {
	kind := byte(1)
	if a.Addr().Is6() {
		kind = 4
	}
	return binary.BigEndian.AppendUint16(append(append(to, kind), a.Addr().AsSlice()...), a.Port())
}

// associate carries datagrams until the connection that has asked for it ends.
func (l *link) associate(ctx context.Context, c net.Conn) error {
	host, _, _ := net.SplitHostPort(l.listen)
	pc, err := net.ListenPacket("udp", net.JoinHostPort(host, "0"))
	if err != nil {
		return err
	}
	defer pc.Close()
	if _, err := c.Write(writeAddress([]byte{5, 0, 0}, pc.LocalAddr().(*net.UDPAddr).AddrPort())); err != nil {
		return err
	}
	_ = c.SetDeadline(time.Time{})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer pc.Close()
		_, _ = io.Copy(io.Discard, c)
	}()
	var mu sync.Mutex
	flows := map[string]net.Conn{}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, f := range flows {
			f.Close()
		}
	}()
	b := make([]byte, 64<<10)
	for {
		n, from, err := pc.ReadFrom(b)
		if err != nil {
			return nil // the end
		}
		if n < 4 || b[2] != 0 { // pieces of a datagram are not taken by anybody
			continue
		}
		r := bytes.NewReader(b[3:n])
		target, err := readAddress(r)
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(r)
		mu.Lock()
		flow, isFull := flows[target], len(flows) >= mostFlows
		mu.Unlock()
		if flow == nil {
			if isFull {
				continue
			}
			if flow, err = l.client.DialContext(ctx, "udp", target); err != nil {
				continue
			}
			mu.Lock()
			flows[target] = flow
			mu.Unlock()
			go func() {
				answer(pc, from, flow, target)
				mu.Lock()
				delete(flows, target)
				mu.Unlock()
				flow.Close()
			}()
		}
		_, _ = flow.Write(data)
	}
}

// answer brings datagrams back until the flow ends.
func answer(pc net.PacketConn, to net.Addr, flow net.Conn, target string) {
	head := []byte{0, 0, 0}
	if a, err := netip.ParseAddrPort(target); err == nil {
		head = writeAddress(head, a)
	} else {
		host, port, _ := net.SplitHostPort(target)
		n, _ := strconv.Atoi(port)
		head = binary.BigEndian.AppendUint16(append(append(head, 3, byte(len(host))), host...), uint16(n))
	}
	b := make([]byte, 64<<10)
	size := copy(b, head)
	for {
		n, err := flow.Read(b[size:])
		if err != nil {
			return
		}
		if _, err := pc.WriteTo(b[:size+n], to); err != nil {
			return
		}
	}
}
