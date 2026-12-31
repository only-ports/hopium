package module

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/modules"
)

func parse(t *testing.T, entries string) *fleet.Fleet {
	t.Helper()
	f, err := fleet.Parse("hopium.yaml", []byte("version: 1\nnodes:\n  one:\n    address: 203.0.113.10\n    entries:\n"+entries+
		"routes:\n  home: {places: [one]}\nprofiles:\n  anna: {routes: [home]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func builtin(t *testing.T) Set {
	t.Helper()
	s, err := Load(modules.FS)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheck(t *testing.T) {
	s := builtin(t)
	for entry, want := range map[string]string{
		"a: {protocol: vless, port: 443, site: www.example.com}":                                               "",
		"a: {protocol: vless, port: 443, site: www.example.com, fingerprint: firefox}":                         "",
		"a: {protocol: trojan, port: 443}":                                                                     "entry-protocol",
		"a: {protocol: vless, port: 443}":                                                                      "entry-field-missing",
		"a: {protocol: vless, port: 443, site: 192.0.2.1}":                                                     "entry-field-wrong",
		"a: {protocol: vless, port: 443, site: www.example.com, fingerprint: lynx}":                            "entry-field-wrong",
		"a: {protocol: vless, port: 443, site: www.example.com, color: red}":                                   "entry-field",
		"a: {protocol: placebo, port: 443}\n      b: {protocol: vless, port: 443, site: www.example.com}":      "",
		"a: {protocol: placebo, port: 443}\n      b: {protocol: vless, port: 443, site: WWW.example.org}":      "entry-name-taken",
		"a: {protocol: placebo, port: 443}\n      b: {protocol: placebo, port: 443, server_name: a.example}":   "entry-port-taken",
		"a: {protocol: placebo, port: 443}\n      b: {protocol: vless, port: 443, site: a.example, off: true}": "",
		"a: {protocol: placebo, port: 443}\n      b: {protocol: amneziawg, port: 443}":                         "",
	} {
		err := s.Check(parse(t, "      "+entry+"\n"))
		if problem.Code(err) != want {
			t.Errorf("%s: %v", entry, err)
		}
		if err != nil && !strings.HasPrefix(err.Error(), "hopium.yaml:") {
			t.Errorf("no line: %v", err)
		}
	}
}

func bind(t *testing.T, entry string) (*Entry, fleet.Use) {
	t.Helper()
	f := parse(t, "      "+entry+"\n")
	e, err := builtin(t).Bind(keys.Seed{7}, f.Nodes[0], f.Nodes[0].Entries[0])
	if err != nil {
		t.Fatal(err)
	}
	return e, f.Uses(f.Nodes[0])[0]
}

// user is what the node knows about a profile whose phones share a key.
func user(e *Entry, u fleet.Use) (map[string]any, error) {
	all, err := e.Users(u)
	if err != nil {
		return nil, err
	}
	return all[0], nil
}

func TestVLESSLink(t *testing.T) {
	e, u := bind(t, "a: {protocol: vless, port: 443, site: www.example.com}")
	link, err := e.Link(u, 0, "Fast & far/1")
	if err != nil {
		t.Fatal(err)
	}
	l, err := url.Parse(link)
	if err != nil || l.Host != "203.0.113.10:443" || l.Fragment != "Fast & far/1" || l.Query().Get("sni") != "www.example.com" || l.Query().Get("fp") != "chrome" {
		t.Fatal(link, err)
	}
	user, err := user(e, u)
	if err != nil || user["id"] != l.User.Username() {
		t.Error("the node and the link have different keys", err)
	}
	config, err := e.Config()
	if err != nil {
		t.Fatal(err)
	}
	reality := config["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if reality["shortIds"].([]any)[0] != l.Query().Get("sid") || reality["target"] != "www.example.com:443" {
		t.Error(reality)
	}
	if strings.Contains(link, reality["privateKey"].(string)) {
		t.Error("the private key is in the link")
	}
	if key, err := base64.RawURLEncoding.DecodeString(l.Query().Get("pbk")); err != nil || len(key) != 32 {
		t.Error("the public key", err)
	}
}

func TestXHTTPLink(t *testing.T) {
	e, u := bind(t, "a: {protocol: vless-xhttp, port: 443, site: www.example.com, connections: 3}")
	link, err := e.Link(u, 0, "Home")
	if err != nil {
		t.Fatal(err)
	}
	l, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	var extra struct {
		Xmux struct{ MaxConnections int }
	}
	if err := json.Unmarshal([]byte(l.Query().Get("extra")), &extra); err != nil || extra.Xmux.MaxConnections != 3 || l.Query().Has("flow") {
		t.Error(link, err)
	}
	if user, err := user(e, u); err != nil || user["id"] != l.User.Username() || user["flow"] != nil {
		t.Error("XHTTP and Vision do not go together", user, err)
	}
}

func TestPlaceboLink(t *testing.T) {
	e, u := bind(t, "a: {protocol: placebo, port: 8443, fingerprint: firefox}")
	link, err := e.Link(u, 0, "Home")
	if err != nil {
		t.Fatal(err)
	}
	l, err := placebo.ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	c := placebo.ClientFrom(l)
	user, err := user(e, u)
	if err != nil {
		t.Fatal(err)
	}
	key, err := placebo.ParseKey(user["key"].(string))
	if err != nil || key != c.Key || c.Pin == (placebo.Pin{}) || c.Browser != "firefox" || c.Addresses[0] != "203.0.113.10:8443" ||
		!slices.Equal(c.QUIC, c.Addresses) {
		t.Errorf("%v %v %v", c.Addresses, c.QUIC, err)
	}
	for _, entries := range []string{"a: {protocol: placebo, port: 443, http3: false}", "a: {protocol: placebo, port: 443}\n      b: {protocol: amneziawg, port: 443}"} {
		e, u := bind(t, entries)
		config, err := e.Config()
		if link, _ := e.Link(u, 0, "Home"); err != nil || config["http3"] != false || strings.Contains(link, "h3=") {
			t.Error("HTTP/3 on a port that is not free:", config["http3"], err)
		}
	}
}

// Both sides of AmneziaWG have to agree, and phones must have nothing in common.
func TestAmneziaWGFile(t *testing.T) {
	e, u := bind(t, "a: {protocol: amneziawg, port: 443, mtu: 1340}")
	u.Profile.Number, u.Route.Number = 5, 1
	config, err := e.Config()
	if err != nil {
		t.Fatal(err)
	}
	users, err := e.Users(u)
	if err != nil || len(users) != 3 {
		t.Fatal(len(users), err)
	}
	seen := map[string]bool{}
	for i, phone := range e.Phones() {
		file, err := e.Link(u, phone, "Home")
		if err != nil {
			t.Fatal(err)
		}
		v := map[string]string{}
		for line := range strings.Lines(file) {
			name, value, _ := strings.Cut(strings.TrimSpace(line), " = ")
			v[name] = value
		}
		for name, value := range config["params"].(map[string]any) {
			if v[name] != fmt.Sprint(value) {
				t.Errorf("%s is %q in the file and %v on the node", name, v[name], value)
			}
		}
		if size, _ := strconv.Atoi(v["S1"]); size < 16 || size > 32 {
			t.Error("S1 is", size)
		}
		if v["MTU"] != "1340" || v["Endpoint"] != "203.0.113.10:443" || v["Address"] != users[i]["address"].(string)+"/32" || v["PresharedKey"] != users[i]["shared_key"] {
			t.Error("the node and the file differ")
		}
		if strings.Contains(file, config["private_key"].(string)) {
			t.Error("the private key of the server is in the file")
		}
		for _, name := range []string{"PrivateKey", "PresharedKey", "Address"} {
			if seen[v[name]] {
				t.Errorf("two phones share %s", name)
			}
			seen[v[name]] = true
		}
	}
	u.Profile.Number = 0
	if _, err := e.Link(u, 1, "Home"); err == nil {
		t.Error("a profile without a number got an address")
	}
}

// Apps that speak an older version stop working, so the owner is told before applying.
func TestPlaceboEdition(t *testing.T) {
	if e, _ := bind(t, "a: {protocol: placebo, port: 8443}"); e.Module.Edition != placebo.Version {
		t.Errorf("the library speaks version %d, module.yaml names edition %d", placebo.Version, e.Module.Edition)
	}
}

func TestIPv6Link(t *testing.T) {
	e, u := bind(t, "a: {protocol: placebo, port: 8443}")
	e.node.Address = "2001:db8::1"
	link, _ := e.Link(u, 0, "x")
	if l, err := placebo.ParseLink(link); err != nil || l.Addresses[0] != "[2001:db8::1]:8443" || l.QUIC[0] != l.Addresses[0] {
		t.Error(link, err)
	}
}

func TestLoad(t *testing.T) {
	right := fstest.MapFS{}
	for _, name := range []string{"module.yaml", "entry.json", "profile.json", "link.txt", "outbound.json"} {
		data, err := fs.ReadFile(modules.FS, "vless/"+name)
		if err != nil {
			t.Fatal(err)
		}
		right["own/"+name] = &fstest.MapFile{Data: data}
	}
	if s, err := Load(right); err != nil || s["own"].Title != "VLESS" {
		t.Fatal(err)
	}
	about := string(right["own/module.yaml"].Data)
	for name, text := range map[string]string{
		"format":        strings.Replace(about, "version: 1", "version: 2", 1),
		"unknown field": about + "color: red\n",
		"program":       strings.Replace(about, "runs: xray", "runs: rm", 1),
		"also":          about + "also: {network: tcp, field: site}\n",
		"network":       strings.Replace(about, "network: tcp", "network: sctp", 1),
		"default":       strings.Replace(about, "default: chrome", "default: lynx", 1),
		"reserved":      strings.Replace(about, "  site:", "  port:", 1),
	} {
		right["own/module.yaml"] = &fstest.MapFile{Data: []byte(text)}
		if _, err := Load(right); problem.Code(err) != "module-broken" {
			t.Errorf("%s: %v", name, err)
		}
	}
}
