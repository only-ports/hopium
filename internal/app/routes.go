package app

import (
	"cmp"
	"context"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/geo"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
)

// alter changes the file. Servers get it with the next Apply.
func (a *App) alter(change func(e *fleet.Editor, f *fleet.Fleet) error) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	if err := change(e, f); err != nil {
		return err
	}
	if f, err = a.result(e); err != nil {
		return err
	}
	e.Number(f)
	_, err = a.save(e)
	return err
}

// set writes a text, or removes the field when it is empty. Nothing happens without a value.
func set(e *fleet.Editor, value *string, path ...string) {
	switch {
	case value == nil:
	case *value == "":
		e.Delete(path...)
	default:
		e.Set(*value, path...)
	}
}

func setFlag(e *fleet.Editor, value *bool, path ...string) {
	switch {
	case value == nil:
	case *value:
		e.Set(true, path...)
	default:
		e.Delete(path...)
	}
}

// setDay writes a day like 2027-03-01, or removes it.
func setDay(e *fleet.Editor, value *string, path ...string) error {
	if value == nil || *value == "" {
		set(e, value, path...)
		return nil
	}
	day, err := time.Parse(time.DateOnly, *value)
	if err != nil {
		return problem.New("until-wrong", "text", *value)
	}
	e.Set(day, path...)
	return nil
}

// RouteEdit is what can be changed about a route. What is nil stays.
type RouteEdit struct {
	Name   *string
	Off    *bool
	Places [][]string
	Rules  *[]*fleet.Rule
	Rest   *fleet.Target
}

func (x RouteEdit) write(e *fleet.Editor, id string) {
	set(e, x.Name, "routes", id, "name")
	setFlag(e, x.Off, "routes", id, "off")
	if x.Places != nil {
		e.SetPlaces(x.Places, "routes", id, "places")
	}
	if x.Rules != nil {
		e.SetRules(*x.Rules, "routes", id, "rules")
	}
	if x.Rest != nil {
		e.SetTarget(*x.Rest, "routes", id, "rest")
	}
}

// AddRoute writes a route, gives it to groups and returns its id.
func (a *App) AddRoute(x RouteEdit, groups ...string) (string, error) {
	if x.Name == nil || *x.Name == "" {
		return "", problem.New("name-needed")
	}
	id := fleet.NewID(*x.Name, "route")
	return id, a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		x.write(e, id)
		for _, name := range groups {
			g, err := target(f.Groups, "group", name, groupObject)
			if err != nil {
				return err
			}
			e.Set(append(slices.Clone(g.Routes), id), "groups", g.ID, "routes")
		}
		return nil
	})
}

// EditRoute changes a route.
func (a *App) EditRoute(name string, x RouteEdit) error {
	return a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		r, err := target(f.Routes, "route", name, routeObject)
		if err == nil {
			x.write(e, r.ID)
		}
		return err
	})
}

// RemoveRoute takes a route away from everybody.
func (a *App) RemoveRoute(name string) error {
	return a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		r, err := target(f.Routes, "route", name, routeObject)
		if err == nil {
			withoutRoutes(e, f, r.ID)
		}
		return err
	})
}

func withoutRoutes(e *fleet.Editor, f *fleet.Fleet, ids ...string) {
	without := func(kind, id string, list []string) {
		left := slices.DeleteFunc(slices.Clone(list), func(r string) bool { return slices.Contains(ids, r) })
		if len(left) != len(list) {
			e.Set(left, kind, id, "routes")
		}
	}
	for _, id := range ids {
		e.Delete("routes", id)
	}
	for _, g := range f.Groups {
		without("groups", g.ID, g.Routes)
	}
	for _, p := range f.Profiles {
		without("profiles", p.ID, p.Routes)
	}
}

// withoutNode takes a node out of the file. Rules that send traffic out there block it now, and a route that has
// nobody else at that place is switched off: nothing may begin to go some other way by itself.
func withoutNode(e *fleet.Editor, f *fleet.Fleet, n *fleet.Node) {
	e.Delete("nodes", n.ID)
	exits := []string{}
	for _, x := range n.Exits {
		exits = append(exits, x.ID)
	}
	retarget(e, f, func(t fleet.Target) bool { return t.Leave == n.ID || slices.Contains(exits, t.Exit) })
	var gone []string
	for _, r := range f.Routes {
		if r.At(n.ID) < 0 {
			continue
		}
		var left [][]string
		hole := false
		for _, place := range r.Places {
			place = slices.DeleteFunc(slices.Clone(place), func(id string) bool { return id == n.ID })
			if hole = hole || len(place) == 0; len(place) > 0 {
				left = append(left, place)
			}
		}
		if len(left) == 0 {
			gone = append(gone, r.ID)
			continue
		}
		e.SetPlaces(left, "routes", r.ID, "places")
		if hole {
			e.Set(true, "routes", r.ID, "off")
		}
	}
	withoutRoutes(e, f, gone...)
}

