package node

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
		Settings string `json:"settings"` // of the protocol, no secrets
	}
	ListRoute struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Number int    `json:"number"`
	}
	ListProfile struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Group    string   `json:"group,omitempty"`
		Routes   []string `json:"routes"` // that enter at this node
		Revision int      `json:"revision"`
		Number   int      `json:"number"`
		Until    string   `json:"until,omitempty"` // the last day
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
	Sites      []string // that have to be opened from the node first
	Empty      bool     // there is nothing to run
}

// End is the moment when the access of a profile ends: after its last day, in UTC.
func End(p *fleet.Profile) time.Time {
	if p.Until.IsZero() {
		return p.Until
	}
	return p.Until.AddDate(0, 0, 1)
}

// Render makes the configs of a node. The lists are for the phones that ask its gate.
func Render(f *fleet.Fleet, mods module.Set, seed keys.Seed, n *fleet.Node, lists map[string]gateconfig.List) (*Config, error) {
	c := &Config{List: List{Node: n.ID, Entries: []ListEntry{}, Routes: []ListRoute{}, Profiles: []ListProfile{}, Removed: []ListRemoved{}}}
	uses := f.Uses(n)
	gate := gateconfig.Config{Xray: xraySocket, Entries: []gateconfig.Entry{}, Ends: map[string]time.Time{}}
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
		c.Ports = append(c.Ports, port)
		c.Sites = append(c.Sites, e.Sites()...)
		c.List.Entries = append(c.List.Entries, ListEntry{e.ID, e.Protocol, port, e.Revision, e.Settings()})
		users, clients := []gateconfig.User{}, []obj{}
		for _, u := range uses {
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
		settings["tag"], settings["port"] = tagEntry+e.ID, e.Port
		inbounds = append(inbounds, settings)
	}
	if len(inbounds) == 0 && len(gate.Entries) == 0 {
		c.Empty = true
		return c, nil
	}
	if len(gate.Entries) > 0 {
		if gate.Lists = lists; len(lists) > 0 {
			c.List.Lists = hash(render(lists))
		}
		clients := []obj{}
		for _, u := range uses {
			clients = append(clients, obj{"id": seed.Account(n.ID, u.Profile.ID, u.Route.ID, u.Profile.Revision), "email": u.Name()})
		}
		inbounds = append(inbounds, obj{"tag": tagGate, "listen": xraySocket, "protocol": "vless",
			"settings": obj{"clients": clients, "decryption": "none"}})
	}
	c.fillList(f, uses)
	for _, u := range uses {
		if end := End(u.Profile); !end.IsZero() {
			gate.Ends[u.Name()] = end
		}
	}
	c.Xray = render(xray(f, n, inbounds))
	c.Gate = render(gate)
	for _, in := range inbounds {
		in["settings"].(obj)["clients"] = nil
	}
	c.List.XrayShape = hash(render(xray(f, n, inbounds)))
	for i := range gate.Entries {
		gate.Entries[i].Users = nil
	}
	gate.Ends, gate.Lists = nil, nil
	c.List.GateShape = hash(render(gate))
	return c, nil
}

func (c *Config) fillList(f *fleet.Fleet, uses []fleet.Use) {
	for _, r := range f.Routes {
		if slices.ContainsFunc(uses, func(u fleet.Use) bool { return u.Route == r }) {
			c.List.Routes = append(c.List.Routes, ListRoute{r.ID, r.Name, r.Number})
		}
	}
	for _, u := range uses {
		p := u.Profile
		if last := len(c.List.Profiles) - 1; last >= 0 && c.List.Profiles[last].ID == p.ID {
			c.List.Profiles[last].Routes = append(c.List.Profiles[last].Routes, u.Route.ID)
			continue
		}
		row := ListProfile{p.ID, p.Name, p.Group, []string{u.Route.ID}, p.Revision, p.Number, ""}
		if !p.Until.IsZero() {
			row.Until = p.Until.Format(time.DateOnly)
		}
		c.List.Profiles = append(c.List.Profiles, row)
	}
	for _, x := range f.Removed {
		c.List.Removed = append(c.List.Removed, ListRemoved{x.ID, x.Revision, x.Number})
	}
}

// xray returns the config of Xray. It depends on people only through the lists of clients: rules look at
// the route in the name of a client, so that somebody can come or go without a restart.
func xray(f *fleet.Fleet, n *fleet.Node, inbounds []obj) obj {
	rules := []obj{
		{"inboundTag": []string{tagAPIIn}, "outboundTag": tagAPI},
		{"inboundTag": []string{tagDNS}, "outboundTag": tagDirect},
		{"ip": private, "outboundTag": tagBlock},
	}
	for _, r := range f.Routes {
		if !r.Off && f.First(r) == n {
			rules = append(rules, obj{"user": []string{`regexp:\|` + r.ID + "$"}, "outboundTag": tagDirect})
		}
	}
	control := obj{"tag": tagAPIIn, "listen": apiSocket, "protocol": "dokodemo-door",
		"settings": obj{"address": "127.0.0.1", "port": 1, "network": "unix"}}
	return obj{
		"log":    obj{"loglevel": "warning", "access": "none"},
		"stats":  obj{},
		"api":    obj{"tag": tagAPI, "services": []string{"HandlerService", "StatsService"}},
		"policy": obj{"levels": obj{"0": obj{"statsUserUplink": true, "statsUserDownlink": true}}},
		// Names are resolved to match addresses and to leave the node. An answer with a private
		// address counts as none in both places.
		"dns": obj{"servers": []obj{{"address": "1.1.1.1", "unexpectedIPs": private}, {"address": "8.8.8.8", "unexpectedIPs": private}},
			"tag": tagDNS, "enableParallelQuery": true, "queryStrategy": "UseSystem"},
		"inbounds":  append([]obj{control}, inbounds...),
		"outbounds": []obj{{"tag": tagBlock, "protocol": "blackhole"}, direct},
		"routing":   obj{"domainStrategy": "IPOnDemand", "rules": rules},
	}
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
