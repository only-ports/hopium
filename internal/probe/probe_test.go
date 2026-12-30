package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/only-ports/placebo"
)

func TestGet(t *testing.T) {
	limit = 500 * time.Millisecond
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		if r.URL.Path == "/stop" {
			_, _ = w.Write(make([]byte, n/2))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(make([]byte, n))
	}))
	defer s.Close()
	usual := (&net.Dialer{}).DialContext
	much := "?bytes=" + strconv.Itoa(size)
	closed := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no answer") }
	hangs := func(ctx context.Context, _, _ string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }
	for _, c := range []struct {
		name, path string
		by         dialer
		want       string
	}{{"works", "/", usual, Works}, {"stops", "/stop", usual, Freezes}, {"closed", "/", closed, Silent}, {"hangs", "/", hangs, Silent}} {
		if got := (Prober{Pages: []string{s.URL + c.path + much}}).get(t.Context(), c.by, false); got.State != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	// A page that is frozen by itself says nothing about the entry.
	two := Prober{Pages: []string{s.URL + "/stop" + much, s.URL + "/" + much}}
	if got := two.get(t.Context(), usual, true); got.State != Works || !two.Online(t.Context()) {
		t.Errorf("the second page: %+v", got)
	}
	if got := two.Look(t.Context(), "nothing"); got.State != Unknown {
		t.Error(got)
	}
}

func TestClient(t *testing.T) {
	if _, err := client("vless://id@203.0.113.1:443?type=xhttp&extra=%7B%7D&security=reality&sni=a&pbk=b&sid=c", "127.0.0.1:1080"); err != nil {
		t.Error(err)
	}
	if _, err := client("vless://id@203.0.113.1:443?type=ws", "127.0.0.1:1080"); err == nil {
		t.Error("an unknown transport")
	}
}

// An entry of Placebo works without HTTP/3 too, and the owner has to learn that it does not get through.
func TestHTTP3(t *testing.T) {
	limit = 4 * time.Second
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, size)) }))
	defer page.Close()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := placebo.NewKey()
	s, err := placebo.NewServer(placebo.ServerConfig{TLS: &tls.Config{GetCertificate: placebo.SelfSigned(private, "www.example.org")},
		Access: []placebo.Access{{Name: "check", Key: key}}, Dial: func(ctx context.Context, _, network, address string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, address)
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	open, err1 := net.ListenPacket("udp", "127.0.0.1:0")
	silent, err2 := net.ListenPacket("udp", "127.0.0.1:0") // takes everything and says nothing, like a firewall
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() { _ = s.Serve(ln) }()
	go func() { _ = s.ServeQUIC(open) }()
	pin, err := placebo.PinOfKey(private)
	if err != nil {
		t.Fatal(err)
	}
	link := func(fast ...string) string {
		return placebo.Link{Addresses: []string{ln.Addr().String()}, QUIC: fast, Name: "www.example.org", Key: key, Pin: pin}.String()
	}
	p := Prober{Pages: []string{page.URL}}
	for name, c := range map[string]struct {
		link   string
		noFast bool
	}{"open": {link(open.LocalAddr().String()), false}, "silent": {link(silent.LocalAddr().String()), true}, "not wanted": {link(), false}} {
		if got := p.Look(t.Context(), c.link); got.State != Works || got.NoHTTP3 != c.noFast {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if HTTP3(t.Context(), link()) {
		t.Error("HTTP/3 works without an address for it")
	}
}
