// Package probe comes in through an entry like a phone does and downloads a little. An open port proves nothing: some
// networks let a connection begin and then freeze it, and only after some kilobytes.
package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/phone"
	"github.com/only-ports/hopium/internal/programs"
)

// What an entry is like from here.
const (
	Works   = "works"
	Silent  = "silent"  // nothing comes back
	Freezes = "freezes" // it begins and stops
	Unknown = "unknown" // it can not be checked here
	Old     = "old"     // the server answers and speaks another edition of the protocol
)

// Result is one look.
type Result struct {
	State string
	Took  time.Duration // until the first answer

	NoHTTP3 bool // it works, but HTTP/3 does not get through
}

const size = 150_000

var limit = 12 * time.Second

// Prober looks at entries.
type Prober struct {
	Cache string   // for the program Xray
	Pages []string // each is longer than size, usually Usual
}

// Usual are files that every server with Debian or Ubuntu asks for. They are not at Cloudflare and the like: some
// networks freeze those too, and then an entry that works would look blocked.
var Usual = []string{
	"http://deb.debian.org/debian/dists/stable/main/binary-amd64/Packages.xz",
	"http://archive.ubuntu.com/ubuntu/dists/noble/main/binary-amd64/Packages.xz",
}

type dialer func(ctx context.Context, network, address string) (net.Conn, error)

// Online tells whether a page opens without any entry. Otherwise a look says nothing.
func (p Prober) Online(ctx context.Context) bool {
	return p.get(ctx, (&net.Dialer{}).DialContext, false).State == Works
}

// Look comes in with a link or with the text of a file.
func (p Prober) Look(ctx context.Context, text string) Result {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(len(p.Pages))*limit+5*time.Second)
	defer cancel()
	switch {
	case strings.HasPrefix(text, "placebo://"):
		l, err := placebo.ParseLink(text)
		if err != nil {
			return Result{State: Unknown}
		}
		c, err := placebo.NewClient(placebo.ClientFrom(l))
		if err != nil {
			return Result{State: Unknown}
		}
		defer c.Close()
		fast := make(chan bool, 1)
		go func() { fast <- len(l.QUIC) == 0 || HTTP3(ctx, text) }()
		r := p.get(ctx, c.DialContext, false)
		if r.State == Works {
			r.NoHTTP3 = !<-fast
		}
		return r
	case strings.HasPrefix(text, "[Interface]"):
		tunnel, err := phone.Connect(text)
		if err != nil {
			return Result{State: Unknown}
		}
		defer tunnel.Close()
		return p.get(ctx, tunnel.DialContext, true) // a phone asks for names itself
	case strings.HasPrefix(text, "vless://"):
		d, stop, err := p.xray(ctx, text)
		if err != nil {
			return Result{State: Unknown}
		}
		defer stop()
		return p.get(ctx, d, false)
	}
	return Result{State: Unknown}
}

// HTTP3 tells whether a link of Placebo works by HTTP/3 alone.
func HTTP3(ctx context.Context, link string) bool {
	ctx, cancel := context.WithTimeout(ctx, limit/2)
	defer cancel()
	l, err := placebo.ParseLink(link)
	if err != nil {
		return false
	}
	config := placebo.ClientFrom(l)
	config.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "udp" {
			return nil, errors.New("only HTTP/3 is wanted")
		}
		return new(net.Dialer).DialContext(ctx, network, address)
	}
	c, err := placebo.NewClient(config)
	if err != nil {
		return false
	}
	defer c.Close()
	_, err = c.Check(ctx, 10_000)
	return err == nil
}

// get downloads the beginning of the first page that works. Without one it returns what became of the first.
func (p Prober) get(ctx context.Context, d dialer, isByAddress bool) Result {
	first := Result{State: Unknown}
	for i, page := range p.Pages {
		r := one(ctx, d, page, isByAddress)
		if r.State == Works {
			return r
		}
		if i == 0 || first.State == Unknown {
			first = r
		}
	}
	return first
}

