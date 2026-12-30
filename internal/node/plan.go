package node

import (
	"cmp"
	"embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/programs"
)

//go:embed files
var files embed.FS

// Wanted is what a node should become.
type Wanted struct {
	Config      *Config
	Description []byte            // that the config was made from
	Xray, Gate  []byte            // programs for the processor of the node
	Data        map[string][]byte // the files that Config.Data names
}

type file struct {
	path string
	mode int
	data []byte
	sum  string
}

// Plan is what has to be done on a node. It fits only the state it was made for.
type Plan struct {
	ID      string
	Name    string   // of the node
	Changes []Change // for people
	Restart []string // units
	Cut     int      // how many profiles lose their connection for a moment
	First   bool     // Hopium was not here before
	Remove  bool     // nothing of Hopium stays

	want []file
	had  map[string]string
	port []Port
}

// Change is a line of a plan.
type Change struct {
	Action  Action
	Kind    string // program, settings, keys, lists, entry, route, link or profile
	Name    string
	Port    int              // of an entry
	Details []*problem.Error // what exactly, codes like those of problems
}

func (c Change) String() string {
	out := string(c.Action) + " " + c.Kind
	switch {
	case c.Kind == "program":
		out = string(c.Action) + " " + c.Name
	case c.Name != "":
		out += " " + c.Name
	}
	if c.Port != 0 {
		out += fmt.Sprint(" on port ", c.Port)
	}
	for i, d := range c.Details {
		out += []string{": ", ", "}[min(i, 1)] + d.Text()
	}
	return out
}

// Action is what happens to an object.
type Action string

// The actions.
const (
	Add    Action = "+"
	Delete Action = "-"
	Alter  Action = "~"
)

// Empty tells that there is nothing to do.
func (p *Plan) Empty() bool { return len(p.Changes) == 0 }

// OnlyLists tells that phones will learn about other servers and nothing else happens.
func (p *Plan) OnlyLists() bool { return len(p.Changes) == 1 && p.Changes[0].Kind == "lists" }

// Make compares a node with what it should be.
func Make(n *fleet.Node, s *State, w Wanted) (*Plan, error) {
	if !s.Systemd {
		return nil, problem.New("node-no-systemd", "node", n.Title(), "os", s.OS)
	}
	p := &Plan{Name: n.Title(), had: s.Files, First: s.List == nil}
	was := s.List
	if was == nil {
		was = &List{}
	}
	if w.Config.Empty {
		p.Remove = true
		if slices.ContainsFunc(slices.Collect(maps.Values(s.Files)), func(sum string) bool { return sum != "-" }) {
			p.Cut = len(was.Profiles)
			p.Changes = append([]Change{{Delete, "program", "Hopium", 0, about("plan-remove")}}, compare(was, &List{})...)
		}
		p.ID = p.hash()
		return p, nil
	}
	list := w.Config.List
	list.Hopium, list.Xray = programs.Version, programs.XrayVersion
	for _, port := range w.Config.Ports {
		if l := s.Taken(port); l != nil {
			by := l.Program
			if by == "" {
				by = "another program"
			}
			if slices.Contains(w.Config.Also, port) {
				return nil, problem.New("http3-port-taken", "node", n.Title(), "port", port.Port, "network", port.Network, "program", by)
			}
			return nil, problem.New("port-taken", "node", n.Title(), "port", port.Port, "network", port.Network, "program", by)
		}
	}
	p.port = w.Config.Ports
	p.want = []file{
		{path: xrayBinary, mode: 0o755, data: w.Xray}, {path: gateBinary, mode: 0o755, data: w.Gate},
		{path: unitDir + xrayUnit, mode: 0o644, data: unit(xrayUnit)}, {path: unitDir + gateUnit, mode: 0o644, data: unit(gateUnit)},
		{path: xrayConfig, mode: 0o640, data: w.Config.Xray}, {path: gateConfig, mode: 0o640, data: w.Config.Gate},
		{path: listFile, mode: 0o600, data: render(list)}, {path: description, mode: 0o600, data: w.Description},
	}
	for _, name := range w.Config.Data {
		p.want = append(p.want, file{path: libDir + name, mode: 0o644, data: w.Data[name]})
	}
	fresh := map[string]bool{}
	for i := range p.want {
		f := &p.want[i]
		f.sum = hash(f.data)
		if s.Files[f.path] != f.sum {
			fresh[f.path] = true
		}
	}
	for _, u := range []struct{ unit, program, was, now string }{
		{xrayUnit, xrayBinary, was.XrayShape, list.XrayShape}, {gateUnit, gateBinary, was.GateShape, list.GateShape},
	} {
		if u.unit == xrayUnit && slices.ContainsFunc(w.Config.Data, func(name string) bool { return fresh[libDir+name] }) ||
			fresh[u.program] || fresh[unitDir+u.unit] || u.was != u.now || !s.Units[u.unit].Active {
			p.Restart = append(p.Restart, u.unit)
		}
	}
	p.Changes = compare(was, &list)
	if p.First {
		p.Changes = append([]Change{{Add, "program", "Hopium", 0, about("plan-install", "version", programs.XrayVersion)}}, p.Changes...)
	} else {
		if len(p.Restart) > 0 {
			p.Cut = len(was.Profiles)
		}
		p.Changes = append(p.Changes, quiet(p, fresh, s, &list)...)
	}
	p.ID = p.hash()
	return p, nil
}

