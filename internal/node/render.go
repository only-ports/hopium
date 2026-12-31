package node

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
)

type obj = map[string]any

// Never reachable through a node: what listens on it locally, the network of the hoster and the
// metadata of clouds. The public address is reachable, the owner needs SSH.
var private = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3", "::/127", "fc00::/7", "fe80::/10", "ff00::/8",
}

const (
	tagAPI    = "api"    // the outbound that leads to the control of Xray
	tagAPIIn  = "api-in" // the socket for it
	tagGate   = "gate"   // from the gate to Xray
	tagBlock  = "block"  // the first outbound: takes whatever no rule knows
	tagDirect = "direct" // out of the node
	tagDNS    = "dns"    // questions of Xray itself
	tagEntry  = "entry:" // with the id of an entry
)

// direct takes names from the same DNS as the rules, or a name could show a public address to them
// and a private one to the connection. When one address of a site is silent, the next one gets its turn.
var direct = obj{"tag": tagDirect, "protocol": "freedom", "streamSettings": obj{"sockopt": obj{"domainStrategy": "ForceIPv4v6",
	"happyEyeballs": obj{"tryDelayMs": 250, "maxConcurrentTry": 4}}}}

// Port is what has to be open on a node.
type Port struct {
	Network string `json:"network"`
	Port    int    `json:"port"`
}

// List is what a node keeps about itself, without secrets. After a loss of the panel it says who has
// access here and how far the numbers have gone.
type List struct {
	Hopium   string        `json:"hopium"`
	Xray     string        `json:"xray"`
	Node     string        `json:"node"`
	Entries  []ListEntry   `json:"entries"`
	Routes   []ListRoute   `json:"routes"`
	Links    []ListLink    `json:"links,omitempty"`
	Profiles []ListProfile `json:"profiles"`
	Removed  []ListRemoved `json:"removed"`

	// Hashes of the configs without people. While they stay, nobody loses a connection.
	XrayShape string `json:"xray_shape"`
	GateShape string `json:"gate_shape"`
	Lists     string `json:"lists,omitempty"` // a hash of what the gate tells phones about the servers
}

// The rows of a List.
type (
	ListEntry struct {
		ID       string `json:"id"`
		Protocol string `json:"protocol"`
		Port     Port   `json:"port"`
		Revision int    `json:"revision"`
		Settings string `json:"settings"`          // of the protocol, no secrets
		Also     *Port  `json:"also,omitempty"`    // the second network
		Edition  int    `json:"edition,omitempty"` // of the protocol
	}
	ListRoute struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Number int    `json:"number"`
		Way    string `json:"way,omitempty"`   // the names of nodes when there are several
		Rules  string `json:"rules,omitempty"` // a hash
	}
	ListLink struct { // from another node
		From string `json:"from"`
		Name string `json:"name"`
	}
	ListProfile struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Group    string   `json:"group,omitempty"`
		Routes   []string `json:"routes"` // that enter at this node
		Revision int      `json:"revision"`
		Number   int      `json:"number"`
		Until    string   `json:"until,omitempty"` // the last day
		Spent    bool     `json:"spent,omitempty"` // no traffic is left, so nobody gets in
	}
	ListRemoved struct {
		ID       string `json:"id"`
		Revision int    `json:"revision"`
		Number   int    `json:"number"`
	}
)

// Config is everything a node should have.
type Config struct {
	Xray, Gate []byte
	List       List
	Ports      []Port
	Also       []Port   // those of Ports that an entry can do without
	Sites      []string // that have to be opened from the node first
	Data       []string // files of Xray with lists of sites or addresses
	Empty      bool     // there is nothing to run
}

// End is the moment when the access of a profile ends: after its last day, in UTC.
func End(f *fleet.Fleet, p *fleet.Profile) time.Time {
	day := f.UntilOf(p)
	if day.IsZero() {
		return day
	}
	return day.AddDate(0, 0, 1)
}

// Beyond is what a node needs to know and the description does not say.
type Beyond struct {
	Lists  map[string]gateconfig.List // for the phones that ask the gate
	Logins map[string]Login           // of exits, by their ids
	Spent  map[string]bool            // profiles that have used up their traffic
}

