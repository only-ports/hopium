// Package e2e tries Hopium on a real system with systemd and SSH, see run.sh.
package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/placebo"
	"golang.org/x/net/proxy"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gate"
	"github.com/only-ports/hopium/internal/phone"
	"github.com/only-ports/hopium/internal/probe"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

// This machine, by the network of the test.
const (
	site      = "site.example.com"
	otherSite = "other.example.com"
)

// hooked lets a test do something on the node right before a command.
type hooked struct {
	remote.Machine
	before *func(command string)
}

func (h hooked) Run(ctx context.Context, command string, stdin io.Reader, said func(line string)) (string, error) {
	if *h.before != nil {
		(*h.before)(command)
	}
	return h.Machine.Run(ctx, command, stdin, said)
}

// nodes are the addresses of the servers.
func nodes() []string { return strings.Fields(os.Getenv("HOPIUM_NODES")) }

type world struct {
	*testing.T
	app    *app.App
	out    *bytes.Buffer
	node   remote.Machine
	before func(string)
	xray   string
	here   string // address of this machine
}

func setup(t *testing.T) *world {
	if os.Getenv("HOPIUM_NODES") == "" {
		t.Skip("run.sh starts it")
	}
	address := nodes()[0]
	w := &world{T: t, out: &bytes.Buffer{}, xray: os.Getenv("HOPIUM_XRAY")}
	dir := os.Getenv("HOPIUM_DIR")
	w.app = &app.App{Dir: dir, Cache: filepath.Join(dir, "cache"), In: bufio.NewReader(strings.NewReader("")), Out: w.out, Yes: true, Now: time.Now}
	key, err := remote.ReadKey(filepath.Join(dir, "secrets", "ssh_key"))
	w.ok(err)
	_, err = remote.Connect(t.Context(), "node", "root@"+address+":22", key, "")
	var p *problem.Error
	if !errors.As(err, &p) || p.Code != "host-key-new" {
		t.Fatal(err)
	}
	w.node, err = remote.Connect(t.Context(), "node", "root@"+address+":22", key, p.Values["key"])
	w.ok(err)
	w.app.Connect = func(ctx context.Context, n *fleet.Node) (remote.Machine, error) {
		m, err := remote.Connect(ctx, n.Title(), n.SSH, key, n.HostKey)
		if err != nil {
			return nil, err
		}
		return hooked{m, &w.before}, nil
	}
	c, err := net.Dial("udp", address+":9")
	w.ok(err)
	w.here = c.LocalAddr().(*net.UDPAddr).IP.String()
	return w
}

