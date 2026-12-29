package fleet

import (
	"slices"
	"strings"
)

// Words that stand for a place of any route.
const (
	First = "first"
	Last  = "last"
)

// Exit is a way out of a node besides its own address.
type Exit struct {
	Object
	Type    string // one of ExitTypes
	Address string // of a proxy with its port, or one more of the node itself
}

// ExitTypes are the known kinds of exits.
var ExitTypes = []string{ExitSOCKS, ExitHTTP, ExitAddress}

// The kinds of exits.
const (
	ExitSOCKS   = "socks"
	ExitHTTP    = "http"
	ExitAddress = "address"
)

// Filter is a named list of sites and addresses. It says nothing about what to do with them.
type Filter struct {
	Object
	Sites     []string // example.net with everything under it, or full:, keyword:, regexp:, geosite:
	Addresses []string // networks, or geoip:
	File      string   // more of both, next to hopium.yaml
	URL       string   // the same from the network
}

// RuleSet is rules with a name that several routes share.
type RuleSet struct {
	Object
	Rules []*Rule
}

// Rule is a filter and what to do with it. In a route it may be a whole set instead.
type Rule struct {
	Set    string
	Filter string
	Target Target
	Line   int
}

// Target is where traffic leaves the fleet. An empty one is the last place of the route.
type Target struct {
	Block bool
	Leave string // First, Last or the id of a node
	Exit  string // the id of an exit, its node follows from it
}

// Way is how traffic goes on from a node: over the next places and out at the last of them. Nodes at a place
// stand in the order of preference.
type Way struct {
	Next  [][]string
	Exit  string
	Block bool
}

// Here tells that traffic leaves at the node itself.
func (w Way) Here() bool { return !w.Block && len(w.Next) == 0 }

// Key names a way. The same way always has the same key.
func (w Way) Key() string {
	if w.Block {
		return "block"
	}
	var places []string
	for _, p := range w.Next {
		places = append(places, strings.Join(p, "+"))
	}
	return strings.Join(places, ">") + "=" + w.Exit
}

// After is the way from the next place on.
func (w Way) After() Way { return Way{Next: w.Next[1:], Exit: w.Exit} }

// Exit returns the exit with this id and its node, or nil.
func (f *Fleet) Exit(id string) (*Exit, *Node) {
	for _, n := range f.Nodes {
		if x := find(n.Exits, func(x *Exit) bool { return x.ID == id }); x != nil {
			return x, n
		}
	}
	return nil, nil
}

// Filter returns the filter with this id or nil.
func (f *Fleet) Filter(id string) *Filter {
	return find(f.Filters, func(x *Filter) bool { return x.ID == id })
}

// RuleSet returns the rule set with this id or nil.
func (f *Fleet) RuleSet(id string) *RuleSet {
	return find(f.RuleSets, func(x *RuleSet) bool { return x.ID == id })
}

// Starts returns the nodes a route can start at. Apps change between them.
func (f *Fleet) Starts(r *Route) []*Node {
	var out []*Node
	for _, id := range r.Places[0] {
		out = append(out, f.Node(id))
	}
	return out
}

// Rules returns the rules of a route in the order they are tried, with those of its sets.
func (f *Fleet) Rules(r *Route) []*Rule {
	var out []*Rule
	for _, x := range r.Rules {
		some := []*Rule{x}
		if x.Set != "" {
			if some = nil; !f.RuleSet(x.Set).Off {
				some = f.RuleSet(x.Set).Rules
			}
		}
		for _, x := range some {
			if !f.Filter(x.Filter).Off {
				out = append(out, x)
			}
		}
	}
	return out
}

