package node

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/modules"
)

const small = `version: 1
nodes:
  one:
    name: One
    address: 203.0.113.10
    entries:
      vless: {protocol: vless, port: 443, site: www.example.com}
      fast: {protocol: placebo, port: 8443}
  two:
    address: 203.0.113.20
    entries:
      vless: {protocol: vless, port: 443, site: www.example.org}
routes:
  home: {places: [one], number: 1}
  far: {places: [two], number: 2}
groups:
  all: {routes: [home]}
profiles:
  anna: {name: Anna, group: all, number: 1}
  boris: {name: Boris, routes: [home, far], number: 2, until: 2027-03-01}
`

func read(t *testing.T, text string) *fleet.Fleet {
	t.Helper()
	f, err := fleet.Parse("hopium.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func config(t *testing.T, text, id string) *Config {
	t.Helper()
	mods, err := module.Load(modules.FS)
	if err != nil {
		t.Fatal(err)
	}
	f := read(t, text)
	if err := mods.Check(f); err != nil {
		t.Fatal(err)
	}
	c, err := Render(f, mods, keys.Seed{1, 2, 3}, f.Node(id), Beyond{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRender(t *testing.T) {
	c := config(t, small, "one")
	if !slices.Equal(c.Ports, []Port{{"tcp", 443}, {"tcp", 8443}, {"udp", 8443}}) || !slices.Equal(c.Sites, []string{"www.example.com"}) {
		t.Error(c.Ports, c.Sites)
	}
	var x struct {
		Inbounds []struct {
			Tag      string
			Settings struct{ Clients []struct{ ID, Email string } }
		}
		Outbounds []struct{ Protocol string }
	}
	if err := json.Unmarshal(c.Xray, &x); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, in := range x.Inbounds {
		for _, u := range in.Settings.Clients {
			if u.Email != checkName {
				names = append(names, in.Tag+" "+u.Email)
			}
		}
	}
	if want := []string{"entry:vless anna|home", "entry:vless boris|home", "gate anna|home", "gate boris|home"}; !slices.Equal(names, want) {
		t.Error(names)
	}
	if x.Outbounds[0].Protocol != "blackhole" {
		t.Error("what no rule knows has to end")
	}
	// Nobody at another node learns these keys.
	if other := config(t, small, "two"); bytes.Contains(other.Xray, []byte(x.Inbounds[1].Settings.Clients[0].ID)) {
		t.Error("two nodes have the same key of a profile")
	}
	list := string(render(c.List))
	for _, u := range x.Inbounds[1].Settings.Clients {
		if strings.Contains(list, u.ID) {
			t.Error("a secret in the list")
		}
	}
	if !strings.Contains(string(c.Gate), `"2027-03-02T00:00:00Z"`) {
		t.Error("the last day has to be a whole one")
	}
}

// On a shared port the gate stands in front, and Xray waits at sockets.
func TestSharedPort(t *testing.T) {
	read := func(text string) (gate gateconfig.Config, inbounds map[string]string, ports []Port) {
		c := config(t, text, "one")
		var x struct {
			Inbounds []struct {
				Tag, Listen string
				Port        int
			}
		}
		if err := errors.Join(json.Unmarshal(c.Gate, &gate), json.Unmarshal(c.Xray, &x)); err != nil {
			t.Fatal(err)
		}
		inbounds = map[string]string{}
		for _, in := range x.Inbounds {
			inbounds[in.Tag] = fmt.Sprint(in.Listen, " ", in.Port)
		}
		return gate, inbounds, c.Ports
	}
	const socket = "/run/hopium-node/entry-vless.sock"
	if gate, in, _ := read(small); gate.Shared != nil || in["entry:vless"] != " 443" {
		t.Error("nothing is shared:", gate.Shared, in)
	}
	both := strings.Replace(small, "port: 8443", "port: 443", 1)
	gate, in, ports := read(both)
	if want := []gateconfig.Shared{{Port: 443, Names: map[string]string{"www.example.com": socket}}}; !reflect.DeepEqual(gate.Shared, want) || in["entry:vless"] != socket+" 0" {
		t.Error(gate.Shared, in)
	}
	if !slices.Equal(ports, []Port{{"tcp", 443}, {"udp", 443}}) {
		t.Error(ports)
	}
	// Without an entry of the gate strangers get the site of the first entry.
	gate, in, _ = read(strings.Replace(both, "{protocol: placebo, port: 443}", "{protocol: vless-xhttp, port: 443, site: www.example.net}", 1))
	if x := gate.Shared; len(x) != 1 || x[0].Rest != socket || len(x[0].Names) != 2 || in["entry:fast"] != "/run/hopium-node/entry-fast.sock 0" {
		t.Error(x, in)
	}
}

func TestShape(t *testing.T) {
	was := config(t, small, "one")
	people := strings.Replace(small, "  anna: {name: Anna, group: all, number: 1}\n", "  carl: {group: all, number: 3, until: 2028-01-01}\n", 1)
	if now := config(t, people, "one"); now.List.XrayShape != was.List.XrayShape || now.List.GateShape != was.List.GateShape {
		t.Error("people change the shape")
	}
	site := strings.Replace(small, "www.example.com", "www.example.net", 1)
	if now := config(t, site, "one"); now.List.XrayShape == was.List.XrayShape || now.List.GateShape != was.List.GateShape {
		t.Error("the site belongs to Xray only")
	}
	port := strings.Replace(small, "8443", "8444", 1)
	if now := config(t, port, "one"); now.List.XrayShape != was.List.XrayShape || now.List.GateShape == was.List.GateShape {
		t.Error("the port of the gate belongs to the gate only")
	}
	if off := config(t, strings.Replace(small, "name: One", "off: true", 1), "one"); !off.Empty {
		t.Error("a switched off node has work")
	}
}

// installed is the state of a node where a plan was carried out.
func installed(t *testing.T, p *Plan) *State {
	t.Helper()
	s := &State{Systemd: true, Units: map[string]Unit{xrayUnit: {true, "10"}, gateUnit: {true, "11"}}, Files: map[string]string{}}
	for _, f := range p.want {
		s.Files[f.path] = f.sum
		if f.path == listFile {
			s.List = &List{}
			if err := json.Unmarshal(f.data, s.List); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s
}

func plan(t *testing.T, s *State, text string) *Plan {
	t.Helper()
	p, err := Make(read(t, text).Node("one"), s, Wanted{config(t, text, "one"), []byte(text), []byte("xray"), []byte("gate"), nil})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func lines(p *Plan) string {
	var out []string
	for _, c := range p.Changes {
		out = append(out, c.String())
	}
	return strings.Join(out, "\n")
}

func TestPlan(t *testing.T) {
	clean := &State{Systemd: true, Units: map[string]Unit{}, Files: map[string]string{xrayBinary: "-", listFile: "-"}}
	first := plan(t, clean, small)
	if !first.First || len(first.Restart) != 2 || first.Cut != 0 {
		t.Errorf("%+v", first)
	}
	s := installed(t, first)
	if p := plan(t, s, small); !p.Empty() || len(p.Restart) != 0 {
		t.Error("the same again:", lines(p))
	}
	if p := plan(t, s, small+"# a comment\n"); !p.Empty() {
		t.Error("a comment:", lines(p))
	}
	for _, c := range []struct {
		name, old, new string
		restart        []string
		want           string
	}{
		{"a profile comes", "profiles:\n", "profiles:\n  carl: {name: Carl, group: all, number: 3}\n", nil, "+ profile Carl"},
		{"a profile goes", "  anna: {name: Anna, group: all, number: 1}\n", "", nil, "- profile Anna"},
		{"new keys", "number: 1}\n  boris", "number: 1, revision: 2}\n  boris", nil, "~ profile Anna: new keys, the old link stops working"},
		{"another date", "2027-03-01", "2027-04-01", nil, "~ profile Boris: until 2027-04-01"},
		{"another port", "port: 8443", "port: 8444", []string{gateUnit}, "~ entry placebo on port 8444: it was on port 8443, links change"},
		{"no HTTP/3", "port: 8443", "port: 8443, http3: false", []string{gateUnit}, "~ entry placebo on port 8443: HTTP/3 turns off, links change"},
		{"an entry goes", "      fast: {protocol: placebo, port: 8443}\n", "", []string{xrayUnit, gateUnit}, "- entry placebo on port 8443"},
		{"another site", "www.example.com", "www.example.net", []string{xrayUnit}, "~ entry vless on port 443: it was fingerprint=chrome site=www.example.com, links change"},
	} {
		p := plan(t, s, strings.Replace(small, c.old, c.new, 1))
		if lines(p) != c.want || !slices.Equal(p.Restart, c.restart) {
			t.Errorf("%s:\n%s\nrestart %v", c.name, lines(p), p.Restart)
		}
		if (p.Cut > 0) != (len(c.restart) > 0) {
			t.Errorf("%s: %d lose the connection", c.name, p.Cut)
		}
		if p.ID == first.ID {
			t.Errorf("%s: another plan has the same id", c.name)
		}
	}

	stopped := installed(t, first)
	stopped.Units[xrayUnit] = Unit{false, "0"}
	if p := plan(t, stopped, small); !slices.Equal(p.Restart, []string{xrayUnit}) || !strings.Contains(lines(p), "does not run") {
		t.Error(lines(p))
	}
	if p := plan(t, s, strings.Replace(small, "name: One", "off: true", 1)); !p.Remove || p.Empty() {
		t.Error("a switched off node stays")
	}

	s.Listeners = []Listener{{Port: Port{"tcp", 443}, Program: "xray", pids: []string{"10"}}}
	if p := plan(t, s, small); !p.Empty() {
		t.Error("its own port is not taken")
	}
	s.Listeners = append(s.Listeners, Listener{Port: Port{"udp", 8443}, Program: "caddy", pids: []string{"98"}})
	if _, err := Make(read(t, small).Node("one"), s, Wanted{Config: config(t, small, "one")}); problem.Code(err) != "http3-port-taken" {
		t.Error(err)
	}
	if p := plan(t, s, strings.Replace(small, "port: 8443", "port: 8443, http3: false", 1)); len(p.Changes) != 1 {
		t.Error("without HTTP/3 the port of UDP is not needed:", lines(p))
	}
	s.Listeners[0].pids = []string{"99"}
	_, err := Make(read(t, small).Node("one"), s, Wanted{Config: config(t, small, "one")})
	if problem.Code(err) != "port-taken" {
		t.Error(err)
	}
}

func TestBundle(t *testing.T) {
	first := plan(t, &State{Systemd: true, Files: map[string]string{xrayBinary: "-"}}, small)
	names := func(p *Plan) (out []string) {
		data, err := p.bundle()
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for r := tar.NewReader(z); ; {
			h, err := r.Next()
			if err == io.EOF {
				return out
			}
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, h.Name)
		}
	}
	if got := names(first); !slices.Contains(got, "files"+xrayBinary) || !slices.Contains(got, "apply.sh") {
		t.Error(got)
	}
	next := plan(t, installed(t, first), strings.Replace(small, "2027-03-01", "2027-04-01", 1))
	if got := names(next); slices.Contains(got, "files"+xrayBinary) || !slices.Contains(got, "files"+gateConfig) {
		t.Error("only what has changed goes over the line:", got)
	}
}

// told is a node that says what it does and takes what it gets.
type told struct{ answer }

func (told) Run(_ context.Context, _ string, stdin io.Reader, said func(string)) (string, error) {
	_, err := io.Copy(io.Discard, stdin)
	for _, line := range []string{"noise", "STEP check", "STEP ports 443/tcp, 443/udp", "RESULT applied"} {
		said(line)
	}
	return "STEP check\nRESULT applied\n", err
}

func TestSteps(t *testing.T) {
	var got []string
	sent, last := 0, 0
	err := Apply(t.Context(), told{}, plan(t, &State{Systemd: true, Files: map[string]string{xrayBinary: "-"}}, small), func(code string, values ...any) {
		if code != "upload" {
			got = append(got, fmt.Sprint(code, values))
			return
		}
		sent++
		if values[1].(int) < last || values[3].(int) < values[1].(int) {
			t.Error(values)
		}
		last = values[1].(int)
	})
	if err != nil || sent < 2 || last == 0 || !slices.Equal(got, []string{"check[detail ]", "ports[detail 443/tcp, 443/udp]"}) {
		t.Error(err, sent, last, got)
	}
}

func TestResult(t *testing.T) {
	p := &Plan{Name: "One"}
	for out, want := range map[string]string{
		"RESULT applied\n": "", "noise\nRESULT removed\n": "", "RESULT busy": "node-busy", "RESULT changed /etc/x": "node-changed",
		"RESULT returned nothing listens": "apply-returned", "RESULT refused Xray: bad": "config-refused", "": "apply-unclear", "RESULT damaged x": "apply-unclear",
	} {
		if err := p.result(out); problem.Code(err) != want {
			t.Errorf("%q: %v", out, err)
		}
	}
}

func TestState(t *testing.T) {
	now := time.Unix(1000, 0)
	s := parseState(strings.Join([]string{
		"OS Debian GNU/Linux 12 (bookworm)", "SYSTEM debian 12", "ARCH x86_64", "TIME 1090", "SYSTEMD yes", "BBR bbr",
		"UNIT hopium-node-xray.service active 12", "UNIT hopium-node-gate.service inactive 0",
		"FILE abc /usr/local/lib/hopium-node/xray", "LIST " + base64.StdEncoding.EncodeToString([]byte(`{"node":"one"}`)),
		`LISTEN tcp 443 0.0.0.0:443 users:(("nginx",pid=12,fd=6),("nginx",pid=13,fd=6))`, "LISTEN udp 53 127.0.0.1:53",
		"TAKEN " + base64.StdEncoding.EncodeToString([]byte(`{"anna":{"2":{"at":7,"mark":"m"}}}`)),
	}, "\n"), now)
	if x := s.Asked["anna"]["2"]; x.At != 7 || x.Mark != "m" {
		t.Errorf("%+v", s.Asked)
	}
	if s.OS != "Debian GNU/Linux 12 (bookworm)" || !s.Tested() || s.Clock != 90*time.Second || !s.Systemd || s.List.Node != "one" ||
		!s.Units[xrayUnit].Active || s.Units[gateUnit].Active || s.Files[xrayBinary] != "abc" {
		t.Errorf("%+v", s)
	}
	if l := s.Listeners[0]; l.Program != "nginx" || !slices.Equal(l.pids, []string{"12", "13"}) || l.Port != (Port{"tcp", 443}) {
		t.Errorf("%+v", l)
	}
	if s.Taken(Port{"tcp", 443}) != nil || s.Taken(Port{"udp", 53}) == nil || s.Taken(Port{"tcp", 53}) != nil {
		t.Error("whose ports they are")
	}
}

func TestFirewall(t *testing.T) {
	s := parseState("FIREWALL ufw\nOPEN 22/tcp\nOPEN 80,8443/tcp\nOPEN 1000:2000/udp\nOPEN 53", time.Now())
	ports := []Port{{"tcp", 22}, {"tcp", 443}, {"tcp", 8443}, {"udp", 8443}, {"udp", 1500}, {"tcp", 1500}, {"udp", 53}}
	if got := s.Blocked(ports); !slices.Equal(got, []Port{{"tcp", 443}, {"udp", 8443}, {"tcp", 1500}}) {
		t.Error(got)
	}
	s.open = []string{"Anywhere"}
	if got := s.Blocked(ports); len(got) != 0 {
		t.Error("everything is open:", got)
	}
	if got := (&State{}).Blocked(ports); len(got) != 0 {
		t.Error("there is no firewall:", got)
	}
}

func TestTraffic(t *testing.T) {
	got, err := parseTraffic(`{"stat": [{"name": "user>>>anna-7k3f|home>>>traffic>>>uplink", "value": 5},
		{"name": "user>>>anna-7k3f|far>>>traffic>>>downlink", "value": 7}, {"name": "user>>>boris|home>>>traffic>>>uplink"},
		{"name": "user>>>link:one>abc>>>traffic>>>uplink", "value": 1}, {"name": "user>>>link:one>def>>>traffic>>>downlink", "value": 2}]}`)
	if err != nil || UsedBy(got, "anna-7k3f") != 12 || got["anna-7k3f|far"] != 7 || UsedBy(got, "boris") != 0 || got["link:one"] != 3 {
		t.Error(got, err)
	}
	if got, err := parseTraffic("{}"); err != nil || len(got) != 0 {
		t.Error("nobody was here:", got, err)
	}
}

// answer is a site that a node opens.
type answer struct{ config *tls.Config }

func (answer) Run(context.Context, string, io.Reader, func(string)) (string, error) { return "", nil }
func (answer) Close() error                                                         { return nil }
func (a answer) DialContext(context.Context, string, string) (net.Conn, error) {
	if a.config == nil {
		return nil, errors.New("no route")
	}
	c, s := net.Pipe()
	go func() {
		t := tls.Server(s, a.config)
		_ = t.Handshake()
		_, _ = io.Copy(io.Discard, t)
		s.Close()
	}()
	return c, nil
}

func TestSite(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := func(names int) []tls.Certificate {
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "www.example.com"}}
		for range names {
			c.DNSNames = append(c.DNSNames, "a-rather-long-name-of-a-site.example.com")
		}
		der, err := x509.CreateCertificate(rand.Reader, c, c, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		return []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
	}
	for name, c := range map[string]struct {
		config *tls.Config
		want   string
	}{
		"right":   {&tls.Config{Certificates: certificate(1)}, ""},
		"long":    {&tls.Config{Certificates: certificate(250)}, "site-long"},
		"old":     {&tls.Config{Certificates: certificate(1), MaxVersion: tls.VersionTLS12}, "site-old-tls"},
		"no site": {nil, "site-silent"},
	} {
		if err := CheckSite(t.Context(), answer{c.config}, "www.example.com"); problem.Code(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Some networks swallow a connection because of the name in it.
func TestNamePasses(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if h.ServerName == "famous.example" {
			return nil, errors.New("cut")
		}
		return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _ = c.(*tls.Conn).Handshake(); c.Close() }()
		}
	}()
	address := ln.Addr().String()
	if !NamePasses(t.Context(), (&net.Dialer{}).DialContext, address, "quiet.example") || NamePasses(t.Context(), (&net.Dialer{}).DialContext, address, "famous.example") {
		t.Error("the names are mixed up")
	}
	ln.Close()
	if !NamePasses(t.Context(), (&net.Dialer{}).DialContext, address, "famous.example") {
		t.Error("a closed port says nothing about the name")
	}
}
