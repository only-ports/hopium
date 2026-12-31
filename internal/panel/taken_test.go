package panel_test

import (
	"slices"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/gateconfig"
)

// Whoever sets a server up sees what is being done, also after a restart of the panel.
func TestStepsOfAJob(t *testing.T) {
	b, first, second := two(t, time.Now())
	codes := func(id string) (out []string) {
		for _, s := range b.server(id).Job.Steps {
			if s.Ended < s.Started || s.IsTrouble {
				t.Errorf("%+v", s)
			}
			out = append(out, s.Code)
		}
		return
	}
	want := []string{"connect", "state", "programs", "sites", "upload", "check", "files", "restart", "ports", "people"}
	got := codes(first)
	if !slices.Equal(got[:min(len(got), len(want))], want) || got[len(got)-1] != "look" {
		t.Error(got)
	}
	if got := codes(second); !slices.Contains(got, "look") {
		t.Error(got)
	}
	for _, s := range b.server(first).Job.Steps {
		if s.Code == "upload" && (s.Values["size"] == "" || s.Values["sent"] != s.Values["size"]) {
			t.Error(s.Values)
		}
	}
	b.start()
	if after := codes(first); !slices.Equal(after, got) {
		t.Error("forgotten:", after)
	}
}

// The panel knows which apps have the present settings.
func TestTaken(t *testing.T) {
	b, first, _ := two(t, time.Now())
	call[api.None](b, "POST /servers/"+first+"/entries", api.NewEntry{Protocol: "placebo", Port: 8443})
	b.settle()
	id := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Anna", Group: b.state().Groups[0].ID}).ID
	mark := b.p.Marks()[id]
	if mark == "" {
		t.Fatal("no list for the profile")
	}
	taken := func() []api.Taken {
		for _, x := range b.state().Profiles {
			if x.ID == id {
				return x.Taken
			}
		}
		return nil
	}
	if got := taken(); len(got) != 0 {
		t.Error(got)
	}
	b.p.Took(map[string]map[string]gateconfig.Taken{id: {"2": {At: 200, Mark: mark}, gateconfig.ByPage: {At: 100, Mark: "old"}}, "gone": {"1": {At: 1}}})
	b.p.Took(map[string]map[string]gateconfig.Taken{id: {"2": {At: 150, Mark: "old"}}}) // another server has seen it before that
	want := []api.Taken{{Page: true, At: 100}, {Phone: 2, At: 200, Fresh: true}}
	if got := taken(); !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
	b.start()
	if got := taken(); !slices.Equal(got, want) {
		t.Errorf("forgotten: %+v", got)
	}
	call[api.None](b, "POST /servers/"+first+"/entries", api.NewEntry{Protocol: "vless", Port: 2053})
	if got := taken(); !slices.Equal(got, want) {
		t.Error("nothing is applied yet, so nothing is new for apps")
	}
	b.settle()
	if got := taken(); len(got) != 2 || got[1].Fresh {
		t.Errorf("an old list looks new: %+v", got)
	}
}
