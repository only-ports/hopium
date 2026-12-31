// Package demo has made-up servers. The panel works with them like with real ones, but nothing leaves this
// computer: pages can be written and tests can run without a server.
package demo

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/probe"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

// World is all made-up servers. Every address has one: an address that ends with .99 never answers, and on one
// that ends with .98 the first installation fails.
type World struct {
	// Pace is how long a short step takes. Zero is for tests.
	Pace time.Duration

	mu       sync.Mutex
	machines map[string]*machine
	first    string
	site     *tls.Config
}

type machine struct {
	mu       sync.Mutex
	pace     time.Duration
	site     *tls.Config
	met      time.Time // when the key was asked for
	files    map[string]string
	ports    []string // "tcp 443"
	open     []string // in the firewall
	bbr      bool
	failures int
	seen     map[string]time.Time // when a profile has come
	changed  time.Time            // when something was applied
	taken    map[string]map[string]gateconfig.Taken
}

// New makes a world without servers.
func New(pace time.Duration) *World {
	return &World{Pace: pace, machines: map[string]*machine{}, site: site()}
}

// Use puts the world in the place of the internet.
func (w *World) Use(a *app.App) {
	a.Connect, a.Dial = w.connect, w.dial
	a.Lookup = w.lookup
	a.HTTP3 = func(context.Context, string) bool { return true }
	a.Data = func(ctx context.Context, _, name string) ([]byte, error) { return lists[name], nil }
	a.Programs = func(ctx context.Context, arch string) (xray, gate []byte, err error) {
		return []byte("xray"), []byte("gate"), wait(ctx, 2*w.Pace)
	}
}

// lists stand for the ones that come with Xray, two names in each.
var lists = map[string][]byte{
	"geosite.dat": []byte("\n\x1a\n\x07YOUTUBE\x12\x0f\x08\x02\x12\x0byoutube.com" +
		"\n\x1f\n\x10CATEGORY-ADS-ALL\x12\x0b\x08\x02\x12\x07ads.com"),
	"geoip.dat": []byte("\n\x10\n\x04TEST\x12\x08\n\x04\xcb\x00\x71\x00\x10\x18"),
}

// Prober says that entries on port 2053 are blocked and all others work.
type Prober struct{}

// Online is always true here.
func (Prober) Online(context.Context) bool { return true }

// Look reads the port out of a link or a file.
func (Prober) Look(ctx context.Context, text string) probe.Result {
	if ctx.Err() != nil || strings.Contains(text, ":2053") {
		return probe.Result{State: probe.Freezes}
	}
	return probe.Result{State: probe.Works, Took: 120 * time.Millisecond}
}

// Key is the fingerprint of every server here.
const Key = "SHA256:9pX3uQm1vK7dYb2sTz5wLrC8nHj4eGf6aUo0iMkPqRs"

func (w *World) machine(address string) *machine {
	w.mu.Lock()
	defer w.mu.Unlock()
	m := w.machines[address]
	if m == nil {
		m = &machine{pace: w.Pace, site: w.site, met: time.Now(), files: map[string]string{}, open: []string{"22/tcp"}, seen: map[string]time.Time{}}
		if strings.HasSuffix(address, ".98") {
			m.failures = 1
		}
		w.machines[address] = m
		if w.first == "" {
			w.first = address
		}
	}
	return m
}

func (w *World) connect(ctx context.Context, n *fleet.Node) (remote.Machine, error) {
	if err := wait(ctx, w.Pace); err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(n.SSH[strings.LastIndex(n.SSH, "@")+1:])
	if strings.HasSuffix(host, ".99") {
		return nil, problem.New("ssh-unreachable", "node", n.Title(), "address", host+":22", "detail", "no answer")
	}
	m := w.machine(host)
	switch {
	case n.HostKey == "":
		return nil, problem.New("host-key-new", "node", n.Title(), "key", Key)
	case n.HostKey != Key:
		return nil, problem.New("host-key-changed", "node", n.Title(), "key", Key, "known", n.HostKey)
	case time.Since(m.met) < 5*w.Pace: // the command has not been run there yet
		return nil, problem.New("ssh-refused", "node", n.Title(), "user", "root", "key", "")
	}
	return m, nil
}