// Login lets a node through a proxy.
type Login struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// Render makes the configs of a node.
func Render(f *fleet.Fleet, mods module.Set, seed keys.Seed, n *fleet.Node, more Beyond) (*Config, error) {
	c := &Config{List: List{Node: n.ID, Entries: []ListEntry{}, Routes: []ListRoute{}, Profiles: []ListProfile{}, Removed: []ListRemoved{}}}
	uses := f.Uses(n)
	people := slices.DeleteFunc(slices.Clone(uses), func(u fleet.Use) bool { return more.Spent[u.Profile.ID] })
	t := &traffic{fleet: f, mods: mods, seed: seed, node: n, logins: more.Logins, outbounds: map[string]bool{}}
	if err := t.plan(); err != nil {
		return nil, err
	}
	c.Data = t.data()
	gate := gateconfig.Config{Xray: xraySocket, Entries: []gateconfig.Entry{}, Ends: map[string]time.Time{}, Links: t.links, Shared: shared(mods, n)}
	var inbounds []obj
	for _, plain := range n.Active() {
		e, err := mods.Bind(seed, n, plain)
		if err != nil {
			return nil, err
		}
		settings, err := e.Config()
		if err != nil {
			return nil, err
		}
		port := Port{e.Module.Network, e.Port}
		if !slices.Contains(c.Ports, port) {
			c.Ports = append(c.Ports, port)
		}
		c.Sites = append(c.Sites, e.Sites()...)
		row := ListEntry{ID: e.ID, Protocol: e.Protocol, Port: port, Revision: e.Revision, Settings: e.Settings(), Edition: e.Module.Edition}
		if e.Also {
			row.Also = &Port{e.Module.Also.Network, e.Port}
			c.Ports, c.Also = append(c.Ports, *row.Also), append(c.Also, *row.Also)
		}
		c.List.Entries = append(c.List.Entries, row)
		users, clients := []gateconfig.User{}, []obj{}
		for _, u := range people {
			phones, err := e.Users(u)
			if err != nil {
				return nil, err
			}
			account := seed.Account(n.ID, u.Profile.ID, u.Route.ID, u.Profile.Revision)
			for _, user := range phones {
				if e.Module.Runs == module.Gate {
					users = append(users, gateconfig.User{Name: u.Name(), Account: account, Settings: user})
					continue
				}
				user["email"] = u.Name()
				clients = append(clients, user)
			}
		}
		check, err := e.CheckUser()
		if err != nil {
			return nil, err
		}
		if e.Module.Runs == module.Gate {
			users = append(users, gateconfig.User{Name: checkName, Account: checkAccount(seed, n), Settings: check})
		} else {
			check["email"] = checkName
			clients = append(clients, check)
		}
		if e.Module.Links > 0 { // at all of them, so that nothing breaks while another one becomes the usual
			for _, from := range t.arrivals {
				account, _, _, err := e.Between(from.From.ID, from.Way.Key())
				if err != nil {
					return nil, err
				}
				if e.Module.Runs == module.Gate {
					users = append(users, gateconfig.User{Name: linkName(from.From.ID, from.Way), Account: linkAccount(seed, n, from), Settings: account})
					continue
				}
				account["email"] = linkName(from.From.ID, from.Way)
				clients = append(clients, account)
			}
		}
		if e.Module.Runs == module.Gate {
			gate.Entries = append(gate.Entries, gateconfig.Entry{ID: e.ID, Port: e.Port, Settings: settings, Users: users})
			continue
		}
		inside, _ := settings["settings"].(obj)
		if inside == nil {
			inside = obj{}
			settings["settings"] = inside
		}
		inside["clients"] = clients
		plain.Fine.Over(settings)
		settings["tag"] = tagEntry + e.ID
		if x := gate.SharedAt(e.Port); x != nil {
			settings["listen"] = x.Names[mods.Name(plain)]
		} else {
			settings["port"] = e.Port
		}
		inbounds = append(inbounds, settings)
	}
	if len(inbounds) == 0 && len(gate.Entries) == 0 {
		c.Empty = true
		return c, nil
	}
	if len(gate.Entries) > 0 {
		if gate.Lists = more.Lists; len(more.Lists) > 0 {
			c.List.Lists = hash(render(more.Lists))
		}
		clients := []obj{{"id": checkAccount(seed, n), "email": checkName}}
		if slices.ContainsFunc(n.Active(), func(e *fleet.Entry) bool { return mods[e.Protocol].Runs == module.Gate && mods[e.Protocol].Links > 0 }) {
			for _, from := range t.arrivals {
				clients = append(clients, obj{"id": linkAccount(seed, n, from), "email": linkName(from.From.ID, from.Way)})
			}
		}
		for _, u := range people {
			clients = append(clients, obj{"id": seed.Account(n.ID, u.Profile.ID, u.Route.ID, u.Profile.Revision), "email": u.Name()})
		}
		inbounds = append(inbounds, obj{"tag": tagGate, "listen": xraySocket, "protocol": "vless",
			"settings": obj{"clients": clients, "decryption": "none"}})
	}
	c.fillList(f, uses, more.Spent)
	c.fillWays(t)
	for _, u := range uses {
		if end := End(f, u.Profile); !end.IsZero() {
			gate.Ends[u.Name()] = end
		}
	}
	t.sniff(inbounds)
	c.Xray = render(xray(t, inbounds))
	c.Gate = render(gate)
	for _, in := range inbounds {
		in["settings"].(obj)["clients"] = nil
	}
	c.List.XrayShape = hash(render(xray(t, inbounds)))
	for i := range gate.Entries {
		gate.Entries[i].Users = nil
	}
	gate.Ends, gate.Lists = nil, nil
	c.List.GateShape = hash(render(gate))
	return c, nil
}