// retarget makes rules block what they have sent to somewhere.
func retarget(e *fleet.Editor, f *fleet.Fleet, gone func(fleet.Target) bool) {
	fix := func(rules []*fleet.Rule, path ...string) {
		changed := false
		var out []*fleet.Rule
		for _, x := range rules {
			if x.Set == "" && gone(x.Target) {
				x, changed = &fleet.Rule{Filter: x.Filter, Target: fleet.Target{Block: true}}, true
			}
			out = append(out, x)
		}
		if changed {
			e.SetRules(out, path...)
		}
	}
	for _, s := range f.RuleSets {
		fix(s.Rules, "rule_sets", s.ID, "rules")
	}
	for _, r := range f.Routes {
		fix(r.Rules, "routes", r.ID, "rules")
		if gone(r.Rest) {
			e.SetTarget(fleet.Target{Block: true}, "routes", r.ID, "rest")
		}
	}
}

// FilterEdit is what can be changed about a filter. What is nil stays.
type FilterEdit struct {
	Name  *string
	Lines *[]string // sites and addresses together
	URL   *string   // of a longer list
}

func (x FilterEdit) write(e *fleet.Editor, id string) error {
	set(e, x.Name, "filters", id, "name")
	set(e, x.URL, "filters", id, "url")
	if x.Lines == nil {
		return nil
	}
	lists := map[string][]string{"sites": {}, "addresses": {}}
	for _, line := range *x.Lines {
		line = clean(line)
		switch {
		case line == "":
		case fleet.IsNetwork(line):
			lists["addresses"] = append(lists["addresses"], line)
		case fleet.IsSite(line):
			lists["sites"] = append(lists["sites"], line)
		default:
			return problem.New("filter-line", "text", line)
		}
	}
	for name, list := range lists {
		if len(list) == 0 {
			e.Delete("filters", id, name)
		} else {
			e.Set(list, "filters", id, name)
		}
	}
	return nil
}

// clean takes a site out of an address that was copied from a browser.
func clean(line string) string {
	line = strings.TrimSpace(line)
	if _, rest, ok := strings.Cut(line, "://"); ok && !strings.HasPrefix(line, "regexp:") {
		line, _, _ = strings.Cut(rest, "/")
		line = strings.TrimPrefix(line, "www.")
	}
	return strings.TrimPrefix(line, "*.")
}

// AddFilter writes a filter and returns its id.
func (a *App) AddFilter(ctx context.Context, x FilterEdit) (string, error) {
	if x.Name == nil || *x.Name == "" {
		return "", problem.New("name-needed")
	}
	id := fleet.NewID(*x.Name, "filter")
	return id, a.alterFilter(ctx, id, x)
}

// EditFilter changes a filter.
func (a *App) EditFilter(ctx context.Context, id string, x FilterEdit) error {
	return a.alterFilter(ctx, id, x)
}

func (a *App) alterFilter(ctx context.Context, id string, x FilterEdit) error {
	if x.URL != nil && *x.URL != "" { // it has to be there before a server needs it
		if err := a.load(); err != nil {
			return err
		}
		if _, err := a.fetch(ctx, id, *x.URL); err != nil {
			return err
		}
	}
	return a.alter(func(e *fleet.Editor, _ *fleet.Fleet) error { return x.write(e, id) })
}

// RemoveFilter takes a filter out together with the rules that look at it.
func (a *App) RemoveFilter(name string) error {
	return a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		x, err := target(f.Filters, "filter", name, filterObject)
		if err != nil {
			return err
		}
		e.Delete("filters", x.ID)
		withoutRules(e, f, func(r *fleet.Rule) bool { return r.Filter == x.ID })
		return nil
	})
}

