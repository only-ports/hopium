package gate

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// helloWithin is how long a client may take to say whom it wants. After that it gets the entry for everybody.
const helloWithin = 10 * time.Second

// front stands on a port that belongs to several entries. A client names a site at the very beginning of TLS, and that
// tells which of them it wants. The front only looks at these bytes and leaves them where they are, so a connection
// reaches its entry untouched. As a listener it hands out what belongs to the entry of the gate.
type front struct {
	net.Listener
	shared gateconfig.Shared
	mine   chan net.Conn
	over   chan struct{}
	err    error // why it is over
}

// listen opens a port. With shared it lets the other entries have their clients.
func listen(ctx context.Context, port int, shared *gateconfig.Shared) (net.Listener, error) {
	ln, err := placebo.ListenTCP(ctx, fmt.Sprint(":", port))
	if err != nil || shared == nil {
		return ln, err
	}
	f := &front{Listener: ln, shared: *shared, mine: make(chan net.Conn), over: make(chan struct{})}
	go f.run(ctx)
	return f, nil
}

func (f *front) run(ctx context.Context) {
	defer close(f.over)
	for {
		c, err := f.Listener.Accept()
		if passing, ok := errors.AsType[interface {
			error
			Temporary() bool
		}](err); ok && passing.Temporary() { // too many open files, for example
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err != nil {
			f.err = err
			return
		}
		go f.sort(ctx, c)
	}
}

func (f *front) Accept() (net.Conn, error) {
	select {
	case c := <-f.mine:
		return c, nil
	case <-f.over:
		return nil, f.err
	}
}

func (f *front) sort(ctx context.Context, c net.Conn) {
	socket, ok := f.shared.Names[strings.ToLower(nameOf(c))]
	if !ok {
		socket = f.shared.Rest
	}
	if socket != "" {
		pass(ctx, c, socket)
		return
	}
	select {
	case f.mine <- c:
	case <-f.over:
		c.Close()
	}
}

// longestHello is more than any browser sends.
const longestHello = 16 << 10

var hellos = sync.Pool{New: func() any { return new([longestHello]byte) }}

// nameOf returns the site that a client asks for, or nothing. All that has come stays in the socket.
func nameOf(c net.Conn) (name string) {
	t, ok := c.(syscall.Conn)
	if !ok {
		return ""
	}
	raw, err := t.SyscallConn()
	if err != nil {
		return ""
	}
	_ = c.SetReadDeadline(time.Now().Add(helloWithin))
	defer c.SetReadDeadline(time.Time{})
	_ = raw.Read(func(fd uintptr) bool {
		b := hellos.Get().(*[longestHello]byte)
		defer hellos.Put(b)
		n, _, err := syscall.Recvfrom(int(fd), b[:], syscall.MSG_PEEK|syscall.MSG_DONTWAIT)
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EINTR) {
			return false
		}
		if err != nil || n <= 0 {
			return true
		}
		var isWhole bool
		name, isWhole = readHello(b[:n])
		return isWhole || n == len(b)
	})
	return name
}

var errSeen = errors.New("the name is known")

// readHello finds the name in the first bytes of a client. It is not whole when more has to come.
func readHello(b []byte) (name string, isWhole bool) {
	if len(b) > 0 && b[0] != 0x16 { // not TLS
		return "", true
	}
	seen := false
	err := tls.Server(said{Reader: bytes.NewReader(b)}, &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		name, seen = h.ServerName, true
		return nil, errSeen
	}}).Handshake()
	return name, seen || !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF)
}

// said is a connection that has only what a client has said so far.
type said struct {
	net.Conn
	io.Reader
}

func (s said) Read(b []byte) (int, error)     { return s.Reader.Read(b) }
func (said) Write(b []byte) (int, error)      { return len(b), nil }
func (said) SetDeadline(time.Time) error      { return nil }
func (said) SetWriteDeadline(time.Time) error { return nil }
func (said) Close() error                     { return nil }

var buffers = sync.Pool{New: func() any { return new([32 << 10]byte) }}

// halfCloser is what TCP and unix sockets can do both.
type halfCloser interface {
	net.Conn
	CloseWrite() error
}

// pass connects a client with an entry of the local Xray until both have said everything.
func pass(ctx context.Context, c net.Conn, socket string) {
	defer c.Close()
	x, err := new(net.Dialer).DialContext(ctx, "unix", socket)
	if err != nil {
		return // Xray is starting
	}
	defer x.Close()
	end := func() { c.Close(); x.Close() }
	defer context.AfterFunc(ctx, end)()
	carry := func(to, from net.Conn) {
		b := buffers.Get().(*[32 << 10]byte)
		defer buffers.Put(b)
		// Without the usual shortcut through the kernel: every connection would hold two pipes, and their number is
		// limited for the gate and Xray together.
		if _, err := io.CopyBuffer(struct{ io.Writer }{to}, struct{ io.Reader }{from}, b[:]); err != nil {
			end()
			return
		}
		_ = to.(halfCloser).CloseWrite()
	}
	var wait sync.WaitGroup
	wait.Go(func() { carry(x, c) })
	carry(c, x)
	wait.Wait()
}

// frontServer is a port that has only entries of Xray.
type frontServer struct{ shared gateconfig.Shared }

func (s frontServer) serve(ctx context.Context) error {
	ln, err := listen(ctx, s.shared.Port, &s.shared)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	_, err = ln.Accept() // nothing is for the gate itself, so this waits for the end
	return err
}

func (frontServer) access([]gateconfig.User, map[string]time.Time) error { return nil }
