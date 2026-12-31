package app

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

// silent is a node nobody can reach.
func silent(context.Context, *fleet.Node) (remote.Machine, error) {
	return nil, problem.New("ssh-unreachable", "node", "Warsaw", "address", "203.0.113.10:22", "detail", "no answer")
}

// bare is a machine without Hopium.
type bare struct{ look string }

func (b bare) Run(context.Context, string, io.Reader, func(string)) (string, error) {
	return b.look, nil
}
func (bare) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, os.ErrDeadlineExceeded
}
func (bare) Close() error { return nil }

func begin(t *testing.T, yaml string) (*App, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	a := &App{Dir: t.TempDir(), In: bufio.NewReader(strings.NewReader("")), Out: out, Yes: true, Connect: silent,
		Now: func() time.Time { return time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC) }}
	if err := a.Init(); err != nil {
		t.Fatal(err)
	}
	if yaml != "" {
		if err := os.WriteFile(a.path(), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	return a, out
}

const one = `version: 1
nodes:
  warsaw:
    name: Warsaw
    address: 203.0.113.10
    entries:
      vless: {protocol: vless, port: 443, site: www.example.com}
routes:
  home: {name: Home, places: [warsaw]}
groups:
  all: {name: Everyone, routes: [home]}
profiles:
  anna: {name: Anna, group: all}
`

func file(t *testing.T, a *App) string {
	t.Helper()
	data, err := os.ReadFile(a.path())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInitKeepsWhatIsThere(t *testing.T) {
	a, _ := begin(t, one)
	seed, _ := os.ReadFile(a.secret(seedName))
	if err := a.Init(); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(a.secret(seedName))
	if !bytes.Equal(seed, again) || file(t, a) != one {
		t.Error("something was made anew")
	}
	// A new seed would silently break every link.
	if err := os.Remove(a.secret(seedName)); err != nil {
		t.Fatal(err)
	}
	if err := a.Init(); problem.Code(err) != "secret-missing" {
		t.Error(err)
	}
}

// Whoever is removed while a node is silent goes out of the file, and the owner learns that the keys still work.
func TestRemoveFromSilentNode(t *testing.T) {
	a, _ := begin(t, one)
	err := a.RemoveProfile(t.Context(), "anna")
	if problem.Code(err) != "ssh-unreachable" && !strings.Contains(err.Error(), "[access-waits]") {
		t.Error(err)
	}
	if text := file(t, a); strings.Contains(text, "name: Anna") || !strings.Contains(text, "date: 2027-01-02") {
		t.Error(text)
	}
}

func TestLinkIsStable(t *testing.T) {
	a, out := begin(t, one)
	link := func() string {
		out.Reset()
		if err := a.Link("Anna", Show{}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	was := link()
	if !strings.Contains(was, "vless://") {
		t.Fatal(was)
	}
	renamed := strings.NewReplacer("name: Warsaw", "name: Fast", "name: Everyone", "name: All", "# x", "").Replace(one)
	if err := os.WriteFile(a.path(), []byte(renamed), 0o644); err != nil {
		t.Fatal(err)
	}
	if link() != was {
		t.Error("a new name of a server changes links")
	}
	_ = a.ReplaceKeys(t.Context(), "Anna") // the node is silent
	if now := link(); now == was || !strings.Contains(file(t, a), "revision: 2") {
		t.Error("the keys are the same")
	}
}

func TestTargets(t *testing.T) {
	a, _ := begin(t, strings.Replace(one, "profiles:\n", "profiles:\n  other: {name: anna, group: all}\n", 1))
	for name, want := range map[string]string{"ANNA": "target-several", "other": "", "Zoe": "target-unknown"} {
		if err := a.Link(name, Show{}); problem.Code(err) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestQuestions(t *testing.T) {
	a, out := begin(t, one)
	a.Yes = false
	if err := a.RemoveProfile(t.Context(), "Anna"); problem.Code(err) != "confirm-needed" {
		t.Error("nobody can answer in a script:", err)
	}
	a.Ask, a.In = true, bufio.NewReader(strings.NewReader("\n"))
	if err := a.RemoveProfile(t.Context(), "Anna"); err != ErrNo || !strings.Contains(out.String(), "[y/N]") {
		t.Error(err)
	}
	if file(t, a) != one {
		t.Error("the file was changed without a yes")
	}
}

func TestOneAtATime(t *testing.T) {
	a, _ := begin(t, one)
	done, err := a.open()
	if err != nil {
		t.Fatal(err)
	}
	other := &App{Dir: a.Dir, Out: io.Discard}
	if err := other.Check(); problem.Code(err) != "folder-busy" {
		t.Error(err)
	}
	done()
	if err := other.Check(); err != nil {
		t.Error(err)
	}
}

// A file for every phone, with a name that apps take. Only the owner may read it.
func TestPhoneFiles(t *testing.T) {
	a, out := begin(t, strings.Replace(one, "vless: {", "awg: {protocol: amneziawg, port: 443}\n      other: {protocol: amneziawg, port: 8443}\n      vless: {", 1))
	folder := t.TempDir()
	if err := a.Link("Anna", Show{Folder: folder}); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(folder, "anna", "*"))
	if len(files) != 6 {
		t.Fatal(files)
	}
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".conf")
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 || len(name) > 15 {
			t.Error(path, info.Mode(), err)
		}
	}
	if !strings.Contains(out.String(), "vless://") {
		t.Error("the link is lost next to the files")
	}
	if text := file(t, a); strings.Count(text, "number: 1") != 2 {
		t.Error("addresses rest on numbers that are not written down:", text)
	}
	out.Reset()
	if err := a.Link("Anna", Show{}); err != nil || strings.Contains(out.String(), "PrivateKey") || !strings.Contains(out.String(), "--files FOLDER") {
		t.Error(out.String(), err)
	}
	if err := a.Link("Anna", Show{Code: true, Phone: 4}); problem.Code(err) != "phone-unknown" {
		t.Error(err)
	}
	if text := file(t, a); !strings.Contains(text, "phones_given: [1, 2, 3]") {
		t.Error("nobody knows which phones have a key:", text)
	}
	a.Mute = true
	_ = a.ReplaceKeys(t.Context(), "Anna") // the node is silent
	if text, err := a.GivePhone("anna", "home2", 2); err != nil || !strings.Contains(text, "PrivateKey") || !strings.Contains(file(t, a), "phones_given: [2]") {
		t.Error(err, file(t, a))
	}
}

func TestTunnelName(t *testing.T) {
	taken := map[string]bool{}
	for _, c := range [][2]string{{"warsaw-4f2k", "warsaw"}, {"warsaw-9x2k", "warsaw2"}, {"a-very-long-name-4f2k", "a-very-long"}, {"home", "home"}} {
		if got := tunnelName(c[0], taken); got != c[1] {
			t.Errorf("%s became %s", c[0], got)
		}
	}
}

func TestAddServer(t *testing.T) {
	a, out := begin(t, "")
	a.Connect = func(context.Context, *fleet.Node) (remote.Machine, error) {
		return bare{"OS Debian\nSYSTEMD yes\nARCH x86_64\n"}, nil
	}
	add := func(address string, entries ...NewEntry) error {
		_, err := a.AddServer(t.Context(), NewServer{Name: "Warsaw", Address: address, Entries: entries})
		return err
	}
	err := add("203.0.113.10", NewEntry{Fields: map[string]string{"site": "www.example.com"}})
	if problem.Code(err) != "site-silent" || strings.Contains(file(t, a), "Warsaw") {
		t.Error("a server with a wrong site was written:", err)
	}
	if err := add("not an address"); problem.Code(err) != "node-address" {
		t.Error(err)
	}
	if err := add("203.0.113.10", NewEntry{Protocol: "trojan"}); problem.Code(err) != "entry-protocol" {
		t.Error(err)
	}
	out.Reset()
	if err := add("203.0.113.10", NewEntry{Protocol: "Placebo", Port: 8443}, NewEntry{Protocol: "placebo"}, NewEntry{Protocol: "amneziawg"}); err != nil {
		t.Fatal(err)
	}
	if text := file(t, a); !strings.Contains(text, "protocol: placebo") || strings.Contains(text, "vless") {
		t.Error("another protocol was written:", text)
	}
	if text := out.String(); !strings.Contains(text, "Placebo on port 8443, Placebo on port 443, AmneziaWG on port 2053.") {
		t.Error(text)
	}
	// With a domain Placebo has to stand on 443, so AmneziaWG leaves it the whole port. An owner who wants both there gets them.
	for port, want := range map[int]string{0: "Placebo on port 443, AmneziaWG on port 8443.", 443: "Placebo on port 443, AmneziaWG on port 443."} {
		a, out := begin(t, "")
		a.Connect = func(context.Context, *fleet.Node) (remote.Machine, error) {
			return bare{"OS Debian\nSYSTEMD yes\nARCH x86_64\n"}, nil
		}
		_, err := a.AddServer(t.Context(), NewServer{Name: "Oslo", Address: "203.0.113.20", Entries: []NewEntry{{Protocol: "placebo", Port: 443}, {Protocol: "amneziawg", Port: port}}})
		if err != nil || !strings.Contains(out.String(), want) {
			t.Error(err, out)
		}
	}
	a, _ = begin(t, "")
	a.Connect = func(context.Context, *fleet.Node) (remote.Machine, error) {
		return bare{"OS Debian\nSYSTEMD yes\nARCH x86_64\nLISTEN udp 443 0.0.0.0:443 users:((\"caddy\",pid=9,fd=3))\n"}, nil
	}
	if _, err := a.AddServer(t.Context(), NewServer{Name: "Oslo", Address: "203.0.113.20", Entries: []NewEntry{{Protocol: "placebo", Port: 443, Fields: map[string]string{"http3": "true"}}}}); err != nil {
		t.Fatal(err)
	}
	if text := file(t, a); !strings.Contains(text, "http3: false") {
		t.Error("HTTP/3 on the port of another program:", text)
	}
}

func TestRemoveLostServer(t *testing.T) {
	a, _ := begin(t, one)
	if err := a.RemoveServer(t.Context(), "Warsaw", true); err != nil {
		t.Fatal(err)
	}
	f, err := fleet.Load(a.path())
	if err != nil || len(f.Nodes)+len(f.Routes) != 0 || len(f.Profiles) != 1 {
		t.Error(err, file(t, a))
	}
}

// A profile deleted by hand leaves a record, so that nobody gets its id and its keys.
func TestVanished(t *testing.T) {
	a, _ := begin(t, one)
	e, f, err := func() (*fleet.Editor, *fleet.Fleet, error) {
		done, err := a.open()
		if err != nil {
			t.Fatal(err)
		}
		defer done()
		return a.edit()
	}()
	if err != nil {
		t.Fatal(err)
	}
	recordVanished(e, f, &node.List{Profiles: []node.ListProfile{{ID: "gone", Revision: 4, Number: 9}, {ID: "anna"}}}, a.Now())
	f, _, err = e.Result()
	if err != nil || len(f.Removed) != 1 || f.Removed[0].ID != "gone" || f.Removed[0].Revision != 4 || f.Removed[0].Number != 9 {
		t.Error(err, f.Removed)
	}
}
