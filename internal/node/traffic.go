package node

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
)

// probe is what a node opens through the next ones to see which of them work. Without TLS, because a small system may
// have no certificates to check it with.
const probe = "http://www.gstatic.com/generate_204"

// linkPrefix starts the names of other nodes among the clients. An id has no colon, so nobody else is called so.
const linkPrefix = "link:"

func linkName(from string, w fleet.Way) string { return linkPrefix + from + ">" + short(w) }

// checkName is the panel among the clients of an entry. It leaves right here.
var checkName = linkPrefix + "check.>" + short(fleet.Way{})

func short(w fleet.Way) string { return hash([]byte(w.Key()))[:12] }

// traffic decides where everything that comes to a node goes on. The first node of a route looks at the rules. It
// tells the next one what to do by the name it comes under, so that one needs to know neither routes nor people.
type traffic struct {
	fleet    *fleet.Fleet
	mods     module.Set
	seed     keys.Seed
	node     *fleet.Node
	logins   map[string]Login
	arrivals []fleet.Arrival

	rules, balancers, more []obj
	links                  []gateconfig.Link // that the gate carries
	watched                []string          // outbounds that are asked again and again whether they work
	outbounds              map[string]bool   // tags of more
	names                  bool              // some rule looks at the names of sites
	lists                  []string          // geosite.dat, geoip.dat
}

// step is one thing to look at and the way for what fits.
type step struct {
	Sites     []string
	Addresses []string
	Way       fleet.Way
}

// steps are the rules of a route at one of its first nodes, the last step takes the rest.
func steps(f *fleet.Fleet, r *fleet.Route, n *fleet.Node) []step {
	var out []step
	for _, x := range f.Rules(r) {
		s := step{Way: f.Way(r, n, x.Target)}
		list := f.Filter(x.Filter)
		for _, site := range list.Sites {
			if !strings.Contains(site, ":") {
				site = "domain:" + site
			}
			s.Sites = append(s.Sites, site)
		}
		s.Addresses = list.Addresses
		out = append(out, s)
	}
	return append(out, step{Way: f.Way(r, n, r.Rest)})
}

func (t *traffic) plan() error {
	t.arrivals = t.fleet.Arrivals(t.node)
	done := map[string]bool{fleet.Way{}.Key(): true}
	if err := t.route("regexp:^"+linkPrefix+"[^>]*>"+short(fleet.Way{})+"$", []step{{}}); err != nil {
		return err
	}
	for _, a := range t.arrivals {
		if done[a.Way.Key()] {
			continue
		}
		done[a.Way.Key()] = true
		if err := t.route("regexp:^"+linkPrefix+"[^>]*>"+short(a.Way)+"$", []step{{Way: a.Way}}); err != nil {
			return err
		}
	}
	for _, r := range t.fleet.Routes {
		if !r.Off && slices.Contains(r.Places[0], t.node.ID) {
			if err := t.route(`regexp:\|`+r.ID+"$", steps(t.fleet, r, t.node)); err != nil {
				return err
			}
		}
	}
	return nil
}