// Way returns how a route goes on from one of its first nodes to a target. When nobody can carry traffic at a
// place, or its exit is switched off, it ends: it never leaves some other way by itself.
func (f *Fleet) Way(r *Route, from *Node, t Target) Way {
	leave := t.Leave
	if t.Exit != "" {
		x, n := f.Exit(t.Exit)
		if leave = n.ID; x.Off {
			return Way{Block: true}
		}
	}
	w := Way{Block: t.Block, Exit: t.Exit}
	switch {
	case t.Block, leave == First:
	case leave == "", leave == Last:
		w.Next = r.Places[1:]
	case leave == from.ID:
	default:
		at := r.At(leave)
		if at > 0 {
			w.Next = slices.Clone(r.Places[1:at])
		}
		w.Next = append(w.Next, []string{leave})
	}
	var alive [][]string
	for _, place := range w.Next {
		some := slices.DeleteFunc(slices.Clone(place), func(id string) bool { return f.Node(id).Off })
		if len(some) == 0 {
			return Way{Block: true}
		}
		alive = append(alive, some)
	}
	w.Next = alive
	return w
}

// At returns the number of the place where a node stands in a route, or -1.
func (r *Route) At(node string) int {
	return slices.IndexFunc(r.Places, func(place []string) bool { return slices.Contains(place, node) })
}

// Arrival is traffic that comes to a node from another one.
type Arrival struct {
	From *Node
	Way  Way // from here on
}

// Arrivals returns what other nodes send to a node, every way of every sender once.
func (f *Fleet) Arrivals(to *Node) []Arrival {
	var out []Arrival
	var follow func(from *Node, w Way)
	follow = func(from *Node, w Way) {
		if w.Block || len(w.Next) == 0 {
			return
		}
		for _, id := range w.Next[0] {
			n, rest := f.Node(id), w.After()
			known := func(a Arrival) bool { return a.From == from && a.Way.Key() == rest.Key() }
			if n == to && !slices.ContainsFunc(out, known) {
				out = append(out, Arrival{from, rest})
			}
			follow(n, rest)
		}
	}
	for _, r := range f.Routes {
		if r.Off {
			continue
		}
		for _, n := range f.Starts(r) {
			if n.Off {
				continue
			}
			for _, x := range f.Rules(r) {
				follow(n, f.Way(r, n, x.Target))
			}
			follow(n, f.Way(r, n, r.Rest))
		}
	}
	return out
}

// Order returns nodes so that the one that receives traffic of others stands before those who send it. New links
// between nodes work as soon as the sender has changed.
func (f *Fleet) Order() []*Node {
	var out []*Node
	seen := map[*Node]bool{}
	var visit func(n *Node)
	visit = func(n *Node) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, to := range f.Nodes {
			if slices.ContainsFunc(f.Arrivals(to), func(a Arrival) bool { return a.From == n }) {
				visit(to)
			}
		}
		out = append(out, n)
	}
	for _, n := range f.Nodes {
		visit(n)
	}
	return out
}

// Path shows the places of a route with the names of nodes.
func (f *Fleet) Path(r *Route) string {
	var places []string
	for _, place := range r.Places {
		var names []string
		for _, id := range place {
			names = append(names, f.Node(id).Title())
		}
		places = append(places, strings.Join(names, " / "))
	}
	return strings.Join(places, " > ")
}

// Name returns how people call an object, or nothing when there is none with this id.
func (f *Fleet) Name(id string) string {
	var all []Object
	for _, n := range f.Nodes {
		all = append(all, n.Object)
		for _, x := range n.Exits {
			all = append(all, x.Object)
		}
	}
	for _, x := range f.Filters {
		all = append(all, x.Object)
	}
	for _, x := range f.RuleSets {
		all = append(all, x.Object)
	}
	for _, x := range f.Routes {
		all = append(all, x.Object)
	}
	for _, x := range f.Groups {
		all = append(all, x.Object)
	}
	for _, x := range f.Profiles {
		all = append(all, x.Object)
	}
	if i := slices.IndexFunc(all, func(o Object) bool { return o.ID == id }); i >= 0 {
		return all[i].Title()
	}
	return ""
}
