package fleet

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/only-ports/hopium/internal/problem"
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	linePattern = regexp.MustCompile(`line (\d+)`)
	hostPattern = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z0-9-]*[a-zA-Z][a-zA-Z0-9-]*$`)
	listPattern = regexp.MustCompile(`^!?[a-zA-Z0-9_-]+(@!?[a-zA-Z0-9_-]+)?$`)
	keyPattern  = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
)

// Names of sites, also with letters of any alphabet and an underscore.
var domainPattern = regexp.MustCompile(`^[\p{L}\p{N}_]([\p{L}\p{N}\p{M}_-]*[\p{L}\p{N}\p{M}_])?(\.[\p{L}\p{N}_]([\p{L}\p{N}\p{M}_-]*[\p{L}\p{N}\p{M}_])?)*$`)

const maxID = 40

// Load reads and checks a file.
func Load(path string) (*Fleet, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, problem.New("file-missing", "path", path)
	}
	if err != nil {
		return nil, err
	}
	return Parse(filepath.Base(path), data)
}

// Parse reads and checks a description. The error is a problem.List with a line for every mistake.
func Parse(name string, data []byte) (*Fleet, error) {
	root, err := tree(name, data)
	if err != nil {
		return nil, err
	}
	r := &reader{file: name}
	f := &Fleet{file: name}
	r.plain(root)
	if len(r.problems) == 0 {
		r.fleet(root, f)
	}
	if len(r.problems) == 0 {
		r.check(f)
	}
	return f, r.problems.Err()
}

// Problem returns a problem at a line of the file the fleet was read from.
func (f *Fleet) Problem(line int, code string, values ...any) *problem.Error {
	return problem.New(code, values...).At(f.file, line)
}

func tree(name string, data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		line := 0
		if m := linePattern.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		detail := strings.TrimSpace(err.Error()[strings.LastIndex(err.Error(), ": ")+1:])
		return nil, problem.List{problem.New("file-syntax", "detail", detail).At(name, line)}
	}
	if len(doc.Content) == 0 {
		return nil, problem.List{problem.New("file-empty").At(name, 0)}
	}
	return doc.Content[0], nil
}

// reader collects all mistakes instead of stopping at the first one.
type reader struct {
	file     string
	problems problem.List
}

func (r *reader) bad(n *yaml.Node, code string, values ...any) {
	r.at(n.Line, code, values...)
}

func (r *reader) at(line int, code string, values ...any) {
	r.problems = append(r.problems, problem.New(code, values...).At(r.file, line))
}

// plain refuses what Hopium could not edit safely, and keys written twice.
func (r *reader) plain(n *yaml.Node) {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		r.bad(n, "file-anchor")
		return
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]int{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Value == "<<" {
				r.bad(key, "file-anchor")
			}
			if first := seen[key.Value]; first > 0 {
				r.bad(key, "file-twice", "field", key.Value, "line", first)
			}
			seen[key.Value] = key.Line
		}
	}
	for _, c := range n.Content {
		r.plain(c)
	}
}

type fields map[string]func(*yaml.Node)

// object reads an object with known fields. Others go to rest, or are mistakes.
func (r *reader) object(n *yaml.Node, known fields, rest func(name string, value *yaml.Node)) {
	if n.Kind != yaml.MappingNode {
		r.bad(n, "file-not-fields")
		return
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		switch read := known[key.Value]; {
		case read != nil:
			read(value)
		case rest != nil:
			rest(key.Value, value)
		default:
			r.at(key.Line, "field-unknown", "field", key.Value, "known", strings.Join(sortedKeys(known), ", "))
		}
	}
}

// each reads objects by their ids.
func (r *reader) each(read func(id string, line int, value *yaml.Node)) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if empty(n) {
			return
		}
		if n.Kind != yaml.MappingNode {
			r.bad(n, "file-not-fields")
			return
		}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if !idPattern.MatchString(key.Value) || len(key.Value) > maxID {
				r.bad(key, "id-wrong", "id", key.Value)
			}
			read(key.Value, key.Line, n.Content[i+1])
		}
	}
}

func (r *reader) later(what string) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if !empty(n) {
			r.bad(n, "not-built-yet", "what", what)
		}
	}
}

func empty(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null" || n.Kind != yaml.ScalarNode && len(n.Content) == 0
}

func (r *reader) text(to *string) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
			r.bad(n, "field-not-text")
			return
		}
		*to = n.Value
	}
}

func (r *reader) number(to *int, low, high int) func(*yaml.Node) {
	return func(n *yaml.Node) {
		v, err := strconv.Atoi(n.Value)
		if n.Kind != yaml.ScalarNode || err != nil || v < low || v > high {
			r.bad(n, "field-not-number", "low", low, "high", high)
			return
		}
		*to = v
	}
}

func (r *reader) flag(to *bool) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
			r.bad(n, "field-not-flag")
			return
		}
		*to = n.Value == "true"
	}
}

func (r *reader) date(to *time.Time) func(*yaml.Node) {
	return func(n *yaml.Node) {
		t, err := time.Parse(time.DateOnly, n.Value)
		if n.Kind != yaml.ScalarNode || err != nil {
			r.bad(n, "field-not-date")
			return
		}
		*to = t
	}
}

func (r *reader) numbers(to *[]int, low, high int) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.SequenceNode {
			r.bad(n, "field-not-list")
			return
		}
		for _, c := range n.Content {
			var i int
			r.number(&i, low, high)(c)
			*to = append(*to, i)
		}
	}
}

func (r *reader) list(to *[]string) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.SequenceNode {
			r.bad(n, "field-not-list")
			return
		}
		*to = []string{}
		for _, c := range n.Content {
			var s string
			r.text(&s)(c)
			*to = append(*to, s)
		}
	}
}

// target are the fields that say what to do with traffic.
func (r *reader) target(to *Target) fields {
	return fields{"block": r.flag(&to.Block), "leave": r.text(&to.Leave), "exit": r.text(&to.Exit)}
}

// rules reads rules in order. A route may name sets among them.
func (r *reader) rules(to *[]*Rule, sets bool) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.SequenceNode {
			r.bad(n, "field-not-list")
			return
		}
		for _, c := range n.Content {
			x := &Rule{Line: c.Line}
			*to = append(*to, x)
			if sets && c.Kind == yaml.ScalarNode {
				r.text(&x.Set)(c)
				continue
			}
			known := r.target(&x.Target)
			known["filter"] = r.text(&x.Filter)
			r.object(c, known, nil)
		}
	}
}

var trafficPattern = regexp.MustCompile(`^(\d{1,7}(?:\.\d{1,3})?) ?(MB|GB|TB)( a month| in all)?$`)

func (r *reader) traffic(to *Traffic) func(*yaml.Node) {
	return func(n *yaml.Node) {
		x, ok := ParseTraffic(n.Value)
		if n.Kind != yaml.ScalarNode || !ok {
			r.bad(n, "traffic-wrong")
			return
		}
		*to = x
	}
}

// ParseTraffic reads a limit like "100 GB a month" or "2 TB in all". A month is meant when nothing is said.
func ParseTraffic(s string) (Traffic, bool) {
	m := trafficPattern.FindStringSubmatch(s)
	if m == nil {
		return Traffic{}, false
	}
	amount, err := strconv.ParseFloat(m[1], 64)
	unit := map[string]float64{"MB": 1e6, "GB": 1e9, "TB": 1e12}[m[2]]
	return Traffic{int64(amount * unit), m[3] == " in all"}, err == nil && amount > 0
}

// String writes a limit so that ParseTraffic reads it, or nothing.
func (t Traffic) String() string {
	if t.Bytes == 0 {
		return ""
	}
	n, unit := float64(t.Bytes)/1e9, " GB"
	if t.Bytes%1e12 == 0 {
		n, unit = n/1e3, " TB"
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + unit + map[bool]string{true: " in all", false: " a month"}[t.Once]
}

// common are the fields every object has.
func (r *reader) common(o *Object, more fields) fields {
	more["name"] = r.text(&o.Name)
	more["note"] = r.text(&o.Note)
	if more["off"] == nil {
		more["off"] = r.flag(&o.Off)
	}
	return more
}

func (r *reader) fleet(root *yaml.Node, f *Fleet) {
	r.object(root, fields{
		"version": r.number(&f.Version, 1, 1<<30),
		"nodes": r.each(func(id string, line int, v *yaml.Node) {
			n := &Node{Object: Object{ID: id, Line: line}}
			f.Nodes = append(f.Nodes, n)
			r.object(v, r.common(&n.Object, fields{
				"address":  r.text(&n.Address),
				"ssh":      r.text(&n.SSH),
				"host_key": r.text(&n.HostKey),
				"exits": r.each(func(id string, line int, v *yaml.Node) {
					x := &Exit{Object: Object{ID: id, Line: line}}
					n.Exits = append(n.Exits, x)
					r.object(v, r.common(&x.Object, fields{"type": r.text(&x.Type), "address": r.text(&x.Address)}), nil)
				}),
				"xray": r.later("xray settings"),
				"entries": r.each(func(id string, line int, v *yaml.Node) {
					e := &Entry{Object: Object{ID: id, Line: line}, Revision: 1, Fields: map[string]Field{}}
					n.Entries = append(n.Entries, e)
					r.object(v, r.common(&e.Object, fields{
						"protocol": r.text(&e.Protocol),
						"port":     r.number(&e.Port, 1, 65535),
						"revision": r.number(&e.Revision, 1, 1<<30),
						"xray":     r.later("xray settings"),
						"profile":  r.later("settings of profiles"),
					}), func(name string, v *yaml.Node) {
						var s string
						r.text(&s)(v)
						e.Fields[name] = Field{s, v.Line}
					})
				}),
			}), nil)
		}),
		"filters": r.each(func(id string, line int, v *yaml.Node) {
			x := &Filter{Object: Object{ID: id, Line: line}}
			f.Filters = append(f.Filters, x)
			r.object(v, r.common(&x.Object, fields{
				"sites":     r.list(&x.Sites),
				"addresses": r.list(&x.Addresses),
				"file":      r.text(&x.File),
				"url":       r.text(&x.URL),
			}), nil)
		}),
		"rule_sets": r.each(func(id string, line int, v *yaml.Node) {
			x := &RuleSet{Object: Object{ID: id, Line: line}}
			f.RuleSets = append(f.RuleSets, x)
			r.object(v, r.common(&x.Object, fields{"rules": r.rules(&x.Rules, false)}), nil)
		}),
		"routes": r.each(func(id string, line int, v *yaml.Node) {
			x := &Route{Object: Object{ID: id, Line: line}}
			f.Routes = append(f.Routes, x)
			r.object(v, r.common(&x.Object, fields{
				"places": func(n *yaml.Node) {
					if n.Kind != yaml.SequenceNode {
						r.bad(n, "field-not-list")
						return
					}
					for _, c := range n.Content {
						place := []string{c.Value}
						if c.Kind == yaml.SequenceNode {
							r.list(&place)(c)
						}
						x.Places = append(x.Places, place)
					}
				},
				"number": r.number(&x.Number, 1, MaxRoute),
				"rules":  r.rules(&x.Rules, true),
				"rest":   func(n *yaml.Node) { r.object(n, r.target(&x.Rest), nil) },
			}), nil)
		}),
		"groups": r.each(func(id string, line int, v *yaml.Node) {
			g := &Group{Object: Object{ID: id, Line: line}}
			f.Groups = append(f.Groups, g)
			r.object(v, r.common(&g.Object, fields{
				"routes":  r.list(&g.Routes),
				"traffic": r.traffic(&g.Traffic),
				"until":   r.date(&g.Until),
			}), nil)
		}),
		"profiles": r.each(func(id string, line int, v *yaml.Node) {
			p := &Profile{Object: Object{ID: id, Line: line}, Revision: 1}
			f.Profiles = append(f.Profiles, p)
			r.object(v, r.common(&p.Object, fields{
				"group":    r.text(&p.Group),
				"routes":   r.list(&p.Routes),
				"until":    r.date(&p.Until),
				"traffic":  r.traffic(&p.Traffic),
				"revision": r.number(&p.Revision, 1, 1<<30),
				"number":   r.number(&p.Number, 1, MaxProfile),

				"phones_given": r.numbers(&p.Given, 1, 1000),
			}), nil)
		}),
		"removed": r.each(func(id string, line int, v *yaml.Node) {
			x := &Removed{ID: id, Line: line}
			f.Removed = append(f.Removed, x)
			r.object(v, fields{
				"revision": r.number(&x.Revision, 1, 1<<30),
				"number":   r.number(&x.Number, 1, MaxProfile),
				"date":     r.date(&x.Date),
			}, nil)
		}),
	}, nil)
}

// The highest permanent numbers, see package keys for what they are for.
const (
	MaxRoute   = 63
	MaxProfile = 16383
)

// check looks at what several objects mean together.
func (r *reader) check(f *Fleet) {
	if f.Version != FormatVersion {
		r.at(1, "version-unknown", "version", f.Version, "known", FormatVersion)
		return
	}
	for _, n := range f.Nodes {
		if !IsHost(n.Address) {
			r.at(n.Line, "node-address", "node", n.Title())
		}
		n.SSH = completeSSH(n.SSH, n.Address)
		if n.SSH == "" {
			r.at(n.Line, "node-ssh", "node", n.Title())
		}
		if n.HostKey != "" && !keyPattern.MatchString(n.HostKey) {
			r.at(n.Line, "node-host-key", "node", n.Title())
		}
		for _, e := range n.Entries {
			if e.Protocol == "" || e.Port == 0 {
				r.at(e.Line, "entry-incomplete", "entry", e.Title())
			}
		}
	}
	exits := map[string]string{}
	for _, n := range f.Nodes {
		if n.ID == First || n.ID == Last {
			r.at(n.Line, "node-word", "id", n.ID)
		}
		for _, x := range n.Exits {
			if other := exits[x.ID]; other != "" {
				r.at(x.Line, "exit-twice", "id", x.ID, "node", other)
			}
			exits[x.ID] = n.Title()
			if !slices.Contains(ExitTypes, x.Type) {
				r.at(x.Line, "exit-type", "exit", x.Title(), "known", strings.Join(ExitTypes, ", "))
			} else if !x.fits() && x.Type == ExitAddress {
				r.at(x.Line, "exit-address-own", "exit", x.Title())
			} else if !x.fits() {
				r.at(x.Line, "exit-address-proxy", "exit", x.Title())
			}
		}
	}
	for _, x := range f.Filters {
		r.filter(x)
	}
	for _, x := range f.RuleSets {
		for _, one := range x.Rules {
			r.rule(f, one, x.Title())
		}
	}
	routeNumbers, numbers := map[int]string{}, map[int]string{}
	for _, x := range f.Routes {
		seen := map[string]bool{}
		if len(x.Places) == 0 || len(x.Places[0]) == 0 {
			r.at(x.Line, "route-empty", "route", x.Title())
			continue
		}
		for _, place := range x.Places {
			if len(place) == 0 {
				r.at(x.Line, "route-empty", "route", x.Title())
			}
			for _, id := range place {
				if f.Node(id) == nil {
					r.at(x.Line, "route-node", "route", x.Title(), "id", id)
				} else if seen[id] {
					r.at(x.Line, "route-node-twice", "route", x.Title(), "node", f.Node(id).Title())
				}
				seen[id] = true
			}
		}
		for _, one := range x.Rules {
			some, set := []*Rule{one}, ""
			if one.Set != "" {
				s := f.RuleSet(one.Set)
				if s == nil {
					r.at(one.Line, "rule-set-unknown", "route", x.Title(), "id", one.Set)
					continue
				}
				some, set = s.Rules, s.Title()
			}
			for _, one := range some {
				if set == "" {
					r.rule(f, one, x.Title())
				}
				r.reach(f, x, one.Target, one.Line)
			}
		}
		if t := x.Rest; t.Block && (t.Leave != "" || t.Exit != "") || t.Leave != "" && t.Exit != "" {
			r.at(x.Line, "rule-action", "who", x.Title())
		}
		r.reach(f, x, x.Rest, x.Line)
		r.taken(routeNumbers, x.Number, x.ID, x.Line)
	}
	for _, g := range f.Groups {
		r.routes(f, g.Routes, g.Title(), g.Line)
	}
	for _, p := range f.Profiles {
		r.routes(f, p.Routes, p.Title(), p.Line)
		g := f.Group(p.Group)
		if p.Group != "" && g == nil {
			r.at(p.Line, "profile-group", "profile", p.Title(), "id", p.Group)
		}
		if p.Routes == nil && p.Group == "" {
			r.at(p.Line, "profile-routes", "profile", p.Title())
		}
		r.taken(numbers, p.Number, p.ID, p.Line)
	}
	for _, x := range f.Removed {
		if p := f.Profile(x.ID); p != nil {
			r.at(p.Line, "id-used-before", "id", x.ID)
		}
		r.taken(numbers, x.Number, x.ID, x.Line)
	}
}

func (x *Exit) fits() bool {
	if x.Type == ExitAddress {
		_, err := netip.ParseAddr(x.Address)
		return err == nil
	}
	host, port, err := net.SplitHostPort(x.Address)
	n, bad := strconv.ParseUint(port, 10, 16)
	return err == nil && bad == nil && n > 0 && (IsHost(host) || host == "localhost")
}

func (r *reader) filter(x *Filter) {
	for _, s := range x.Sites {
		if !IsSite(s) {
			r.at(x.Line, "filter-site", "filter", x.Title(), "text", s)
		}
	}
	for _, s := range x.Addresses {
		if !IsNetwork(s) {
			r.at(x.Line, "filter-address", "filter", x.Title(), "text", s)
		}
	}
	if x.File != "" && !filepath.IsLocal(x.File) {
		r.at(x.Line, "filter-file", "filter", x.Title(), "path", x.File)
	}
	if u, err := url.Parse(x.URL); x.URL != "" && (err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http") {
		r.at(x.Line, "filter-url", "filter", x.Title())
	}
	if x.File != "" && x.URL != "" {
		r.at(x.Line, "filter-two", "filter", x.Title())
	}
}

// rule checks a rule without a route.
func (r *reader) rule(f *Fleet, x *Rule, who string) {
	switch {
	case x.Filter == "":
		r.at(x.Line, "rule-filter", "who", who)
	case f.Filter(x.Filter) == nil:
		r.at(x.Line, "filter-unknown", "who", who, "id", x.Filter)
	}
	said := 0
	for _, is := range []bool{x.Target.Block, x.Target.Leave != "", x.Target.Exit != ""} {
		if is {
			said++
		}
	}
	if said != 1 {
		r.at(x.Line, "rule-action", "who", who)
	}
}

// reach checks that a route leads to where a rule sends traffic.
func (r *reader) reach(f *Fleet, x *Route, t Target, line int) {
	node := t.Leave
	if t.Exit != "" {
		_, n := f.Exit(t.Exit)
		if n == nil {
			r.at(line, "exit-unknown", "id", t.Exit)
			return
		}
		node = n.ID
	}
	if node == "" || node == First || node == Last {
		return
	}
	if n := f.Node(node); n == nil {
		r.at(line, "route-node", "route", x.Title(), "id", node)
	} else if x.At(node) < 0 {
		r.at(line, "rule-place", "route", x.Title(), "node", n.Title())
	}
}

// IsSite tells if s can stand among the sites of a filter.
func IsSite(s string) bool {
	kind, rest, found := strings.Cut(s, ":")
	switch {
	case !found:
		return IsDomain(s)
	case kind == "full", kind == "domain":
		return IsDomain(rest)
	case kind == "keyword":
		return rest != "" && !strings.ContainsAny(rest, " /")
	case kind == "geosite":
		return listPattern.MatchString(rest)
	case kind == "regexp":
		_, err := regexp.Compile(rest)
		return err == nil && rest != ""
	}
	return false
}

// IsDomain tells if s is a name in DNS, also one without a dot like "org".
func IsDomain(s string) bool {
	return len(s) <= 253 && domainPattern.MatchString(s)
}

// IsNetwork tells if s can stand among the addresses of a filter.
func IsNetwork(s string) bool {
	if name, ok := strings.CutPrefix(s, "geoip:"); ok {
		return listPattern.MatchString(name)
	}
	_, err := netip.ParsePrefix(s)
	if err != nil {
		_, err = netip.ParseAddr(s)
	}
	return err == nil
}

func (r *reader) routes(f *Fleet, ids []string, who string, line int) {
	for i, id := range ids {
		if f.Route(id) == nil {
			r.at(line, "unknown-route", "who", who, "id", id)
		}
		if slices.Contains(ids[:i], id) {
			r.at(line, "route-twice", "who", who, "id", id)
		}
	}
}

func (r *reader) taken(numbers map[int]string, number int, id string, line int) {
	if number == 0 {
		return
	}
	if other := numbers[number]; other != "" {
		r.at(line, "number-taken", "number", number, "id", other)
	}
	numbers[number] = id
}

// IsHost tells if s is an IP address or the name of a host.
func IsHost(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil || len(s) <= 253 && hostPattern.MatchString(s)
}

// completeSSH returns user@host:port or an empty text if s makes no sense.
func completeSSH(s, address string) string {
	user, rest, ok := strings.Cut(s, "@")
	if !ok {
		user, rest = "root", s
	}
	if rest == "" {
		rest = address
	}
	host, port, err := net.SplitHostPort(rest)
	if err != nil {
		host, port = strings.Trim(rest, "[]"), "22"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if user == "" || strings.ContainsAny(user, " :/") || !IsHost(host) && host != "localhost" || err != nil || n == 0 {
		return ""
	}
	return user + "@" + net.JoinHostPort(host, port)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
