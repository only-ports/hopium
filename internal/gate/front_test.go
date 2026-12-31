package gate

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// answers serves a listener with TLS and says who it is. In the end it says it once more, after the client has
// finished its half.
func answers(t *testing.T, ln net.Listener, who string) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config := &tls.Config{GetCertificate: placebo.SelfSigned(key, "www.example.com")}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				s := tls.Server(c, config)
				_, _ = io.WriteString(s, who)
				all, _ := io.ReadAll(s)
				_, _ = io.WriteString(s, strings.Repeat(who, len(all)))
				_ = s.CloseWrite()
			}()
		}
	}()
}

// slow sends the first bytes piece by piece.
type slow struct {
	net.Conn
	sent int
}

func (s *slow) Write(b []byte) (int, error) {
	for i := 0; i < len(b); {
		n := len(b) - i
		if s.sent < 600 {
			n = min(n, 100)
			time.Sleep(5 * time.Millisecond)
		}
		if _, err := s.Conn.Write(b[i : i+n]); err != nil {
			return i, err
		}
		i, s.sent = i+n, s.sent+n
	}
	return len(b), nil
}

func talk(t *testing.T, address, name string, isSlow bool) string {
	t.Helper()
	c, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if isSlow {
		_ = c.(*net.TCPConn).SetNoDelay(true)
		c = &slow{Conn: c}
	}
	s := tls.Client(c, &tls.Config{ServerName: name, InsecureSkipVerify: true})
	if _, err := s.Write(make([]byte, 100_000)); err != nil {
		t.Fatal(name, err)
	}
	if err := s.CloseWrite(); err != nil {
		t.Fatal(name, err)
	}
	all, err := io.ReadAll(s)
	if err != nil {
		t.Fatal(name, err)
	}
	if len(all) != 100_001*len("one") {
		t.Errorf("%s: %d bytes", name, len(all))
	}
	return string(all[:min(len(all), 3)])
}

func TestFront(t *testing.T) {
	folder, err := os.MkdirTemp("", "front") // a socket needs a short path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(folder) })
	open := func(who string) string {
		path := filepath.Join(folder, who)
		ln, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		answers(t, ln, who)
		return path
	}
	names := map[string]string{"one.example.com": open("one"), "two.example.com": open("two"), "off.example.com": filepath.Join(folder, "off")}
	ctx, cancel := context.WithCancel(t.Context())
	start := func(rest string) string {
		ln, err := listen(ctx, 0, &gateconfig.Shared{Names: names, Rest: rest})
		if err != nil {
			t.Fatal(err)
		}
		answers(t, ln, "own")
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		return net.JoinHostPort("127.0.0.1", port)
	}
	with, without := start(""), start(names["two.example.com"])
	for _, c := range []struct{ address, name, want string }{
		{with, "one.example.com", "one"}, {with, "Two.Example.com", "two"}, {with, "other.example.com", "own"}, {with, "", "own"},
		{without, "one.example.com", "one"}, {without, "other.example.com", "two"},
	} {
		for _, isSlow := range []bool{false, true} {
			if got := talk(t, c.address, c.name, isSlow); got != c.want {
				t.Errorf("%q: %s, not %s", c.name, got, c.want)
			}
		}
	}

	// Xray is starting: the client learns at once that there is nobody.
	c, err := tls.Dial("tcp", with, &tls.Config{ServerName: "off.example.com", InsecureSkipVerify: true})
	if err == nil {
		c.Close()
		t.Error("somebody answers instead of an entry that is off")
	}

	// In the end nobody stays, connections to the entries neither.
	c, err = tls.Dial("tcp", with, &tls.Config{ServerName: "one.example.com", InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cancel()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil && os.IsTimeout(err) {
		t.Error("the connection is still there")
	}
}

func TestReadHello(t *testing.T) {
	for text, isWhole := range map[string]bool{"GET / HTTP/1.1\r\n": true, "\x16\x03\x01": false, "\x16\x03\x01\x02\x00\x01\x00": false, "\x00": true} {
		if name, got := readHello([]byte(text)); name != "" || got != isWhole {
			t.Errorf("%q: %q %v", text, name, got)
		}
	}
}