// route writes the rules for clients whose names fit. Private addresses are refused where traffic leaves. A look at
// the address of a site costs a question to the DNS, so what goes on to another node is not looked at.
func (t *traffic) route(user string, steps []step) error {
	guarded := false
	guard := func() {
		if !guarded {
			t.rules, guarded = append(t.rules, obj{"user": []string{user}, "ip": private, "outboundTag": tagBlock}), true
		}
	}
	for i, s := range steps {
		if s.Way.Here() {
			guard()
		}
		if i == len(steps)-1 {
			return t.rule(obj{"user": []string{user}}, s.Way)
		}
		if len(s.Sites) > 0 {
			t.names = true
			t.uses("geosite", s.Sites)
			if err := t.rule(obj{"user": []string{user}, "domain": s.Sites}, s.Way); err != nil {
				return err
			}
		}
		if len(s.Addresses) > 0 {
			guard()
			t.uses("geoip", s.Addresses)
			if err := t.rule(obj{"user": []string{user}, "ip": s.Addresses}, s.Way); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *traffic) uses(kind string, list []string) {
	if file := kind + ".dat"; !slices.Contains(t.lists, file) && slices.ContainsFunc(list, func(s string) bool { return strings.HasPrefix(s, kind+":") }) {
		t.lists = append(t.lists, file)
	}
}

func (t *traffic) data() []string { return t.lists }

func (t *traffic) rule(match obj, w fleet.Way) error {
	kind, tag, err := t.to(w)
	match[kind] = tag
	t.rules = append(t.rules, match)
	return err
}

// to returns what a rule names to send traffic by a way: an outbound, or a balancer when there are several nodes.
func (t *traffic) to(w fleet.Way) (kind, tag string, err error) {
	switch {
	case w.Block:
		return "outboundTag", tagBlock, nil
	case w.Here():
		tag, err = t.exit(w.Exit)
		return "outboundTag", tag, err
	}
	var links []string
	for _, id := range w.Next[0] {
		link, err := t.link(t.fleet.Node(id), w.After())
		if err != nil {
			return "", "", err
		}
		links = append(links, link)
	}
	if len(links) == 1 {
		return "outboundTag", links[0], nil
	}
	return "balancerTag", t.choose("way:"+short(w), links), nil
}

// choose makes a balancer that takes the first link that works. Xray has no such one, but it has a choice among
// living links with one more to fall back on. So every link is a choice of its own that falls back on the next. The
// last one gets traffic even when it is dead: then a connection breaks and nothing leaves in some other way.
func (t *traffic) choose(name string, links []string) string {
	for i := range links[:len(links)-1] {
		tag, next := name, links[i+1]
		if i > 0 {
			tag = fmt.Sprint(name, ":", i)
		}
		if i < len(links)-2 {
			next = fmt.Sprint(name, ":", i+1)
		}
		if t.outbounds[tag] {
			return name
		}
		t.outbounds[tag] = true
		if i > 0 {
			t.more = append(t.more, obj{"tag": tag, "protocol": "loopback", "settings": obj{"inboundTag": tag}})
			t.rules = slices.Insert(t.rules, 0, obj{"inboundTag": []string{tag}, "balancerTag": tag})
		}
		t.balancers = append(t.balancers, obj{"tag": tag, "selector": []string{links[i]}, "strategy": obj{"type": "random"}, "fallbackTag": next})
		if !slices.Contains(t.watched, links[i]) {
			t.watched = append(t.watched, links[i])
		}
	}
	return name
}

// link returns the outbound that leads to another node.
func (t *traffic) link(to *fleet.Node, rest fleet.Way) (string, error) {
	tag := linkPrefix + to.ID + ">" + short(rest)
	if t.outbounds[tag] {
		return tag, nil
	}
	e, err := t.mods.Bind(t.seed, to, t.mods.Linking(to))
	if err != nil {
		return "", err
	}
	_, out, text, err := e.Between(t.node.ID, rest.Key())
	if err != nil {
		return "", err
	}
	if text != "" {
		// Every link has an address of its own inside of the machine, so no port is in the way of anybody.
		h := sha256.Sum256([]byte(tag))
		l := gateconfig.Link{Listen: fmt.Sprintf("127.%d.%d.%d:1080", 64+h[0]%64, h[1], 1+h[2]%250), User: "xray", Password: t.seed.Inside(t.node.ID, to.ID, rest.Key()), Text: text}
		t.links = append(t.links, l)
		host, _, _ := net.SplitHostPort(l.Listen)
		out = obj{"protocol": "socks", "settings": obj{"servers": []obj{{"address": host, "port": 1080, "users": []obj{{"user": l.User, "pass": l.Password}}}}}}
	}
	out["tag"] = tag
	t.outbounds[tag], t.more = true, append(t.more, out)
	return tag, nil
}

func (t *traffic) exit(id string) (string, error) {
	if id == "" {
		return tagDirect, nil
	}
	x, _ := t.fleet.Exit(id)
	tag := "exit:" + id
	if t.outbounds[tag] {
		return tag, nil
	}
	t.outbounds[tag] = true
	out := obj{"tag": tag, "protocol": x.Type}
	if x.Type == fleet.ExitAddress {
		a, err := netip.ParseAddr(x.Address)
		if err != nil {
			return "", err
		}
		family := map[bool]string{true: "ForceIPv4", false: "ForceIPv6"}[a.Is4()]
		out["protocol"], out["sendThrough"], out["streamSettings"] = "freedom", x.Address, obj{"sockopt": obj{"domainStrategy": family}}
	} else {
		host, port, err := net.SplitHostPort(x.Address)
		if err != nil {
			return "", err
		}
		number, err := strconv.Atoi(port)
		if err != nil {
			return "", err
		}
		server := obj{"address": host, "port": number}
		if login := t.logins[id]; login.User != "" {
			server["users"] = []obj{{"user": login.User, "pass": login.Password}}
		}
		out["settings"] = obj{"servers": []obj{server}}
	}
	t.more = append(t.more, out)
	return tag, nil
}

// sniff lets Xray see the name of a site when an app gives only its address. The connection still goes to that address.
func (t *traffic) sniff(inbounds []obj) {
	if !t.names {
		return
	}
	for _, in := range inbounds {
		in["sniffing"] = obj{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true}
	}
}

// fillWays tells where the routes of a list lead and who sends traffic here.
func (c *Config) fillWays(t *traffic) {
	f := t.fleet
	for i := range c.List.Routes {
		row := &c.List.Routes[i]
		r := f.Route(row.ID)
		if len(r.Places) > 1 {
			row.Way = f.Path(r)
		}
		if all := steps(f, r, t.node); len(all) > 1 || r.Rest != (fleet.Target{}) {
			rules := []any{r.Rest}
			for i, x := range f.Rules(r) {
				rules = append(rules, x.Target, all[i].Sites, all[i].Addresses)
			}
			row.Rules = hash(render(rules)) // the way has a line of its own
		}
	}
	for _, a := range t.arrivals {
		row := ListLink{a.From.ID, a.From.Title()}
		if !slices.Contains(c.List.Links, row) {
			c.List.Links = append(c.List.Links, row)
		}
	}
}