// shared finds the ports with several entries. The gate stands there and passes to Xray what belongs to it.
func shared(mods module.Set, n *fleet.Node) []gateconfig.Shared {
	var out []gateconfig.Shared
	entries := map[int][]*fleet.Entry{}
	for _, e := range n.Active() {
		if mods[e.Protocol].Network == "tcp" {
			entries[e.Port] = append(entries[e.Port], e)
		}
	}
	for _, port := range slices.Sorted(maps.Keys(entries)) {
		if len(entries[port]) < 2 {
			continue
		}
		x := gateconfig.Shared{Port: port, Names: map[string]string{}}
		hasGate := false
		for _, e := range entries[port] {
			if mods[e.Protocol].Runs == module.Gate {
				hasGate = true
				continue
			}
			socket := runDir + "entry-" + e.ID + ".sock"
			x.Names[mods.Name(e)] = socket
			x.Rest = cmp.Or(x.Rest, socket) // strangers see the site of this one
		}
		if hasGate {
			x.Rest = ""
		}
		out = append(out, x)
	}
	return out
}

// checkAccount is how the gate presents the panel to Xray.
func checkAccount(seed keys.Seed, n *fleet.Node) string { return seed.Account(n.ID, "check.", "", 1) }

// linkAccount is how the gate presents another node to Xray.
func linkAccount(seed keys.Seed, n *fleet.Node, from fleet.Arrival) string {
	return seed.Account(n.ID, linkName(from.From.ID, from.Way), "", 1)
}

func (c *Config) fillList(f *fleet.Fleet, uses []fleet.Use, spent map[string]bool) {
	for _, r := range f.Routes {
		if slices.ContainsFunc(uses, func(u fleet.Use) bool { return u.Route == r }) {
			c.List.Routes = append(c.List.Routes, ListRoute{ID: r.ID, Name: r.Name, Number: r.Number})
		}
	}
	for _, u := range uses {
		p := u.Profile
		if last := len(c.List.Profiles) - 1; last >= 0 && c.List.Profiles[last].ID == p.ID {
			c.List.Profiles[last].Routes = append(c.List.Profiles[last].Routes, u.Route.ID)
			continue
		}
		row := ListProfile{ID: p.ID, Name: p.Name, Group: p.Group, Routes: []string{u.Route.ID}, Revision: p.Revision, Number: p.Number, Spent: spent[p.ID]}
		if until := f.UntilOf(p); !until.IsZero() {
			row.Until = until.Format(time.DateOnly)
		}
		c.List.Profiles = append(c.List.Profiles, row)
	}
	for _, x := range f.Removed {
		c.List.Removed = append(c.List.Removed, ListRemoved{x.ID, x.Revision, x.Number})
	}
}

// xray returns the config of Xray. It depends on people only through the lists of clients: rules look at
// the route in the name of a client, so that somebody can come or go without a restart.
func xray(t *traffic, inbounds []obj) obj {
	rules := append([]obj{
		{"inboundTag": []string{tagAPIIn}, "outboundTag": tagAPI},
		{"inboundTag": []string{tagDNS}, "outboundTag": tagDirect},
	}, t.rules...)
	routing := obj{"domainStrategy": "IPOnDemand", "rules": rules}
	if len(t.balancers) > 0 {
		routing["balancers"] = t.balancers
	}
	control := obj{"tag": tagAPIIn, "listen": apiSocket, "protocol": "dokodemo-door",
		"settings": obj{"address": "127.0.0.1", "port": 1, "network": "unix"}}
	out := obj{
		"log":    obj{"loglevel": "warning", "access": "none"},
		"stats":  obj{},
		"api":    obj{"tag": tagAPI, "services": []string{"HandlerService", "StatsService"}},
		"policy": obj{"levels": obj{"0": obj{"statsUserUplink": true, "statsUserDownlink": true}}},
		// Names are resolved to match addresses and to leave the node. An answer with a private
		// address counts as none in both places.
		"dns": obj{"servers": []obj{{"address": "1.1.1.1", "unexpectedIPs": private}, {"address": "8.8.8.8", "unexpectedIPs": private}},
			"tag": tagDNS, "enableParallelQuery": true, "queryStrategy": "UseSystem"},
		"inbounds":  append([]obj{control}, inbounds...),
		"outbounds": append([]obj{{"tag": tagBlock, "protocol": "blackhole"}, direct}, t.more...),
		"routing":   routing,
	}
	if len(t.watched) > 0 {
		out["observatory"] = obj{"subjectSelector": t.watched, "probeUrl": probe, "probeInterval": "20s", "enableConcurrency": true}
	}
	t.node.Fine.Over(out)
	return out
}

func render(v any) []byte {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		panic(err) // only plain values come here
	}
	return []byte(b.String())
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
