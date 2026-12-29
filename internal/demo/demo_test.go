package demo

import (
	"bufio"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/app"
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
