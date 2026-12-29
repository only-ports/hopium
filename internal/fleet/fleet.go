// Package fleet reads and edits hopium.yaml, the description of everything the owner has decided.
package fleet

import (
	"slices"
	"time"
)

// FormatVersion is the version of hopium.yaml.
const FormatVersion = 1

// Fleet is what hopium.yaml says. Objects stand in the order of the file.
type Fleet struct {
	Version  int
	Nodes    []*Node
	Filters  []*Filter
	RuleSets []*RuleSet
	Routes   []*Route
	Groups   []*Group
	Profiles []*Profile
	Removed  []*Removed

	file string
}

// Object is what all objects have in common.
type Object struct {
	ID   string
	Name string
	Note string
	Off  bool
	Line int // in the file
}

// Title is how the interface calls the object.
func (o Object) Title() string {
	if o.Name != "" {
		return o.Name
	}
	return o.ID
}

// Node is a machine Hopium manages.
type Node struct {
	Object
	Address string // for clients
	SSH     string // user@host:port
	HostKey string // SHA256:..., confirmed by the owner
	Entries []*Entry
	Exits   []*Exit
	Fine    Fine
}

// Entry is a way into a node.
type Entry struct {
	Object
	Protocol string
	Port     int
	Revision int              // of its keys
	Links    bool             // other nodes come in here and not through the usual one
	Fields   map[string]Field // of the protocol
	Fine     Fine
}

// EntryFields are the fields of an entry that do not belong to its protocol.
var EntryFields = []string{"name", "note", "off", "protocol", "port", "revision", "links", "xray"}

// Field is a setting of a protocol as it stands in the file.
type Field struct {
	Text string
	Line int
}

// Route is the places traffic goes through, in order.
type Route struct {
	Object
	Places [][]string // ids of nodes, the first that works stands at the place
	Rules  []*Rule    // the first that fits counts
	Rest   Target     // for what no rule knows
	Number int        // permanent, addresses of WireGuard are made from it
}

// Group is profiles with common routes.
type Group struct {
	Object
	Routes  []string
	Until   time.Time // the last day of every profile without a date of its own
	Traffic Traffic   // of all profiles together
}

// Traffic is a limit, for a calendar month in UTC or once for good. Zero bytes are no limit.
type Traffic struct {
	Bytes int64
	Once  bool
}

// Profile is what a person receives.
type Profile struct {
	Object
	Group    string
	Routes   []string // instead of those of the group
	Until    time.Time
	Traffic  Traffic
	Revision int   // of the keys, from 1
	Number   int   // permanent, addresses of WireGuard are made from it
	Given    []int // phones whose own key was handed out as a file or a code
}

// Removed is a short record of a profile that is no more. Its id is not used again.
type Removed struct {
	ID       string
	Revision int
	Number   int
	Date     time.Time
	Line     int
}

// Node returns the node with this id or nil.
func (f *Fleet) Node(id string) *Node {
	return find(f.Nodes, func(n *Node) bool { return n.ID == id })
}

// Route returns the route with this id or nil.
func (f *Fleet) Route(id string) *Route {
	return find(f.Routes, func(r *Route) bool { return r.ID == id })
}

// Group returns the group with this id or nil.
func (f *Fleet) Group(id string) *Group {
	return find(f.Groups, func(g *Group) bool { return g.ID == id })
}

// Profile returns the profile with this id or nil.
func (f *Fleet) Profile(id string) *Profile {
	return find(f.Profiles, func(p *Profile) bool { return p.ID == id })
}

func find[T any](list []*T, match func(*T) bool) *T {
	if i := slices.IndexFunc(list, match); i >= 0 {
		return list[i]
	}
	return nil
}

// RoutesOf returns the switched on routes of a profile, or none if the profile is off.
func (f *Fleet) RoutesOf(p *Profile) []*Route {
	if p.Off {
		return nil
	}
	ids := p.Routes
	if p.Group != "" {
		g := f.Group(p.Group)
		if g.Off {
			return nil
		}
		if ids == nil {
			ids = g.Routes
		}
	}
	var out []*Route
	for _, id := range ids {
		if r := f.Route(id); !r.Off {
			out = append(out, r)
		}
	}
	return out
}

// UntilOf returns the last day of a profile, its own one or that of the group. It is zero when there is no end.
func (f *Fleet) UntilOf(p *Profile) time.Time {
	if g := f.Group(p.Group); p.Until.IsZero() && g != nil {
		return g.Until
	}
	return p.Until
}

// Active returns the switched on entries of a node.
func (n *Node) Active() []*Entry {
	if n.Off {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(n.Entries), func(e *Entry) bool { return e.Off })
}

// Use is a profile that enters a node by one of its routes.
type Use struct {
	Profile *Profile
	Route   *Route
}

// Name is how the programs on a node call the profile. Rules and counting rest on this form.
func (u Use) Name() string { return u.Profile.ID + "|" + u.Route.ID }

// Uses returns who enters at a node.
func (f *Fleet) Uses(n *Node) []Use {
	var out []Use
	for _, p := range f.Profiles {
		for _, r := range f.RoutesOf(p) {
			if slices.Contains(r.Places[0], n.ID) {
				out = append(out, Use{p, r})
			}
		}
	}
	return out
}