// lookup knows every name: it leads to the server that came first.
func (w *World) lookup(context.Context, string) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return []string{w.first}, nil
}

func (w *World) dial(ctx context.Context, _, address string) (net.Conn, error) {
	host, port, _ := net.SplitHostPort(address)
	m := w.machine(host)
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Contains(m.ports, "tcp "+port) || !slices.Contains(m.open, port+"/tcp") {
		return nil, errors.New("no answer")
	}
	return answer(ctx, w.site), nil
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (m *machine) Close() error { return nil }

// DialContext reaches the same small site under every name.
func (m *machine) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	return answer(ctx, m.site), nil
}

func answer(ctx context.Context, config *tls.Config) net.Conn {
	here, there := net.Pipe()
	go func() {
		defer there.Close()
		c := tls.Server(there, config)
		if c.HandshakeContext(ctx) == nil {
			_, _ = io.Copy(io.Discard, c)
		}
	}()
	return here
}

func (m *machine) Run(ctx context.Context, command string, stdin io.Reader, said func(line string)) (string, error) {
	if err := wait(ctx, m.pace/2); err != nil {
		return "", err
	}
	if strings.Contains(command, "apply.sh") {
		return m.apply(ctx, stdin, said)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, rest, _ := strings.Cut(command, "bash -s -- ")
	words := strings.Fields(rest)
	switch words[0] {
	case "look":
		return m.look(words[1:]), nil
	case "bbr":
		m.bbr = true
		return "bbr\n", nil
	case "firewall":
		m.open = append(m.open, words[1:]...)
		return "", nil
	case "traffic":
		return m.traffic(), nil
	}
	return "", fmt.Errorf("a made-up server does not know %q", command)
}

const (
	pidXray = "812"
	pidGate = "813"
)

func (m *machine) look(paths []string) string {
	var b strings.Builder
	say := func(words ...any) { fmt.Fprintln(&b, words...) }
	say("OS Debian GNU/Linux 12 (bookworm)")
	say("SYSTEM debian 12")
	say("ARCH x86_64")
	say("TIME", time.Now().Unix())
	say("SYSTEMD yes")
	say("BBR", map[bool]string{true: "bbr", false: "cubic"}[m.bbr])
	state, pids := "inactive", []string{"0", "0"}
	if len(m.files) > 0 {
		state, pids = "active", []string{pidXray, pidGate}
	}
	say("UNIT hopium-node-xray.service", state, pids[0])
	say("UNIT hopium-node-gate.service", state, pids[1])
	list := paths[0]
	names := slices.Clone(paths[2:])
	for name := range m.files {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, name := range names {
		sum := "-"
		if text, ok := m.files[name]; ok {
			h := sha256.Sum256([]byte(text))
			sum = hex.EncodeToString(h[:])
		}
		say("FILE", sum, name)
	}
	if text, ok := m.files[list]; ok {
		say("LIST", base64.StdEncoding.EncodeToString([]byte(text)))
		say("DESCRIPTION", base64.StdEncoding.EncodeToString([]byte(m.files[path.Dir(list)+"/description.yaml"])))
	}
	if text, err := json.Marshal(m.asked()); err == nil {
		say("TAKEN", base64.StdEncoding.EncodeToString(text))
	}
	say("FIREWALL ufw")
	for _, rule := range m.open {
		say("OPEN", rule)
	}
	say(`LISTEN tcp 22 0.0.0.0:22 users:(("sshd",pid=600,fd=3))`)
	for _, p := range m.ports {
		network, port, _ := strings.Cut(p, " ")
		say("LISTEN", network, port, "0.0.0.0:"+port, `users:(("hopium",pid=`+pidXray+`,fd=3))`)
	}
	return b.String()
}

// asked is what apps have taken: everybody comes some time after a change.
func (m *machine) asked() map[string]map[string]gateconfig.Taken {
	var c gateconfig.Config
	for name, text := range m.files {
		if path.Base(name) == "gate.json" {
			_ = json.Unmarshal([]byte(text), &c)
		}
	}
	if m.taken == nil {
		m.taken = map[string]map[string]gateconfig.Taken{}
	}
	for id, l := range c.Lists {
		mark := l.Mark()
		if came := m.seen[id]; !came.IsZero() && time.Since(came) >= 12*m.pace && time.Since(m.changed) >= 30*m.pace && m.taken[id]["1"].Mark != mark {
			m.taken[id] = map[string]gateconfig.Taken{"1": {At: time.Now().Unix(), Mark: mark}}
		}
	}
	return m.taken
}

// apply does what the script on a real server does with the same files.
func (m *machine) apply(ctx context.Context, stdin io.Reader, said func(line string)) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	z, err := gzip.NewReader(stdin)
	if err != nil {
		return "", err
	}
	stage := map[string]string{}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(t)
		if err != nil {
			return "", err
		}
		stage[h.Name] = string(data)
	}
	steps := []string{"remove"}
	if stage["want"] != "" {
		steps = []string{"check", "files", "restart", "ports " + written(stage["ports"]), "people"}
	}
	if stage["restart"] == "" {
		steps = slices.DeleteFunc(steps, func(s string) bool { return s == "restart" })
	}
	if m.failures > 0 {
		steps = append(steps[:len(steps)-1], "back")
	}
	for _, step := range steps {
		if said != nil {
			said("STEP " + step)
		}
		if err := wait(ctx, m.pace); err != nil {
			return "", err
		}
	}
	if m.failures > 0 {
		m.failures--
		return "RESULT returned Nothing listens on 443/tcp. listen tcp 0.0.0.0:443: bind: address already in use\n", nil
	}
	wanted := map[string]bool{}
	for line := range strings.Lines(stage["want"]) {
		wanted[strings.Fields(line)[2]] = true
	}
	for name := range m.files {
		if !wanted[name] {
			delete(m.files, name)
		}
	}
	for name, text := range stage {
		if file, ok := strings.CutPrefix(name, "files/"); ok {
			m.files["/"+file] = text
		}
	}
	if len(wanted) == 0 {
		m.ports = nil
		return "RESULT removed\n", nil
	}
	m.ports, m.changed = strings.Split(strings.TrimSpace(stage["ports"]), "\n"), time.Now()
	return "RESULT applied\n", nil
}

