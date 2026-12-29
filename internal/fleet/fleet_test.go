package fleet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/problem"
)

const small = `version: 1
nodes:
  warsaw-4f2k: # paid until March
    name: Warsaw
    address: 203.0.113.10
    entries:
      vless-8c1m: {protocol: vless, port: 443, site: www.example.com}
routes:
  home-2x5j:
    places: [warsaw-4f2k]
groups:
  family-4t9d:
    routes: [home-2x5j]
profiles:
  anna-7k3f:
    name: Anna
    group: family-4t9d
    until: 2027-03-01
`

func parse(t *testing.T, text string) *Fleet {
	t.Helper()
	f, err := Parse("hopium.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestParse(t *testing.T) {
	f := parse(t, small)
	n := f.Node("warsaw-4f2k")
	if n.SSH != "root@203.0.113.10:22" || n.Entries[0].Fields["site"].Text != "www.example.com" || n.Entries[0].Revision != 1 {
		t.Errorf("%+v %+v", n, n.Entries[0])
	}
	uses := f.Uses(n)
	if len(uses) != 1 || uses[0].Name() != "anna-7k3f|home-2x5j" || !uses[0].Profile.Until.Equal(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("%+v", uses)
	}
	for _, off := range []string{"  anna-7k3f:\n", "  family-4t9d:\n", "  home-2x5j:\n"} {
		if f := parse(t, strings.Replace(small, off, off+"    off: true\n", 1)); len(f.Uses(f.Node("warsaw-4f2k"))) != 0 {
			t.Errorf("still used with off at %s", off)
		}
	}
}

func TestMistakes(t *testing.T) {
	for _, c := range []struct {
		old, new, code string
		line           int
	}{
		{"port: 443", "prot: 443", "entry-incomplete", 7},
		{"    address: 203", "    adress: 203", "field-unknown", 5},
		{"port: 443", "port: 99999", "field-not-number", 7},
		{"port: 443", "port: 443, port: 444", "file-twice", 7},
		{"203.0.113.10", "not a host", "node-address", 3},
		{"203.0.113.10", "203.0.113.10\n    host_key: abc", "node-host-key", 3},
		{"203.0.113.10", "203.0.113.10\n    ssh: a b@c", "node-ssh", 3},
		{"  anna-7k3f:", "  Anna:", "id-wrong", 15},
		{"places: [warsaw-4f2k]", "places: [paris]", "route-node", 9},
		{"places: [warsaw-4f2k]", "places: []", "route-empty", 9},
		{"places: [warsaw-4f2k]", "places: warsaw-4f2k", "field-not-list", 10},
		{"places: [warsaw-4f2k]", "places: [[warsaw-4f2k, warsaw-4f2k]]", "route-node-twice", 9},
		{"places: [warsaw-4f2k]", "places: [warsaw-4f2k]\n    rest: {exit: office}", "exit-unknown", 9},
		{"group: family-4t9d", "group: friends", "profile-group", 15},
		{"group: family-4t9d", "note: alone", "profile-routes", 15},
		{"group: family-4t9d", "routes: [home-2x5j, home-2x5j]", "route-twice", 15},
		{"group: family-4t9d", "routes: [nowhere]", "unknown-route", 15},
		{"2027-03-01", "soon", "field-not-date", 18},
		{"2027-03-01", "2027-03-01\n    off: maybe", "field-not-flag", 19},
		{"2027-03-01", "2027-03-01\nremoved:\n  anna-7k3f: {revision: 1}", "id-used-before", 15},
		{"2027-03-01", "2027-03-01\n    number: 1\nremoved:\n  bob-1: {number: 1}", "number-taken", 21},
		{"name: Warsaw", "name: &x Warsaw", "file-anchor", 4},
		{"name: Warsaw", "name: [", "file-syntax", 0},
		{"name: Warsaw", "name: [a]", "field-not-text", 4},
		{"version: 1", "version: 2", "version-unknown", 1},
		{small, "# nothing", "file-empty", 0},
		{small, "hello", "file-not-fields", 1},
	} {
		text := strings.Replace(small, c.old, c.new, 1)
		_, err := Parse("hopium.yaml", []byte(text))
		list, ok := err.(problem.List)
		if !ok || list[0].Code != c.code || c.line > 0 && list[0].Line != c.line {
			t.Errorf("%q: want %s in line %d, got: %v", c.new, c.code, c.line, err)
			continue
		}
		if text := list[0].Text(); strings.ContainsAny(text, "{}") {
			t.Errorf("a value is missing: %s", text)
		}
	}
}

// All mistakes are shown at once.
func TestSeveralMistakes(t *testing.T) {
	text := strings.NewReplacer("port: 443", "port: x", "    group:", "    grop:").Replace(small)
	_, err := Parse("hopium.yaml", []byte(text))
	if list, _ := err.(problem.List); len(list) != 2 || list[0].Line != 7 || list[1].Line != 17 {
		t.Error(err)
	}
}

// The full example has the final shape: everything in it is known, and only what is not built yet is refused.
func TestExample(t *testing.T) {
	data, err := os.ReadFile("../../hopium.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse("hopium.example.yaml", data)
	for _, p := range err.(problem.List) {
		if p.Code != "not-built-yet" {
			t.Error(p)
		}
	}
}

func TestEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hopium.yaml")
	if err := os.WriteFile(path, []byte(small), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	e.Set("Fast: one", "nodes", "warsaw-4f2k", "name")
	e.Set("Bob", "profiles", "bob-2b2b", "name")
	e.Set([]string{"home-2x5j"}, "profiles", "bob-2b2b", "routes")
	e.Set(time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), "profiles", "bob-2b2b", "until")
	f, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	if !e.Number(f) {
		t.Error("no numbers")
	}
	if f, err = e.Save(); err != nil {
		t.Fatal(err)
	}
	if f.Profile("anna-7k3f").Number != 1 || f.Profile("bob-2b2b").Number != 2 || f.Route("home-2x5j").Number != 1 || e.Number(f) {
		t.Errorf("%+v %+v", f.Profiles[0], f.Profiles[1])
	}
	e.Forget(f.Profile("bob-2b2b"), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC))
	if f, err = e.Save(); err != nil {
		t.Fatal(err)
	}
	if len(f.Removed) != 1 || f.Removed[0].Number != 2 || f.Profile("bob-2b2b") != nil {
		t.Errorf("%+v", f.Removed)
	}
	e.Set("Carl", "profiles", "carl-3c3c", "name")
	e.Set("family-4t9d", "profiles", "carl-3c3c", "group")
	if f, err = e.Save(); err != nil {
		t.Fatal(err)
	}
	e.Number(f)
	if f, err = e.Save(); err != nil || f.Profile("carl-3c3c").Number != 3 {
		t.Error("the number of a removed profile was given out again", err)
	}
	data, _ := os.ReadFile(path)
	if text := string(data); !strings.Contains(text, "# paid until March") || !strings.Contains(text, "'Fast: one'") {
		t.Error(text)
	}
	if err := os.WriteFile(path, []byte(small+"# more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Set("x", "nodes", "warsaw-4f2k", "note")
	if _, err := e.Save(); problem.Code(err) != "file-changed" {
		t.Error("an edit of somebody else was lost", err)
	}
}

func TestNewID(t *testing.T) {
	for name, want := range map[string]string{"Anna": "anna-", "Fast one!": "fast-one-", "Łódź 2": "odz-2-", "Zoë": "zoe-", "家": "profile-", "42": "profile-",
		strings.Repeat("long ", 30): "long-long-long-long-long-long-"} {
		id := NewID(name, "profile")
		if !strings.HasPrefix(id, want) || len(id) != len(want)+4 || !idPattern.MatchString(id) || len(id) > maxID {
			t.Errorf("%s: %s", name, id)
		}
	}
	if NewID("Anna", "") == NewID("Anna", "") {
		t.Error("two ids are the same")
	}
}