// about is one detail of a change.
func about(code string, values ...any) []*problem.Error {
	return []*problem.Error{problem.New(code, values...)}
}

func unit(name string) []byte {
	data, err := files.ReadFile("files/" + name)
	if err != nil {
		panic(err) // it is part of the program
	}
	return data
}

// quiet names changes that no list shows.
func quiet(p *Plan, fresh map[string]bool, s *State, now *List) []Change {
	var out []Change
	for _, x := range []struct{ name, path, unit string }{{"Xray", xrayBinary, xrayUnit}, {"gate", gateBinary, gateUnit}} {
		switch {
		case fresh[x.path]:
			out = append(out, Change{Alter, "program", x.name, 0, about("plan-version")})
		case fresh[unitDir+x.unit]:
			out = append(out, Change{Alter, "program", x.name, 0, about("plan-service")})
		case !s.Units[x.unit].Active:
			out = append(out, Change{Alter, "program", x.name, 0, about("plan-stopped")})
		}
	}
	if len(out)+len(p.Changes) > 0 {
		return out
	}
	switch {
	case len(p.Restart) > 0:
		out = append(out, Change{Alter, "settings", "", 0, about("plan-settings")})
	case fresh[gateConfig] && !fresh[xrayConfig] && s.List.Lists != now.Lists:
		out = append(out, Change{Alter, "lists", "", 0, about("plan-lists")})
	case fresh[xrayConfig] || fresh[gateConfig]:
		out = append(out, Change{Alter, "keys", "", 0, about("plan-keys")})
	}
	return out // records of what belongs to other nodes are renewed together with the next real change
}

// Compare tells what changes at a node between two configs and how many profiles lose the connection for a moment.
func Compare(was, now *Config) ([]Change, int) {
	out := compare(&was.List, &now.List)
	isRestart := was.List.XrayShape != now.List.XrayShape || was.List.GateShape != now.List.GateShape
	switch {
	case len(out) > 0:
	case isRestart:
		out = []Change{{Alter, "settings", "", 0, about("plan-settings")}}
	case string(was.Xray) != string(now.Xray) || string(was.Gate) != string(now.Gate):
		out = []Change{{Alter, "keys", "", 0, about("plan-keys")}}
	}
	if isRestart {
		return out, len(was.List.Profiles)
	}
	return out, 0
}