// written turns lines like "tcp 443" into "443/tcp", as the script does.
func written(ports string) string {
	var out []string
	for line := range strings.Lines(ports) {
		if network, port, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			out = append(out, port+"/"+network)
		}
	}
	return strings.Join(out, ", ")
}

// traffic is there a while after somebody has got a profile, as if they had connected.
func (m *machine) traffic() string {
	type row struct {
		Name  string `json:"name"`
		Value int64  `json:"value"`
	}
	var list struct {
		Profiles []struct {
			ID     string
			Routes []string
		}
		Links []struct{ From string }
	}
	for name, text := range m.files {
		if path.Base(name) == "node.json" {
			_ = json.Unmarshal([]byte(text), &list)
		}
	}
	out := []row{}
	for _, p := range list.Profiles {
		if m.seen[p.ID].IsZero() {
			m.seen[p.ID] = time.Now()
		}
		if time.Since(m.seen[p.ID]) >= 12*m.pace {
			// Everybody has a pace of their own, from 20 to 420 KB a second.
			pace := 20_000 + 25_000*int64(p.ID[len(p.ID)-1]%17)
			for i, route := range p.Routes {
				out = append(out, row{"user>>>" + p.ID + "|" + route + ">>>traffic>>>downlink", 48_213 + pace*int64(time.Since(m.seen[p.ID]).Seconds())/int64(i+1)})
			}
		}
	}
	for _, l := range list.Links {
		out = append(out, row{"user>>>link:" + l.From + ">demo>>>traffic>>>downlink", 90_000 * int64(time.Since(m.met).Seconds())})
	}
	text, _ := json.Marshal(map[string]any{"stat": out})
	return string(text)
}

func site() *tls.Config {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	about := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "www.example.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0)}
	data, err := x509.CreateCertificate(rand.Reader, about, about, key.Public(), key)
	if err != nil {
		panic(err)
	}
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{data}, PrivateKey: key}}, NextProtos: []string{"h2", "http/1.1"}, MinVersion: tls.VersionTLS13}
}
