package fleet

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/only-ports/hopium/internal/problem"
)

// Difference is an object that is not the same in two descriptions.
type Difference struct {
	Action  string // + for a new one, - for one that is gone, ~ for a changed one
	Kind    string // server, entry, exit, filter, rules, route, group or profile
	ID      string
	Name    string
	Details []*problem.Error // what exactly has changed
}

// Diff tells in words what has changed between two descriptions.
func Diff(was, now *Fleet) []Difference {
	d := &differ{}
	pair(d, "server", was.Nodes, now.Nodes, func(n *Node) Object { return n.Object }, func(a, b *Node) {
		d.when(a.Address != b.Address, "changed-address", "address", b.Address)
		d.when(!reflect.DeepEqual(a.Fine, b.Fine), "changed-fine")
		d.when(a.SSH != b.SSH || a.HostKey != b.HostKey, "changed-ssh")
	})
	for _, n := range now.Nodes {
		old := was.Node(n.ID)
		if old == nil {
			old = &Node{} // what belongs to a new server is worth a line too
		}
		inside := func(o Object) Object {
			o.Name = n.Title() + ", " + o.Title()
			return o
		}
		pair(d, "entry", old.Entries, n.Entries, func(e *Entry) Object {
			o := e.Object
			if o.Name == "" {
				o.Name = e.Protocol
			}
			return inside(o)
		}, func(a, b *Entry) {
			d.when(!reflect.DeepEqual(a.Fine, b.Fine), "changed-fine")
			d.when(a.Port != b.Port, "changed-port", "port", b.Port)
			d.when(a.Protocol != b.Protocol || a.Links != b.Links || a.Revision != b.Revision || !maps.Equal(texts(a.Fields), texts(b.Fields)), "changed-settings")
		})
		pair(d, "exit", old.Exits, n.Exits, func(x *Exit) Object { return inside(x.Object) }, func(a, b *Exit) {
			d.when(a.Type != b.Type || a.Address != b.Address, "changed-address", "address", b.Address)
		})
	}
	pair(d, "filter", was.Filters, now.Filters, func(x *Filter) Object { return x.Object }, func(a, b *Filter) {
		d.when(!slices.Equal(a.Sites, b.Sites) || !slices.Equal(a.Addresses, b.Addresses) || a.File != b.File || a.URL != b.URL, "changed-list")
	})
	pair(d, "rules", was.RuleSets, now.RuleSets, func(x *RuleSet) Object { return x.Object }, func(a, b *RuleSet) {
		d.when(!sameRules(a.Rules, b.Rules), "changed-rules")
	})
	pair(d, "route", was.Routes, now.Routes, func(r *Route) Object { return r.Object }, func(a, b *Route) {
		d.when(!reflect.DeepEqual(a.Places, b.Places), "changed-places", "way", now.Path(b))
		d.when(!sameRules(a.Rules, b.Rules) || a.Rest != b.Rest, "changed-rules")
	})
	pair(d, "group", was.Groups, now.Groups, func(g *Group) Object { return g.Object }, func(a, b *Group) {
		d.when(!slices.Equal(a.Routes, b.Routes), "changed-routes")
		d.until(a.Until, b.Until)
		d.when(a.Traffic != b.Traffic, "changed-traffic")
	})
	pair(d, "profile", was.Profiles, now.Profiles, func(p *Profile) Object { return p.Object }, func(a, b *Profile) {
		d.when(a.Group != b.Group, "changed-group")
		d.when(!slices.Equal(a.Routes, b.Routes), "changed-routes")
		d.until(a.Until, b.Until)
		d.when(a.Traffic != b.Traffic, "changed-traffic")
		d.when(a.Revision != b.Revision, "changed-keys")
	})
	return d.out
}

type differ struct {
	out     []Difference
	details []*problem.Error
}

func (d *differ) when(is bool, code string, values ...any) {
	if is {
		d.details = append(d.details, problem.New(code, values...))
	}
}

func (d *differ) until(a, b time.Time) {
	switch {
	case a.Equal(b):
	case b.IsZero():
		d.when(true, "changed-no-end")
	default:
		d.when(true, "changed-until", "date", b.Format(time.DateOnly))
	}
}

func pair[T any](d *differ, kind string, was, now []T, object func(T) Object, compare func(a, b T)) {
	old := map[string]T{}
	for _, x := range was {
		old[object(x).ID] = x
	}
	for _, x := range now {
		o := object(x)
		before, known := old[o.ID]
		if !known {
			d.out = append(d.out, Difference{"+", kind, o.ID, o.Title(), nil})
			continue
		}
		delete(old, o.ID)
		d.details = nil
		b := object(before)
		d.when(b.Title() != o.Title(), "changed-name", "name", b.Title())
		d.when(!b.Off && o.Off, "changed-off")
		d.when(b.Off && !o.Off, "changed-on")
		compare(before, x)
		if len(d.details) > 0 {
			d.out = append(d.out, Difference{"~", kind, o.ID, o.Title(), d.details})
		}
	}
	for _, x := range was {
		if o := object(x); old != nil {
			if _, gone := old[o.ID]; gone {
				d.out = append(d.out, Difference{"-", kind, o.ID, o.Title(), nil})
			}
		}
	}
}

func texts(m map[string]Field) map[string]string {
	out := map[string]string{}
	for name, f := range m {
		out[name] = f.Text
	}
	return out
}

func sameRules(a, b []*Rule) bool {
	return slices.EqualFunc(a, b, func(x, y *Rule) bool { return x.Set == y.Set && x.Filter == y.Filter && x.Target == y.Target })
}

// Back returns the text of an older description that goes on from the present one. Everything is as it was then, but
// revisions of keys, permanent numbers, phones that have got their keys and records of removed profiles only grow.
func Back(old, now []byte) ([]byte, error) {
	e, err := EditBytes("version", old)
	if err != nil {
		return nil, err
	}
	was, err := Parse("version", old)
	if err != nil {
		return nil, err
	}
	present, err := Parse("version", now)
	if err != nil {
		return nil, err
	}
	for _, p := range present.Profiles {
		before := was.Profile(p.ID)
		if before == nil { // it came later, so now it is gone
			e.Record(p, time.Now())
			continue
		}
		if p.Revision > before.Revision {
			e.Set(p.Revision, "profiles", p.ID, "revision")
		}
		if p.Number > 0 {
			e.Set(p.Number, "profiles", p.ID, "number")
		}
		given := slices.Clone(before.Given)
		for _, phone := range p.Given {
			if !slices.Contains(given, phone) {
				given = append(given, phone)
			}
		}
		if slices.Sort(given); p.Revision == before.Revision && len(given) > 0 {
			e.Set(given, "profiles", p.ID, "phones_given")
		}
	}
	for _, x := range present.Removed {
		if before := was.Profile(x.ID); before != nil {
			if x.Revision > before.Revision {
				e.Set(x.Revision, "profiles", x.ID, "revision")
			}
			continue // it comes back
		}
		e.Record(&Profile{Object: Object{ID: x.ID}, Revision: x.Revision, Number: x.Number}, x.Date)
	}
	for _, r := range present.Routes {
		if was.Route(r.ID) != nil && r.Number > 0 {
			e.Set(r.Number, "routes", r.ID, "number")
		}
	}
	_, data, err := e.Result()
	return data, err
}