// one downloads the beginning of a page. By address is for those who can not look names up.
func one(ctx context.Context, d dialer, page string, isByAddress bool) Result {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	address := ""
	if isByAddress {
		u, err := url.Parse(page)
		if err != nil {
			return Result{State: Unknown}
		}
		found, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Hostname())
		if err != nil || len(found) == 0 {
			return Result{State: Unknown}
		}
		address = found[0].Unmap().String()
	}
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, to string) (net.Conn, error) {
		if _, port, err := net.SplitHostPort(to); err == nil && address != "" {
			to = net.JoinHostPort(address, port)
		}
		return d(ctx, network, to)
	}}}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return Result{State: Unknown}
	}
	start := time.Now()
	resp, err := c.Do(r)
	if placebo.ReasonOf(err) == placebo.ReasonVersion {
		return Result{State: Old}
	}
	if err != nil {
		return Result{State: Silent}
	}
	defer resp.Body.Close()
	took := time.Since(start)
	if resp.StatusCode != http.StatusOK { // the page has had enough of us, but the way to it works
		return Result{State: Works, Took: took}
	}
	if _, err := io.CopyN(io.Discard, resp.Body, size); err != nil {
		return Result{State: Freezes}
	}
	return Result{State: Works, Took: took}
}

// xray starts a client next to the panel. It listens only here and only for a moment.
func (p Prober) xray(ctx context.Context, link string) (dialer, func(), error) {
	if runtime.GOOS != "linux" {
		return nil, nil, errors.New("Xray for servers does not run on this system")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	program := filepath.Join(p.Cache, "xray-"+programs.XrayVersion)
	if _, err := os.Stat(program); err != nil {
		data, err := programs.Xray(ctx, p.Cache, arch)
		if err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(program+".new", data, 0o700); err != nil {
			return nil, nil, err
		}
		if err := os.Rename(program+".new", program); err != nil {
			return nil, nil, err
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	address := ln.Addr().String()
	ln.Close()
	config, err := client(link, address)
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, program, "run", "-config", "stdin:")
	cmd.Stdin = strings.NewReader(string(config))
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	stop := func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
	for range 50 {
		if c, err := net.Dial("tcp", address); err == nil {
			c.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	socks, err := proxy.SOCKS5("tcp", address, nil, nil)
	if err != nil {
		stop()
		return nil, nil, err
	}
	return socks.(proxy.ContextDialer).DialContext, stop, nil
}

// client turns a link of VLESS with REALITY into a config of Xray.
func client(link, listen string) ([]byte, error) {
	type obj = map[string]any
	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return nil, err
	}
	here, err1 := strconv.Atoi(port)
	there, err2 := strconv.Atoi(u.Port())
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	q := u.Query()
	stream := obj{"network": "raw", "security": "reality", "realitySettings": obj{"serverName": q.Get("sni"), "fingerprint": q.Get("fp"),
		"publicKey": q.Get("pbk"), "shortId": q.Get("sid")}}
	switch q.Get("type") {
	case "tcp":
	case "xhttp":
		stream["network"] = "xhttp"
		stream["xhttpSettings"] = obj{"path": q.Get("path"), "mode": q.Get("mode"), "extra": json.RawMessage(q.Get("extra"))}
	default:
		return nil, fmt.Errorf("unknown transport %q", q.Get("type"))
	}
	return json.Marshal(obj{
		"log":      obj{"loglevel": "none"},
		"inbounds": []obj{{"listen": host, "port": here, "protocol": "socks", "settings": obj{"udp": false}}},
		"outbounds": []obj{{"protocol": "vless", "streamSettings": stream, "settings": obj{"vnext": []obj{{"address": u.Hostname(), "port": there,
			"users": []obj{{"id": u.User.Username(), "flow": q.Get("flow"), "encryption": "none"}}}}}}},
	})
}