func withoutRules(e *fleet.Editor, f *fleet.Fleet, gone func(*fleet.Rule) bool) {
	fix := func(rules []*fleet.Rule, path ...string) {
		if left := slices.DeleteFunc(slices.Clone(rules), gone); len(left) != len(rules) {
			e.SetRules(left, path...)
		}
	}
	for _, s := range f.RuleSets {
		fix(s.Rules, "rule_sets", s.ID, "rules")
	}
	for _, r := range f.Routes {
		fix(r.Rules, "routes", r.ID, "rules")
	}
}

// AddRuleSet writes a set of rules and returns its id.
func (a *App) AddRuleSet(name string, rules []*fleet.Rule) (string, error) {
	if name == "" {
		return "", problem.New("name-needed")
	}
	id := fleet.NewID(name, "set")
	return id, a.EditRuleSet(id, &name, &rules)
}

// EditRuleSet changes a set of rules. What is nil stays.
func (a *App) EditRuleSet(id string, name *string, rules *[]*fleet.Rule) error {
	return a.alter(func(e *fleet.Editor, _ *fleet.Fleet) error {
		set(e, name, "rule_sets", id, "name")
		if rules != nil {
			e.SetRules(*rules, "rule_sets", id, "rules")
		}
		return nil
	})
}

// RemoveRuleSet takes a set out of the file and of all routes.
func (a *App) RemoveRuleSet(name string) error {
	return a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		x, err := target(f.RuleSets, "rule set", name, setObject)
		if err != nil {
			return err
		}
		e.Delete("rule_sets", x.ID)
		withoutRules(e, f, func(r *fleet.Rule) bool { return r.Set == x.ID })
		return nil
	})
}

// ExitEdit is an exit of a server. A nil login stays as it was.
type ExitEdit struct {
	Name, Type, Address string
	Login               *node.Login
}

// PutExit writes an exit of a server. Without an id it is a new one.
func (a *App) PutExit(server, id string, x ExitEdit) (string, error) {
	id = cmp.Or(id, fleet.NewID(x.Name, "exit"))
	return id, a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		n, err := target(f.Nodes, "server", server, nodeObject)
		if err != nil {
			return err
		}
		set(e, &x.Name, "nodes", n.ID, "exits", id, "name")
		e.Set(x.Type, "nodes", n.ID, "exits", id, "type")
		e.Set(x.Address, "nodes", n.ID, "exits", id, "address")
		if _, err := a.result(e); err != nil || x.Login == nil {
			return err
		}
		return a.setLogin(id, *x.Login)
	})
}

// RemoveExit takes an exit away. What went out there is blocked now.
func (a *App) RemoveExit(server, name string) error {
	return a.alter(func(e *fleet.Editor, f *fleet.Fleet) error {
		n, err := target(f.Nodes, "server", server, nodeObject)
		if err != nil {
			return err
		}
		x, err := target(n.Exits, "exit", name, func(x *fleet.Exit) fleet.Object { return x.Object })
		if err != nil {
			return err
		}
		e.Delete("nodes", n.ID, "exits", x.ID)
		retarget(e, f, func(t fleet.Target) bool { return t.Exit == x.ID })
		return a.setLogin(x.ID, node.Login{})
	})
}

// Found is what a route does with a site or an address.
type Found struct {
	Filter string // of the rule that fits, empty when none does
	Set    string // that the rule stands in
	Rule   int    // its number among the lines of the route or of the set
	Target fleet.Target
	Line   string // of the filter
	Way    fleet.Way
	From   string // the first node the way was made for
}

// Where tells how traffic to a site goes. Addresses of a site are asked from here, a server may see other ones.
func (a *App) Where(ctx context.Context, route, site string) (*Found, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	e, _, err := a.edit()
	if err != nil {
		return nil, err
	}
	f, _, err := a.wanted(e)
	if err != nil {
		return nil, err
	}
	r, err := target(f.Routes, "route", route, routeObject)
	if err != nil {
		return nil, err
	}
	m := &matcher{app: a, ctx: ctx, site: strings.ToLower(strings.TrimSuffix(clean(site), "."))}
	if address, err := netip.ParseAddr(m.site); err == nil {
		m.site, m.addresses, m.asked = "", []netip.Addr{address.Unmap()}, true
	} else if !fleet.IsDomain(m.site) {
		return nil, problem.New("filter-line", "text", site)
	}
	from := f.Starts(r)[0]
	out := &Found{Target: r.Rest, From: from.ID}
	for i, line := range r.Rules {
		some := []*fleet.Rule{line}
		if line.Set != "" {
			if some = nil; !f.RuleSet(line.Set).Off {
				some = f.RuleSet(line.Set).Rules
			}
		}
		for j, x := range some {
			list := f.Filter(x.Filter)
			if list.Off {
				continue
			}
			fits, err := m.fits(list)
			if err != nil {
				return nil, err
			}
			if fits != "" {
				out.Filter, out.Set, out.Rule, out.Target, out.Line = x.Filter, line.Set, i, x.Target, fits
				if line.Set != "" {
					out.Rule = j
				}
				out.Way = f.Way(r, from, x.Target)
				return out, nil
			}
		}
	}
	out.Way = f.Way(r, from, r.Rest)
	return out, nil
}