func (w *world) ok(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

func (w *world) give(x app.NewProfile) {
	w.Helper()
	_, err := w.app.AddProfile(w.Context(), x)
	w.ok(err)
}

func (w *world) run(command string) string {
	w.Helper()
	out, err := w.node.Run(w.Context(), command, nil, nil)
	if err != nil {
		w.Fatal(err)
	}
	return strings.TrimSpace(out)
}

// said returns what the program has printed since the last time.
func (w *world) said() string {
	text := w.out.String()
	w.out.Reset()
	w.Log("\n" + regexp.MustCompile(`(?s)\x1b\[30;107m.*?\x1b\[0m\n`).ReplaceAllString(text, ""))
	return text
}

func (w *world) links(name string) map[string]string {
	w.Helper()
	w.said()
	w.ok(w.app.Link(name, app.Show{}))
	out := map[string]string{}
	for _, line := range strings.Split(w.said(), "\n") {
		if kind, _, ok := strings.Cut(line, "://"); ok {
			if strings.Contains(line, "type=xhttp") {
				kind = "xhttp"
			}
			out[kind], _, _ = strings.Cut(line, "#") // the title changes when an entry comes
		}
	}
	return out
}

// serve is a site with a page and an endless slow download.
func (w *world) serve() {
	mux := http.NewServeMux()
	mux.HandleFunc("/ip", func(rw http.ResponseWriter, r *http.Request) { fmt.Fprint(rw, r.RemoteAddr) })
	mux.HandleFunc("/down", func(rw http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		_, _ = rw.Write(make([]byte, n))
	})
	mux.HandleFunc("/slow", func(rw http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			fmt.Fprintln(rw, "tick")
			rw.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
	})
	ln, err := net.Listen("tcp", ":80")
	w.ok(err)
	go func() { _ = http.Serve(ln, mux) }()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	w.ok(err)
	secure, err := tls.Listen("tcp", ":443", &tls.Config{GetCertificate: placebo.SelfSigned(key, site), NextProtos: []string{"h2", "http/1.1"}})
	w.ok(err)
	go func() { _ = (&http.Server{Handler: mux, ErrorLog: log.New(io.Discard, "", 0)}).Serve(secure) }()
	udp, err := net.ListenPacket("udp", ":5353")
	w.ok(err)
	go func() {
		b := make([]byte, 2000)
		for {
			n, from, err := udp.ReadFrom(b)
			if err != nil {
				return
			}
			_, _ = udp.WriteTo(b[:n], from)
		}
	}()
}

// file returns what a phone gets for AmneziaWG.
func (w *world) file(name string, number int) string {
	w.Helper()
	folder := w.TempDir()
	w.ok(w.app.Link(name, app.Show{Folder: folder}))
	files, _ := filepath.Glob(filepath.Join(folder, "*", fmt.Sprintf("*-%d.conf", number)))
	if len(files) != 1 {
		w.Fatal("files:", files)
	}
	data, err := os.ReadFile(files[0])
	w.ok(err)
	return string(data)
}

// phone turns a tunnel on with the file somebody gets.
func (w *world) phone(name string, number int) dialer {
	w.Helper()
	p, err := phone.Connect(w.file(name, number))
	w.ok(err)
	w.Cleanup(p.Close)
	return p.DialContext
}

type dialer func(ctx context.Context, network, address string) (net.Conn, error)

// open returns the way through a link, like an app does it.
func (w *world) open(link string) dialer {
	w.Helper()
	if strings.HasPrefix(link, "placebo:") {
		l, err := placebo.ParseLink(link)
		w.ok(err)
		c, err := placebo.NewClient(placebo.ClientFrom(l))
		w.ok(err)
		w.Cleanup(func() { c.Close() })
		return c.DialContext
	}
	u, err := url.Parse(link)
	w.ok(err)
	q := u.Query()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	w.ok(err)
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	var serverPort int
	_, err = fmt.Sscan(u.Port(), &serverPort)
	w.ok(err)
	type obj = map[string]any
	stream := obj{"network": "raw", "security": "reality", "realitySettings": obj{"serverName": q.Get("sni"), "fingerprint": q.Get("fp"),
		"publicKey": q.Get("pbk"), "shortId": q.Get("sid")}}
	if q.Get("type") == "xhttp" {
		stream["network"] = "xhttp"
		stream["xhttpSettings"] = obj{"path": q.Get("path"), "mode": q.Get("mode"), "extra": json.RawMessage(q.Get("extra"))}
	}
	config, err := json.Marshal(obj{
		"log":      obj{"loglevel": "warning"},
		"inbounds": []obj{{"listen": "127.0.0.1", "port": port, "protocol": "socks", "settings": obj{"udp": true}}},
		"outbounds": []obj{{"protocol": "vless",
			"settings":       obj{"vnext": []obj{{"address": u.Hostname(), "port": serverPort, "users": []obj{{"id": u.User.Username(), "flow": q.Get("flow"), "encryption": "none"}}}}},
			"streamSettings": stream}},
	})
	w.ok(err)
	path := filepath.Join(w.TempDir(), "client.json")
	w.ok(os.WriteFile(path, config, 0o600))
	cmd := exec.Command(w.xray, "run", "-config", path)
	w.ok(cmd.Start())
	w.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address := fmt.Sprint("127.0.0.1:", port)
	for range 50 {
		if c, err := net.Dial("tcp", address); err == nil {
			c.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	socks, err := proxy.SOCKS5("tcp", address, nil, nil)
	w.ok(err)
	return socks.(proxy.ContextDialer).DialContext
}

func (d dialer) get(ctx context.Context, address string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	c := http.Client{Transport: &http.Transport{DialContext: d, DisableKeepAlives: true}}
	r, _ := http.NewRequestWithContext(ctx, "GET", address, nil)
	resp, err := c.Do(r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return string(data), err
}

func (w *world) works(d dialer, who string) {
	w.Helper()
	ip, err := d.get(w.Context(), "http://"+w.here+"/ip")
	if err != nil || !strings.HasPrefix(ip, nodes()[0]+":") {
		w.Errorf("%s: does not get through the node: %q, %v", who, ip, err)
	}
}

func (w *world) closed(d dialer, who string) {
	w.Helper()
	if ip, err := d.get(w.Context(), "http://"+w.here+"/ip"); err == nil {
		w.Errorf("%s: still gets through: %q", who, ip)
	}
}

// download reads the slow page until the test ends and tells whether it was cut.
func (w *world) download(d dialer) (alive func() error) {
	c := http.Client{Transport: &http.Transport{DialContext: d}}
	resp, err := c.Get("http://" + w.here + "/slow")
	w.ok(err)
	ended := make(chan error, 1)
	ticks := make(chan bool, 100000)
	go func() {
		s := bufio.NewScanner(resp.Body)
		for s.Scan() {
			ticks <- true
		}
		ended <- fmt.Errorf("the download was cut: %v", s.Err())
	}()
	w.Cleanup(func() { resp.Body.Close() })
	return func() error {
		for len(ticks) > 0 {
			<-ticks
		}
		select {
		case err := <-ended:
			return err
		case <-ticks:
			return nil
		case <-time.After(3 * time.Second):
			return errors.New("the download stands still")
		}
	}
}

func (w *world) services() string {
	return w.run("systemctl show -p MainPID --value hopium-node-xray hopium-node-gate | tr '\n' ' '")
}

func (w *world) sums() string {
	return w.run("cd / && find etc/hopium-node usr/local/lib/hopium-node etc/systemd/system/hopium-node* -type f | sort | xargs sha256sum | sha256sum; systemctl is-active hopium-node-xray hopium-node-gate; ls /var/tmp /usr/local/lib | grep -v systemd-private")
}

func TestHopium(t *testing.T) {
	w := setup(t)
	w.serve()
	a, ctx := w.app, t.Context()
	address := nodes()[0]

	id, err := a.AddServer(ctx, app.NewServer{Name: "Warsaw", Address: address, Entries: []app.NewEntry{{Fields: map[string]string{"site": site}}}})
	w.ok(err)
	w.give(app.NewProfile{Name: "Anna"})
	w.ok(a.Apply(ctx, ""))
	w.said()
	w.ok(a.Status(ctx, ""))
	if text := w.said(); !strings.Contains(text, "Warsaw, "+address+": works") || !strings.Contains(text, "Anna") || strings.Contains(text, "Not applied") {
		t.Error("status")
	}
	first := w.links("Anna")
	if len(first) != 1 || first["xhttp"] == "" {
		t.Fatal("a new server does not get XHTTP:", len(first))
	}
	seen, err := a.Look(ctx, id)
	w.ok(err)
	if seen.Trouble != nil || !seen.Plan.Empty() || seen.State.List == nil {
		t.Errorf("a look right after applying: %+v", seen)
	}
	soon, cancel := context.WithTimeout(ctx, 3*time.Second)
	if used, err := a.Arrives(soon, "Anna"); err != nil || used {
		t.Error("nobody has connected yet:", used, err)
	}
	cancel()
	packed := w.open(first["xhttp"])
	w.works(packed, "Anna")
	soon, cancel = context.WithTimeout(ctx, 10*time.Second)
	if used, err := a.Arrives(soon, "Anna"); err != nil || !used {
		t.Error("the phone of Anna is not noticed:", used, err)
	}
	cancel()
	w.ok(a.Plan(ctx, ""))
	if text := w.said(); !strings.Contains(text, "nothing to do") {
		t.Error("a plan right after applying is not empty")
	}

	t.Run("one more entry", func(t *testing.T) {
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: "warsaw", Protocol: "placebo"}))
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: "warsaw", Protocol: "vless", Fields: map[string]string{"site": otherSite}}))
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: "warsaw", Protocol: "amneziawg"}))
		if text := w.said(); !strings.Contains(text, "Placebo on port 443 ") || !strings.Contains(text, "VLESS on port 443 ") || !strings.Contains(text, "AmneziaWG on port 8443 ") {
			t.Error("entries with different sites share a port, HTTP/3 needs the one of UDP:", text)
		}
		if err := a.ApplyPlan(ctx, id, seen.Plan.ID); problem.Code(err) != "plan-old" {
			t.Error("a plan nobody has seen was carried out:", err)
		}
		next, err := a.Look(ctx, id)
		w.ok(err)
		w.ok(a.ApplyPlan(ctx, id, next.Plan.ID))
		w.said()
	})
	t.Run("the panel comes in like a phone", func(t *testing.T) {
		checks, err := a.CheckLinks(id)
		w.ok(err)
		eye := probe.Prober{Cache: a.Cache, Pages: []string{"http://" + w.here + "/down?bytes=200000"}}
		for _, c := range checks {
			if got := eye.Look(ctx, c.Text); got.State != probe.Works || got.NoHTTP3 {
				t.Errorf("%s: %+v", c.Protocol, got)
			}
		}
		if len(checks) != 4 {
			t.Error(checks)
		}
	})
	links := w.links("Anna")
	if links["xhttp"] != first["xhttp"] || links["placebo"] == "" || links["vless"] == "" {
		t.Fatal("the links are wrong")
	}
	anna, fast := w.open(links["vless"]), w.open(links["placebo"])
	w.works(anna, "Anna by VLESS")
	w.works(fast, "Anna by Placebo")
	w.works(packed, "Anna by XHTTP")
	tunnel := w.phone("Anna", 1)
	w.works(tunnel, "Anna by AmneziaWG")
	w.works(w.phone("Anna", 3), "another phone of Anna")

	t.Run("XHTTP needs few connections", func(t *testing.T) {
		for range 10 {
			w.download(packed)
		}
		if n := w.run("ss -Hxn state established | grep -c entry-vless-xhttp"); n != "2" {
			t.Error("ten downloads at once took this many connections:", n)
		}
	})

	t.Run("the services start with the system", func(t *testing.T) {
		if got := w.run("systemctl is-enabled hopium-node-xray hopium-node-gate | sort -u"); got != "enabled" {
			t.Error(got)
		}
	})

	t.Run("a user with sudo is enough", func(t *testing.T) {
		w.run("useradd -m -s /bin/bash admin && echo 'admin ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/admin && cp -r /root/.ssh /home/admin/ && chown -R admin /home/admin/.ssh")
		path := filepath.Join(a.Dir, "hopium.yaml")
		data, err := os.ReadFile(path)
		w.ok(err)
		w.ok(os.WriteFile(path, bytes.Replace(data, []byte("address: "+address), []byte("address: "+address+"\n    ssh: admin@"+address), 1), 0o644))
		w.give(app.NewProfile{Name: "Eva"})
		w.ok(a.RemoveProfile(ctx, "Eva"))
		if text := w.said(); strings.Count(text, "nobody else has noticed") != 2 {
			t.Error(text)
		}
	})

	t.Run("UDP", func(t *testing.T) {
		for name, d := range map[string]dialer{"placebo": fast, "amneziawg": tunnel} {
			c, err := d(ctx, "udp", w.here+":5353")
			w.ok(err)
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			_, err = c.Write([]byte("hello"))
			w.ok(err)
			b := make([]byte, 100)
			if n, err := c.Read(b); err != nil || string(b[:n]) != "hello" {
				t.Errorf("%s: %q, %v", name, b[:n], err)
			}
		}
	})

	t.Run("private addresses are closed", func(t *testing.T) {
		w.run("systemd-run -q --unit=inner sh -c 'while true; do printf \"HTTP/1.0 200 OK\\r\\n\\r\\nsecret\" | nc -l -s 127.0.0.1 -p 8099 -q 1; done'; sleep 1")
		for name, d := range map[string]dialer{"vless": anna, "placebo": fast, "xhttp": packed, "amneziawg": tunnel} {
			if text, err := d.get(ctx, "http://127.0.0.1:8099/"); err == nil {
				t.Errorf("%s: %q", name, text)
			}
		}
		w.run("systemctl stop inner")
	})

	t.Run("people come and go during a download", func(t *testing.T) {
		services := w.services()
		alive := []func() error{w.download(anna), w.download(fast), w.download(packed), w.download(tunnel)}
		w.give(app.NewProfile{Name: "Boris"})
		w.said()
		old := w.links("Boris")
		b1, b2 := w.open(old["vless"]), w.open(old["placebo"])
		w.works(b1, "Boris by VLESS")
		w.works(b2, "Boris by Placebo")
		b3 := w.open(old["xhttp"])
		w.works(b3, "Boris by XHTTP")
		b4 := w.phone("Boris", 2)
		w.works(b4, "Boris by AmneziaWG")
		w.ok(a.ReplaceKeys(ctx, "boris"))
		now := w.links("Boris")
		if now["vless"] == old["vless"] || now["placebo"] == old["placebo"] {
			t.Error("the links are the same")
		}
		w.closed(b1, "the old link of Boris by VLESS")
		w.closed(b2, "the old link of Boris by Placebo")
		w.closed(b3, "the old link of Boris by XHTTP") // its connection is still open
		w.closed(b4, "the old file of Boris")
		b4 = w.phone("Boris", 2)
		w.works(b4, "Boris with a new file")
		b1, b2 = w.open(now["vless"]), w.open(now["placebo"])
		w.works(b1, "Boris with new keys by VLESS")
		w.works(b2, "Boris with new keys by Placebo")
		opened, closing, tunneled := w.download(b1), w.download(b2), w.download(b4)
		w.ok(a.RemoveProfile(ctx, "Boris"))
		w.said()
		// docs/server.md tells people about this difference.
		if err := opened(); err != nil {
			t.Error("an open connection by VLESS used to live on:", err)
		}
		if closing() == nil {
			t.Error("an open connection by Placebo lives on")
		}
		if tunneled() == nil {
			t.Error("an open connection by AmneziaWG lives on")
		}
		w.closed(b1, "removed Boris by VLESS")
		w.closed(b2, "removed Boris by Placebo")
		w.closed(b4, "removed Boris by AmneziaWG")
		for _, f := range alive {
			if err := f(); err != nil {
				t.Error(err)
			}
		}
		if w.services() != services {
			t.Error("a service was restarted")
		}
		w.ok(a.Plan(ctx, ""))
		if text := w.said(); !strings.Contains(text, "nothing to do") {
			t.Error("something is left to do")
		}
	})

	t.Run("a waiting change does not go along", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(a.Dir, "hopium.yaml"))
		w.ok(err)
		w.ok(os.WriteFile(filepath.Join(a.Dir, "hopium.yaml"), bytes.Replace(data, []byte("port: 443"), []byte("port: 9443"), 1), 0o644))
		w.give(app.NewProfile{Name: "Clara"})
		w.said()
		w.works(packed, "Anna")
		w.ok(a.Plan(ctx, ""))
		if text := w.said(); !strings.Contains(text, "it was on port 443") || strings.Contains(text, "Clara") {
			t.Error("the plan is wrong")
		}
		w.ok(a.RemoveProfile(ctx, "Clara"))
		data, err = os.ReadFile(filepath.Join(a.Dir, "hopium.yaml"))
		w.ok(err)
		w.ok(os.WriteFile(filepath.Join(a.Dir, "hopium.yaml"), bytes.Replace(data, []byte("port: 9443"), []byte("port: 443"), 1), 0o644))
		w.said()
	})

	t.Run("access ends", func(t *testing.T) {
		w.give(app.NewProfile{Name: "Dora", Until: time.Now().UTC().Format(time.DateOnly)})
		l := w.links("Dora")
		d1, d2, d3 := w.open(l["vless"]), w.open(l["placebo"]), w.open(l["xhttp"])
		w.works(d3, "Dora by XHTTP")
		d4 := w.phone("Dora", 1)
		w.works(d4, "Dora by AmneziaWG")
		w.works(d1, "Dora by VLESS")
		w.works(d2, "Dora by Placebo")
		midnight := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1).Format(time.RFC3339)
		soon := time.Now().Add(4 * time.Second).UTC().Format(time.RFC3339)
		if got := w.run("grep -c '" + midnight + "' /etc/hopium-node/gate.json"); got == "0" {
			t.Fatal("no end in the config")
		}
		w.run("sed -i 's/" + midnight + "/" + soon + "/' /etc/hopium-node/gate.json && systemctl reload hopium-node-gate")
		time.Sleep(6 * time.Second)
		w.closed(d1, "Dora by VLESS after the end")
		w.closed(d2, "Dora by Placebo after the end")
		w.closed(d3, "Dora by XHTTP after the end")
		w.closed(d4, "Dora by AmneziaWG after the end")
		w.run("systemctl restart hopium-node-xray hopium-node-gate; sleep 2")
		w.closed(d1, "Dora by VLESS after a restart")
		w.closed(d2, "Dora by Placebo after a restart")
		w.closed(d4, "Dora by AmneziaWG after a restart")
		w.works(anna, "Anna after a restart")
		w.works(fast, "Anna by Placebo after a restart")
		w.works(w.phone("Anna", 2), "Anna by AmneziaWG after a restart")
		w.ok(a.RemoveProfile(ctx, "Dora"))
		w.said()
	})

	t.Run("the firewall of the node", func(t *testing.T) {
		w.run("ufw --force enable && ufw allow 22/tcp")
		advised := func() string {
			seen, err := a.Look(ctx, id)
			w.ok(err)
			for _, x := range seen.Advice {
				if x.Code == "advice-firewall" {
					return x.Values["ports"]
				}
			}
			return ""
		}
		if got := advised(); !strings.Contains(got, "8443/udp") {
			t.Error("closed ports are not noticed:", got)
		}
		w.ok(a.Improve(ctx, id, "advice-firewall"))
		if got := advised(); got != "" {
			t.Error("still closed:", got)
		}
		w.works(w.open(links["placebo"]), "Anna through the firewall")
		w.run("ufw --force disable")
	})

	t.Run("a killed Xray comes back", func(t *testing.T) {
		w.run("systemctl kill -s KILL hopium-node-xray; sleep 4")
		w.works(anna, "Anna by VLESS")
		w.works(fast, "Anna by Placebo")
	})

	t.Run("a failed start puts everything back", func(t *testing.T) {
		before := w.sums()
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: "Warsaw", Protocol: "vless", Port: 9444, Fields: map[string]string{"site": site}}))
		w.before = func(command string) {
			if strings.Contains(command, "apply.sh") {
				w.run("systemd-run -q --unit=thief nc -lk -p 9444; sleep 1")
			}
		}
		err := a.Apply(ctx, "")
		w.before = nil
		w.said()
		var p *problem.Error
		if errors.As(err, &p) {
			t.Log(p, p.Values)
		}
		if problem.Code(err) != "apply-returned" {
			t.Error("it did not notice")
		}
		if after := w.sums(); after != before {
			t.Errorf("the node is not as before:\n%s\n%s", before, after)
		}
		w.works(anna, "Anna after a failure")
		w.works(fast, "Anna by Placebo after a failure")
		if err := a.Apply(ctx, ""); problem.Code(err) != "port-taken" || !strings.Contains(err.Error(), "nc") {
			t.Error(err)
		}
		w.run("systemctl stop thief")
		w.dropEntry("9444")
	})

	t.Run("a phone learns about changes by itself", func(t *testing.T) {
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: "Warsaw", Protocol: "placebo", Port: 9445}))
		w.ok(a.Apply(ctx, ""))
		w.said()
		l, err := placebo.ParseLink(links["placebo"])
		w.ok(err)
		file, d := w.file("Anna", 2), w.phone("Anna", 2)
		secret, err := base64.StdEncoding.DecodeString(regexp.MustCompile(`PresharedKey = (\S+)`).FindStringSubmatch(file)[1])
		w.ok(err)
		for name, x := range map[string]struct {
			dialer
			secret []byte
			path   string
		}{"placebo": {w.open(links["placebo"]), l.Key[:], "/list?phone=2"}, "amneziawg": {d, secret, "/list"}} {
			text := x.list(ctx, t, x.path, gate.Proof(x.secret))
			for what, want := range map[string]string{"VLESS": links["vless"], "XHTTP": links["xhttp"], "Placebo": links["placebo"], "the new entry": ":9445?", "the file": strings.TrimSpace(file)} {
				if !strings.Contains(text, want) {
					t.Errorf("%s: the list has no %s", name, what)
				}
			}
			if got := x.list(ctx, t, x.path, gate.Proof(nil)); got != "" {
				t.Errorf("%s: a stranger behind the connection gets a list", name)
			}
		}
		w.dropEntry("9445")
		w.ok(a.Apply(ctx, ""))
		w.said()
		if text := dialer(w.open(links["placebo"])).list(ctx, t, "/list", gate.Proof(l.Key[:])); text == "" || strings.Contains(text, ":9445?") || strings.Contains(text, "PrivateKey") {
			t.Error("the list after an entry is gone")
		}
	})
}

