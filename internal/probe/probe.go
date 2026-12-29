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
)

// Result is one look.
type Result struct {
	State string
	Took  time.Duration // until the first answer
}

const size = 150_000

var limit = 12 * time.Second

// Prober looks at entries.
type Prober struct {
	Cache string // for the program Xray
	Page  string // gives as many bytes as it is asked for, usually Usual
}

// Usual is a page on the internet that has no other purpose.
const Usual = "http://speed.cloudflare.com/__down"

type dialer func(ctx context.Context, network, address string) (net.Conn, error)

// Online tells whether the page opens without any entry. Otherwise a look says nothing.
func (p Prober) Online(ctx context.Context) bool {
	return p.get(ctx, (&net.Dialer{}).DialContext, "").State == Works
}

// Look comes in with a link or with the text of a file.
func (p Prober) Look(ctx context.Context, text string) Result {
	ctx, cancel := context.WithTimeout(ctx, limit+5*time.Second)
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
		return p.get(ctx, c.DialContext, "")
	case strings.HasPrefix(text, "[Interface]"):
		// A phone asks for names itself, so the address of the page is found out here.
		u, err := url.Parse(p.Page)
		if err != nil {
			return Result{State: Unknown}
		}
		found, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Hostname())
		if err != nil || len(found) == 0 {
			return Result{State: Unknown}
		}
		one, err := phone.Connect(text)
		if err != nil {
			return Result{State: Unknown}
		}
		defer one.Close()
		return p.get(ctx, one.DialContext, found[0].Unmap().String())
	case strings.HasPrefix(text, "vless://"):
		d, stop, err := p.xray(ctx, text)
		if err != nil {
			return Result{State: Unknown}
		}
		defer stop()
		return p.get(ctx, d, "")
	}
	return Result{State: Unknown}
}

// get downloads the page. The address is for those who can not look names up.
func (p Prober) get(ctx context.Context, d dialer, address string) Result {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, to string) (net.Conn, error) {
		if _, port, err := net.SplitHostPort(to); err == nil && address != "" {
			to = net.JoinHostPort(address, port)
		}
		return d(ctx, network, to)
	}}}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Page+"?bytes="+strconv.Itoa(size), nil)
	if err != nil {
		return Result{State: Unknown}
	}
	start := time.Now()
	resp, err := c.Do(r)
	if err != nil {
		return Result{State: Silent}
	}
	defer resp.Body.Close()
	took := time.Since(start)
	if resp.StatusCode != http.StatusOK { // the page has had enough of us, but the way to it works
		return Result{Works, took}
	}
	if n, err := io.Copy(io.Discard, resp.Body); err != nil || n < size {
		return Result{State: Freezes}
	}
	return Result{Works, took}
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