type matcher struct {
	app       *App
	ctx       context.Context
	site      string
	addresses []netip.Addr
	asked     bool
}

// fits returns the line of a filter that knows the site, or nothing.
func (m *matcher) fits(x *fleet.Filter) (string, error) {
	for _, line := range x.Sites {
		if m.site == "" {
			break
		}
		kind, rest, ok := strings.Cut(line, ":")
		if !ok {
			kind, rest = "domain", line
		}
		if kind != "geosite" {
			if match(kind, rest, m.site) {
				return line, nil
			}
			continue
		}
		data, err := m.app.Data(m.ctx, "", "geosite.dat")
		if err != nil {
			return "", err
		}
		sites, _ := geo.Sites(data, rest)
		if slices.ContainsFunc(sites, func(s geo.Site) bool { return match(s.Kind, s.Value, m.site) }) {
			return line, nil
		}
	}
	for _, line := range x.Addresses {
		if !m.asked {
			m.asked = true
			ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
			m.addresses = resolve(ctx, m.site)
			cancel()
		}
		networks := []netip.Prefix{}
		if name, ok := strings.CutPrefix(line, "geoip:"); ok {
			data, err := m.app.Data(m.ctx, "", "geoip.dat")
			if err != nil {
				return "", err
			}
			networks, _ = geo.Networks(data, strings.TrimPrefix(name, "!"))
			if strings.HasPrefix(name, "!") {
				if len(m.addresses) > 0 && !within(networks, m.addresses) {
					return line, nil
				}
				continue
			}
		} else if p, err := netip.ParsePrefix(line); err == nil {
			networks = append(networks, p)
		} else if one, err := netip.ParseAddr(line); err == nil {
			networks = append(networks, netip.PrefixFrom(one, one.BitLen()))
		}
		if within(networks, m.addresses) {
			return line, nil
		}
	}
	return "", nil
}

func within(networks []netip.Prefix, addresses []netip.Addr) bool {
	return slices.ContainsFunc(networks, func(p netip.Prefix) bool { return slices.ContainsFunc(addresses, p.Contains) })
}

func match(kind, value, site string) bool {
	value = strings.ToLower(value)
	switch kind {
	case "full":
		return site == value
	case "domain":
		return site == value || strings.HasSuffix(site, "."+value)
	case "keyword":
		return strings.Contains(site, value)
	case "regexp":
		found, _ := regexp.MatchString(value, site)
		return found
	}
	return false
}

// known checks that the named lists of Xray exist, before a server finds out that they do not.
func known(f *fleet.Fleet, data map[string][]byte) error {
	var out problem.List
	for _, kind := range []string{"geosite", "geoip"} {
		file := data[kind+".dat"]
		if file == nil {
			continue
		}
		names := geo.Names(file)
		for _, x := range f.Filters {
			for _, line := range slices.Concat(x.Sites, x.Addresses) {
				name, ok := strings.CutPrefix(line, kind+":")
				name, _, _ = strings.Cut(strings.TrimPrefix(name, "!"), "@")
				if ok && !slices.Contains(names, strings.ToLower(name)) && name != "private" {
					out = append(out, problem.New("filter-list", "filter", x.Title(), "name", line))
				}
			}
		}
	}
	return out.Err()
}

// ReadyLists returns the names of lists that come with Xray, as they stand in a filter.
func (a *App) ReadyLists(ctx context.Context) ([]string, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	var out []string
	for _, kind := range []string{"geosite", "geoip"} {
		data, err := a.Data(ctx, "", kind+".dat")
		if err != nil {
			return nil, err
		}
		for _, name := range geo.Names(data) {
			out = append(out, kind+":"+name)
		}
	}
	return out, nil
}