// list asks the gate for the servers of a profile and returns the links in the answer, or nothing.
func (d dialer) list(ctx context.Context, t *testing.T, path, proof string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c := http.Client{Transport: &http.Transport{DialContext: d, DisableKeepAlives: true}}
	r, _ := http.NewRequestWithContext(ctx, "GET", "http://192.0.0.8"+path, nil)
	r.Header.Set("Authorization", "Bearer "+proof)
	resp, err := c.Do(r)
	if err != nil {
		t.Error(err)
		return ""
	}
	defer resp.Body.Close()
	var a gate.Answer
	if json.NewDecoder(resp.Body).Decode(&a) != nil {
		return ""
	}
	var out []string
	for _, s := range a.Servers {
		out = append(out, s.Text)
	}
	return strings.Join(out, "\n")
}

// dropEntry removes the entry with this port by hand.
func (w *world) dropEntry(port string) {
	f, err := fleet.Load(filepath.Join(w.app.Dir, "hopium.yaml"))
	w.ok(err)
	for _, e := range f.Nodes[0].Entries {
		if fmt.Sprint(e.Port) == port {
			w.ok(w.app.RemoveEntry(f.Nodes[0].ID, e.ID))
		}
	}
}

// The last one, after it the node is empty.
func TestRemoval(t *testing.T) {
	w := setup(t)
	w.ok(w.app.RemoveServer(t.Context(), "Warsaw", false))
	w.said()
	left := w.run("ls -d /etc/hopium-node /usr/local/lib/hopium* /run/hopium-node /var/lib/hopium-node /etc/systemd/system/*hopium* /etc/systemd/system/*/*hopium* /var/tmp/hopium* 2> /dev/null; id hopium-node 2> /dev/null; systemctl list-units --all --no-legend 'hopium*'; true")
	if left != "" {
		t.Errorf("something is left:\n%s", left)
	}
}
