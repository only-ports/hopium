package gate

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	overTCP     = 1
	overUDP     = 2
	dialTimeout = 10 * time.Second
	maxDatagram = 8 << 10       // Xray cuts longer ones in two
	muxHost     = "v1.mux.cool" // to Xray it means many connections in one, past the rules
)

// upstream is a connection through the local Xray. Xray answers with its own
// header only when the first data comes back.
type upstream struct {
	*net.UnixConn
	r       *bufio.Reader
	greeted bool
}

// Socket tells Placebo that it may read from Xray directly: after the header and what has come together with it.
func (u *upstream) Socket() net.Conn {
	if !u.greeted || u.r != nil && u.r.Buffered() > 0 {
		return nil
	}
	u.r = nil
	return u.UnixConn
}

// dial asks the Xray behind a socket to connect a profile to the target. The account is a user of
// VLESS there. SOCKS would do for TCP, but in it Xray does not know whose a datagram is.
func dial(ctx context.Context, socket, account string, command byte, target string) (*upstream, error) {
	head, err := vlessHeader(account, command, target)
	if err != nil {
		return nil, err
	}
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(head); err != nil {
		conn.Close()
		return nil, err
	}
	return &upstream{UnixConn: conn.(*net.UnixConn), r: bufio.NewReaderSize(conn, 32<<10)}, nil
}

func vlessHeader(account string, command byte, target string) ([]byte, error) {
	id, err := hex.DecodeString(strings.ReplaceAll(account, "-", ""))
	if err != nil || len(id) != 16 {
		return nil, errors.New("bad account")
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, err
	}
	out := append([]byte{0}, id...)
	out = append(out, 0, command)
	out = binary.BigEndian.AppendUint16(out, uint16(n))
	if ip, err := netip.ParseAddr(host); err == nil {
		kind := byte(3)
		if ip = ip.Unmap().WithZone(""); ip.Is4() {
			kind = 1
		}
		return append(append(out, kind), ip.AsSlice()...), nil
	}
	if host == "" || len(host) > 255 || strings.EqualFold(strings.TrimSuffix(host, "."), muxHost) {
		return nil, errors.New("bad host name")
	}
	return append(append(out, 2, byte(len(host))), host...), nil
}

func (u *upstream) Read(p []byte) (int, error) {
	if !u.greeted {
		head := make([]byte, 2) // version and the length of what follows
		if _, err := io.ReadFull(u.r, head); err != nil {
			return 0, err
		}
		if _, err := u.r.Discard(int(head[1])); err != nil {
			return 0, err
		}
		u.greeted = true
	}
	if u.r == nil {
		return u.UnixConn.Read(p)
	}
	return u.r.Read(p)
}

// ReadFrom and WriteTo of the connection know nothing about the header.
func (u *upstream) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{u.UnixConn}, r)
}
func (u *upstream) WriteTo(w io.Writer) (int64, error) { return io.Copy(w, struct{ io.Reader }{u}) }

// datagrams keeps the borders of packets in the stream of an upstream.
type datagrams struct{ *upstream }

// Socket hides the one of the upstream: borders have to be found first.
func (d datagrams) Socket() net.Conn { return nil }

func (d datagrams) Write(p []byte) (int, error) {
	if len(p) > maxDatagram {
		return len(p), nil // lost, as on any network
	}
	_, err := d.upstream.Write(append(binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(p)), uint16(len(p))), p...))
	return len(p), err
}

// Read needs room for a whole datagram.
func (d datagrams) Read(p []byte) (int, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(d.upstream, head); err != nil {
		return 0, err
	}
	n := int(binary.BigEndian.Uint16(head))
	if n > len(p) {
		return 0, io.ErrShortBuffer
	}
	return io.ReadFull(d.upstream, p[:n])
}