func compare(was, now *List) []Change {
	var out []Change
	out = append(out, differ(was.Entries, now.Entries, func(e ListEntry) string { return e.ID },
		func(e ListEntry) Change { return Change{Kind: "entry", Name: e.Protocol, Port: e.Port.Port} }, alteredEntry)...)
	out = append(out, differ(was.Routes, now.Routes, func(r ListRoute) string { return r.ID },
		func(r ListRoute) Change { return Change{Kind: "route", Name: cmp.Or(r.Name, r.ID)} },
		alteredRoute)...)
	out = append(out, differ(was.Links, now.Links, func(l ListLink) string { return l.From },
		func(l ListLink) Change { return Change{Kind: "link", Name: cmp.Or(l.Name, l.From)} },
		func(a, b ListLink) []*problem.Error { return nil })...)
	return append(out, differ(was.Profiles, now.Profiles, func(p ListProfile) string { return p.ID },
		func(p ListProfile) Change {
			c := Change{Kind: "profile", Name: cmp.Or(p.Name, p.ID)}
			if p.Until != "" {
				c.Details = about("plan-until", "date", p.Until)
			}
			return c
		}, alteredProfile)...)
}

func alteredEntry(a, b ListEntry) []*problem.Error {
	var out []*problem.Error
	switch {
	case a.Port != b.Port:
		out = about("plan-port", "port", a.Port.Port)
	case a.Revision != b.Revision || a.Protocol != b.Protocol:
		out = about("plan-entry-keys")
	case a.Settings != "" && a.Settings != b.Settings:
		out = about("plan-entry-settings", "settings", a.Settings)
	}
	if a.Edition != b.Edition {
		out = append(out, problem.New("plan-entry-edition", "edition", b.Edition))
	}
	if (a.Also == nil) != (b.Also == nil) {
		out = append(out, problem.New(map[bool]string{true: "plan-http3-on", false: "plan-http3-off"}[b.Also != nil]))
	}
	return out
}

func alteredRoute(a, b ListRoute) []*problem.Error {
	var out []*problem.Error
	if a.Way != b.Way {
		if b.Way == "" {
			out = append(out, problem.New("plan-way-here"))
		} else {
			out = append(out, problem.New("plan-way", "way", b.Way))
		}
	}
	if a.Rules != b.Rules {
		out = append(out, problem.New("plan-rules"))
	}
	return out
}

func alteredProfile(a, b ListProfile) []*problem.Error {
	var out []*problem.Error
	if a.Revision != b.Revision {
		out = append(out, problem.New("plan-profile-keys"))
	}
	if !slices.Equal(a.Routes, b.Routes) {
		out = append(out, problem.New("plan-routes", "routes", strings.Join(b.Routes, ", ")))
	}
	switch {
	case a.Until == b.Until:
	case b.Until == "":
		out = append(out, problem.New("plan-no-end"))
	default:
		out = append(out, problem.New("plan-until", "date", b.Until))
	}
	if a.Spent != b.Spent {
		out = append(out, problem.New(map[bool]string{true: "plan-spent", false: "plan-not-spent"}[b.Spent]))
	}
	if a.Name != b.Name {
		out = append(out, problem.New("plan-name", "name", cmp.Or(a.Name, a.ID)))
	}
	return out
}

func differ[T any](was, now []T, id func(T) string, show func(T) Change, altered func(a, b T) []*problem.Error) []Change {
	var out []Change
	old := map[string]T{}
	for _, x := range was {
		old[id(x)] = x
	}
	for _, x := range now {
		before, known := old[id(x)]
		delete(old, id(x))
		c := show(x)
		if !known {
			c.Action = Add
			out = append(out, c)
		} else if details := altered(before, x); len(details) > 0 {
			c.Action, c.Details = Alter, details
			out = append(out, c)
		}
	}
	for _, x := range was {
		if _, gone := old[id(x)]; gone {
			c := show(x)
			c.Action, c.Details = Delete, nil
			out = append(out, c)
		}
	}
	return out
}

func (p *Plan) hash() string {
	var b strings.Builder
	for _, path := range slices.Sorted(maps.Keys(p.had)) {
		fmt.Fprintln(&b, p.had[path], path)
	}
	for _, f := range p.want {
		fmt.Fprintln(&b, f.sum, f.mode, f.path)
	}
	fmt.Fprintln(&b, p.Restart, p.Remove)
	return hash([]byte(b.String()))
}
