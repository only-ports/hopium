package demo

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/problem"
)

// The made-up servers go the same way as real ones: a look, a plan, applying and a look that finds nothing to do.
func TestWorld(t *testing.T) {
	a := &app.App{Dir: t.TempDir(), In: bufio.NewReader(strings.NewReader("")), Out: io.Discard, Yes: true, Mute: true, Now: time.Now}
	New(0).Use(a)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(a.Prepare())
	id, err := a.AddServer(t.Context(), app.NewServer{Name: "Warsaw", Address: "203.0.113.98", Entries: []app.NewEntry{{}, {Protocol: "amneziawg"}}})
	ok(err)
	if err := a.ApplyPlan(t.Context(), id, ""); problem.Code(err) != "apply-returned" {
		t.Error("the first installation has to fail at this address:", err)
	}
	ok(a.ApplyPlan(t.Context(), id, ""))
	codes := func() string {
		seen, err := a.Look(t.Context(), id)
		ok(err)
		if seen.Trouble != nil || !seen.Plan.Empty() {
			t.Fatalf("%+v", seen)
		}
		var out []string
		for _, x := range seen.Advice {
			out = append(out, x.Code)
		}
		return strings.Join(out, " ")
	}
	if got := codes(); got != "advice-firewall advice-bbr" {
		t.Error(got)
	}
	ok(a.Improve(t.Context(), id, "advice-firewall"))
	ok(a.Improve(t.Context(), id, "advice-bbr"))
	if got := codes(); got != "advice-udp" {
		t.Error(got)
	}
	who, err := a.AddProfile(t.Context(), app.NewProfile{Name: "Anna"})
	ok(err)
	codes()
	if used, err := a.Arrives(t.Context(), who); err != nil || !used {
		t.Error(used, err)
	}
	ok(a.RemoveServer(t.Context(), id, false))
	if _, err := a.AddServer(t.Context(), app.NewServer{Name: "Oslo", Address: "203.0.113.99"}); problem.Code(err) != "ssh-unreachable" {
		t.Error(err)
	}
}

// Nothing answers yet on a port that waits for applying, and that is not a trouble.
func TestWaitingPort(t *testing.T) {
	a := &app.App{Dir: t.TempDir(), In: bufio.NewReader(strings.NewReader("")), Out: io.Discard, Yes: true, Mute: true, Now: time.Now}
	New(0).Use(a)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(a.Prepare())
	id, err := a.AddServer(t.Context(), app.NewServer{Name: "Warsaw", Address: "203.0.113.10", Entries: []app.NewEntry{{}}})
	ok(err)
	ok(a.ApplyPlan(t.Context(), id, ""))
	ok(a.Improve(t.Context(), id, "advice-firewall"))
	before, err := a.Look(t.Context(), id)
	ok(err)
	ok(a.AddEntry(t.Context(), app.NewEntry{Server: id, Protocol: "vless", Port: 2053}))
	ok(a.Improve(t.Context(), id, "advice-firewall")) // so the firewall is not the reason
	after, err := a.Look(t.Context(), id)
	ok(err)
	if after.Plan.Empty() || len(after.Advice) != len(before.Advice) {
		t.Errorf("%v, before %v", after.Advice, before.Advice)
	}
}

// Phones learn from one server what has changed on another, but only when it is really there.
func TestLists(t *testing.T) {
	a := &app.App{Dir: t.TempDir(), In: bufio.NewReader(strings.NewReader("")), Out: io.Discard, Yes: true, Mute: true, Now: time.Now}
	w := New(0)
	w.Use(a)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add := func(name, address string, entries ...app.NewEntry) string {
		t.Helper()
		id, err := a.AddServer(t.Context(), app.NewServer{Name: name, Address: address, Entries: entries, Route: name})
		ok(err)
		return id
	}
	ok(a.Prepare())
	first := add("Warsaw", "203.0.113.1", app.NewEntry{Protocol: "placebo", Port: 8443}, app.NewEntry{Protocol: "amneziawg", Port: 443})
	ok(a.ApplyPlan(t.Context(), first, ""))
	who, err := a.AddProfile(t.Context(), app.NewProfile{Name: "Anna"})
	ok(err)
	known := func(address string) string {
		t.Helper()
		m := w.machine(address)
		m.mu.Lock()
		defer m.mu.Unlock()
		var c gateconfig.Config
		ok(json.Unmarshal([]byte(m.files["/etc/hopium-node/gate.json"]), &c))
		var out []string
		for _, s := range c.Lists[who].Servers {
			text := s.Text
			if len(s.Phones) > 0 {
				_, text, _ = strings.Cut(s.Phones[0], "Endpoint = ")
			}
			_, text, _ = strings.Cut("@"+text, "203.")
			out = append(out, s.Title+" 203."+strings.FieldsFunc(text, func(r rune) bool { return r == '?' || r == '\n' })[0])
		}
		return strings.Join(out, ", ")
	}
	const own = "Warsaw Placebo 203.0.113.1:8443, Warsaw AmneziaWG 203.0.113.1:443"
	if got := known("203.0.113.1"); got != own {
		t.Fatal(got)
	}

	second := add("Oslo", "203.0.113.2", app.NewEntry{Protocol: "placebo", Port: 443})
	if got := known("203.0.113.1"); got != own {
		t.Error("a server that is not there yet:", got)
	}
	ok(a.ApplyPlan(t.Context(), second, ""))
	const both = own + ", Oslo 203.0.113.2:443"
	if got := known("203.0.113.1"); got != both {
		t.Error("the first server does not know the second:", got)
	}
	if got := known("203.0.113.2"); got != both {
		t.Error("the second server does not know the first:", got)
	}

	f, _, err := a.Read()
	ok(err)
	entry := f.Node(second).Entries[0].ID
	ok(a.EditEntry(t.Context(), second, entry, app.EntryEdit{Port: 9443}))
	seen, err := a.Look(t.Context(), first)
	ok(err)
	if got := known("203.0.113.1"); got != both || !seen.Plan.Empty() {
		t.Error("a change that waits on another server:", got, seen.Plan.Changes)
	}
	seen, err = a.Look(t.Context(), second)
	ok(err)
	ok(a.ApplyPlan(t.Context(), second, seen.Plan.ID))
	const moved = own + ", Oslo 203.0.113.2:9443"
	if got := known("203.0.113.1"); got != moved {
		t.Error("a new port:", got)
	}

	third := add("Rome", "203.0.113.3", app.NewEntry{Protocol: "placebo", Port: 443})
	ok(a.ApplyPlan(t.Context(), third, ""))
	if got := known("203.0.113.3"); got != "" {
		t.Error("only two servers hold the keys of the others:", got)
	}
	ok(a.RemoveServer(t.Context(), second, true))
	if got := known("203.0.113.1"); got != own+", Rome 203.0.113.3:443" {
		t.Error("a removed server:", got)
	}
	if got := known("203.0.113.3"); got != own+", Rome 203.0.113.3:443" {
		t.Error("the next one takes the place of the removed:", got)
	}
}
