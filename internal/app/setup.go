package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

var sprintf = fmt.Sprintf

const start = `# Everything Hopium manages. Edit it as you like, comments stay. Afterwards run "hopium apply".
# There are no secrets here. They are in the folder "secrets": keep a copy of it in a safe place, without it
# everybody needs a new link.
version: 1
`

// Prepare makes a new folder for Hopium. What is there already stays.
func (a *App) Prepare() error {
	if err := os.MkdirAll(a.secret(""), 0o700); err != nil {
		return err
	}
	_, err := os.Stat(a.path())
	exists := err == nil
	for _, step := range []struct {
		path string
		make func(path string) error
	}{
		{a.secret(seedName), func(p string) error {
			if exists {
				return problem.New("secret-missing", "path", p) // a new seed would break all links
			}
			_, err := keys.NewSeed(p)
			return err
		}},
		{a.secret(keyName), remote.NewKey},
		{a.secret(".gitignore"), func(p string) error { return fleet.WriteFile(p, []byte("*\n"), 0o600) }},
		{a.path(), func(p string) error { return fleet.WriteFile(p, []byte(start), 0o644) }},
	} {
		if _, err := os.Lstat(step.path); errors.Is(err, fs.ErrNotExist) {
			if err := step.make(step.path); err != nil {
				return err
			}
		}
	}
	return nil
}

// Init is Prepare for the terminal.
func (a *App) Init() error {
	if err := a.Prepare(); err != nil {
		return err
	}
	command, err := a.Allow()
	if err != nil {
		return err
	}
	a.say("Hopium lives in %s now. Keep a copy of its folder \"secrets\" in a safe place.\n", a.Dir)
	a.say("To let it into a server, run this there as root:\n  %s\n", command)
	a.say("Then add the server:\n  hopium add server NAME ADDRESS")
	return nil
}

// Allow returns the command that lets Hopium into a server as root and shows the fingerprint of that server. It
// works for root and for a user with sudo, some systems have no sudo at all.
func (a *App) Allow() (string, error) {
	key, err := remote.ReadKey(a.secret(keyName))
	return `$(command -v sudo) sh -c "umask 077; mkdir -p /root/.ssh; echo '` + key.Public() +
		`' >> /root/.ssh/authorized_keys; ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub"`, err
}

func allow(key remote.Key) string {
	if key == (remote.Key{}) {
		return ""
	}
	return "mkdir -p ~/.ssh && echo '" + key.Public() + "' >> ~/.ssh/authorized_keys"
}

// NewServer is a machine to add.
type NewServer struct {
	Name, Address, SSH string
	HostKey            string     // confirmed already, otherwise there will be a question
	Entries            []NewEntry // none is one of the usual protocol
	Route, Group       string     // names of a new route and of the first group, empty are usual ones
}

// usualProtocol needs no domain and few connections: some networks stop a server that gets many.
const usualProtocol = "vless-xhttp"

// Ports to offer when the usual one is taken. They are usual for HTTPS too.
var spare = []int{8443, 2053, 2083, 2087, 2096}

// AddServer writes a server with entries and a route into the file and returns its id. The server itself is
// not changed.
func (a *App) AddServer(ctx context.Context, x NewServer) (string, error) {
	done, err := a.open()
	if err != nil {
		return "", err
	}
	defer done()
	if len(x.Entries) == 0 {
		x.Entries = []NewEntry{{}}
	}
	for i := range x.Entries {
		entry := &x.Entries[i]
		entry.Protocol = cmp.Or(entry.Protocol, usualProtocol)
		if _, err := a.protocol(x.Name, entry.Protocol); err != nil {
			return "", err
		}
	}
	e, f, err := a.edit()
	if err != nil {
		return "", err
	}
	id := fleet.NewID(x.Name, "server")
	a.describe(e, id, x)
	if f, err = a.result(e); err != nil {
		return "", err
	}
	n := f.Node(id)
	m, err := a.meet(ctx, n)
	if err != nil {
		return "", err
	}
	defer m.Close()
	if n.HostKey != "" {
		e.Set(n.HostKey, "nodes", id, "host_key")
	}
	s, err := node.Look(ctx, m)
	if err != nil {
		return "", err
	}
	if s.List != nil {
		return "", problem.New("node-has-hopium", "node", x.Name, "id", s.List.Node)
	}
	a.say("%s: %s, %s.", x.Name, s.OS, s.Arch)
	var ways []string
	for _, entry := range x.Entries {
		if site := entry.Fields["site"]; site != "" {
			if err := node.CheckSite(ctx, m, site); err != nil {
				return "", err
			}
		}
		mod, _ := a.protocol(x.Name, entry.Protocol)
		port, site, err := a.writeEntry(ctx, e, m, s, n, mod, entry.Port, entry.Fields)
		if err != nil {
			return "", err
		}
		if site != "" {
			site = " behind " + site
		}
		ways = append(ways, sprintf("%s on port %d%s", mod.Title, port, site))
	}
	name := cmp.Or(x.Route, x.Name)
	route := fleet.NewID(name, "route")
	e.Set(name, "routes", route, "name")
	e.Set([]string{id}, "routes", route, "places")
	switch len(f.Groups) {
	case 0:
		name := cmp.Or(x.Group, "Everyone")
		group := fleet.NewID(name, "group")
		e.Set(name, "groups", group, "name")
		e.Set([]string{route}, "groups", group, "routes")
	case 1:
		e.Set(append(slices.Clone(f.Groups[0].Routes), route), "groups", f.Groups[0].ID, "routes")
	default:
		a.say("There are several groups. Add the route %s to those who need it.", route)
	}
	if f, err = a.result(e); err != nil {
		return "", err
	}
	e.Number(f)
	if _, err = a.save(e); err != nil {
		return "", err
	}
	a.say("%s is in %s: %s.", x.Name, fileName, strings.Join(ways, ", "))
	a.say("Now add somebody and apply:\n  hopium add profile NAME\n  hopium apply")
	return id, nil
}

func (a *App) describe(e *fleet.Editor, id string, x NewServer) {
	e.Set(x.Name, "nodes", id, "name")
	e.Set(x.Address, "nodes", id, "address")
	if x.SSH != "" {
		e.Set(x.SSH, "nodes", id, "ssh")
	}
	if x.HostKey != "" {
		e.Set(x.HostKey, "nodes", id, "host_key")
	}
}

// stranger returns a node that is not in the file yet.
func (a *App) stranger(x NewServer) (*fleet.Node, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	e, _, err := a.edit()
	if err != nil {
		return nil, err
	}
	id := fleet.NewID(x.Name, "server")
	a.describe(e, id, x)
	f, err := a.result(e)
	if err != nil {
		return nil, err
	}
	return f.Node(id), nil
}

// Meet asks a new server for its key and sends it nothing.
func (a *App) Meet(ctx context.Context, x NewServer) (key string, err error) {
	x.HostKey = ""
	n, err := a.stranger(x)
	if err != nil {
		return "", err
	}
	m, err := a.Connect(ctx, n)
	if err == nil {
		m.Close()
	}
	var p *problem.Error
	if errors.As(err, &p) && p.Code == "host-key-new" {
		return p.Values["key"], nil
	}
	return "", err
}

// Offer is what a new server can get.
type Offer struct {
	State *node.State
	Sites []string         // to stand behind, one for every protocol that needs it. Fewer when the usual ones do not fit
	Ports map[string][]int // free ones by the id of a protocol, the best is the first
}

// Inspect looks at a server that is not in the file yet. Its key has been confirmed.
func (a *App) Inspect(ctx context.Context, x NewServer) (*Offer, error) {
	n, err := a.stranger(x)
	if err != nil {
		return nil, err
	}
	m, err := a.Connect(ctx, n)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	s, err := node.Look(ctx, m)
	if err != nil {
		return nil, err
	}
	if s.List != nil {
		return nil, problem.New("node-has-hopium", "node", x.Name, "id", s.List.Node)
	}
	if !s.Systemd {
		return nil, problem.New("node-no-systemd", "node", x.Name, "os", s.OS)
	}
	return a.offer(ctx, m, s, n), nil
}

func (a *App) offer(ctx context.Context, m remote.Machine, s *node.State, n *fleet.Node) *Offer {
	o := &Offer{State: s, Ports: map[string][]int{}}
	for id, mod := range a.mods {
		var halves []int
		for _, p := range append([]int{mod.Port}, spare...) {
			switch by, isHalf := a.taken(s, n, mod, "", p); {
			case slices.Contains(o.Ports[id], p) || slices.Contains(halves, p):
			case by == nil:
				o.Ports[id] = append(o.Ports[id], p)
			case isHalf:
				halves = append(halves, p)
			}
		}
		o.Ports[id] = append(o.Ports[id], halves...)
	}
	n = &fleet.Node{Object: n.Object, Entries: slices.Clone(n.Entries)}
	for _, id := range slices.Sorted(maps.Keys(a.mods)) {
		if f := a.mods[id].Fields["site"]; f.Type != "site" || f.Default != "" {
			continue
		}
		site, err := a.chooseSite(ctx, m, n)
		if err != nil {
			break
		}
		o.Sites = append(o.Sites, site)
		n.Entries = append(n.Entries, &fleet.Entry{Protocol: id, Fields: map[string]fleet.Field{"site": {Text: site}}}) // the next one is another
	}
	return o
}

// OfferEntry is Inspect for one more entry of a server that is in the file.
func (a *App) OfferEntry(ctx context.Context, server string) (*Offer, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	n, err := target(f.Nodes, "server", server, nodeObject)
	if err != nil {
		return nil, err
	}
	m, err := a.Connect(ctx, n)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	s, err := node.Look(ctx, m)
	if err != nil {
		return nil, err
	}
	return a.offer(ctx, m, s, n), nil
}

// meet connects to a server for the first time and leaves its confirmed key in the node.
func (a *App) meet(ctx context.Context, n *fleet.Node) (remote.Machine, error) {
	for {
		m, err := a.Connect(ctx, n)
		switch problem.Code(err) {
		case "host-key-new":
			key, err := a.confirmKey(n.Title(), err)
			if err != nil {
				return nil, err
			}
			n.HostKey = key
		case "ssh-refused":
			if !a.Ask || a.Yes {
				return nil, err
			}
			a.say("The server does not let Hopium in yet. Run this there:\n  %s", allow(a.key))
			fmt.Fprint(a.Out, "Press Enter when it is done, or Ctrl-C to stop. ")
			if _, err := a.In.ReadString('\n'); err != nil {
				return nil, err
			}
		default:
			return m, err
		}
	}
}

// taken returns the program that has a port of a node, or nil. A half of the port is enough to work: either the second
// network of the protocol is taken, or another entry would lose its second one. The site tells whether the entry can stand
// next to another one, without it a different site is meant.
func (a *App) taken(s *node.State, n *fleet.Node, mod *module.Module, site string, port int) (by *node.Listener, isHalf bool) {
	other := &node.Listener{Program: "another entry"}
	for _, e := range n.Active() {
		m := a.mods[e.Protocol]
		switch {
		case e.Port != port || m.Network == mod.Network && m.Shares(mod) && (site == "" || a.mods.Name(e) != strings.ToLower(site)):
		case m.Network == mod.Network:
			return other, false
		case m.Network == mod.Also.Network || m.Also.Network == mod.Network:
			by = other
		}
	}
	if l := s.Taken(node.Port{Network: mod.Network, Port: port}); l != nil {
		return l, false
	}
	if by == nil && mod.Also.Network != "" {
		by = s.Taken(node.Port{Network: mod.Also.Network, Port: port})
	}
	return by, by != nil
}

func (a *App) choosePort(s *node.State, n *fleet.Node, mod *module.Module, site string, wanted int) (int, error) {
	usual := append([]int{mod.Port}, spare...)
	if wanted != 0 {
		usual = []int{wanted}
	}
	first, _ := a.taken(s, n, mod, site, usual[0])
	for _, halvesToo := range []bool{false, true} {
		for i, p := range usual {
			if by, isHalf := a.taken(s, n, mod, site, p); by == nil || halvesToo && isHalf {
				if i > 0 {
					a.say("Port %d belongs to %s, so it is %d.", usual[0], first.Program, p)
				}
				return p, nil
			}
		}
	}
	return 0, problem.New("port-taken", "node", n.Title(), "port", usual[0], "network", mod.Network, "program", first.Program)
}

// chooseSite finds a site for one more entry of a node, another one than those that its entries have.
func (a *App) chooseSite(ctx context.Context, m remote.Machine, n *fleet.Node) (string, error) {
	var last error
	for _, i := range rand.Perm(len(node.Sites)) { // not everybody behind the same one
		if slices.ContainsFunc(n.Entries, func(e *fleet.Entry) bool { return a.mods.Name(e) == node.Sites[i] }) {
			continue
		}
		if last = node.CheckSite(ctx, m, node.Sites[i]); last == nil {
			return node.Sites[i], nil
		}
	}
	return "", errors.Join(problem.New("no-site"), last)
}

// NewEntry is one more way into a server.
type NewEntry struct {
	Server, Protocol string
	Port             int
	Fields           map[string]string
}

// AddEntry writes one more entry of a server into the file.
func (a *App) AddEntry(ctx context.Context, x NewEntry) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	n, err := target(f.Nodes, "server", x.Server, nodeObject)
	if err != nil {
		return err
	}
	mod, err := a.protocol(n.Title(), x.Protocol)
	if err != nil {
		return err
	}
	m, err := a.Connect(ctx, n)
	if err != nil {
		return err
	}
	defer m.Close()
	s, err := node.Look(ctx, m)
	if err != nil {
		return err
	}
	port, _, err := a.writeEntry(ctx, e, m, s, n, mod, x.Port, x.Fields)
	if err != nil {
		return err
	}
	if _, err := a.save(e); err != nil {
		return err
	}
	a.say("%s has %s on port %d in %s now. To make it work: hopium apply", n.Title(), mod.Title, port, fileName)
	return nil
}

// protocol finds a module by the name somebody typed.
func (a *App) protocol(server, name string) (*module.Module, error) {
	if mod := a.mods[strings.ToLower(name)]; mod != nil {
		return mod, nil
	}
	known := slices.Sorted(maps.Keys(a.mods))
	return nil, problem.New("entry-protocol", "entry", server, "protocol", name, "known", strings.Join(known, ", "))
}

// writeEntry puts an entry into the file. It chooses a free port and a site when they are not given, and tells both.
func (a *App) writeEntry(ctx context.Context, e *fleet.Editor, m remote.Machine, s *node.State, n *fleet.Node, mod *module.Module,
	wanted int, fields map[string]string) (port int, site string, err error) {
	if port, err = a.choosePort(s, n, mod, fields["site"], wanted); err != nil {
		return 0, "", err
	}
	if l := s.Taken(node.Port{Network: mod.Also.Network, Port: port}); mod.Also.Network != "" && l != nil {
		a.say("Port %d/%s belongs to %s, so %s works without HTTP/3 there.", port, mod.Also.Network, l.Program, mod.Title)
		if fields = maps.Clone(fields); fields == nil {
			fields = map[string]string{}
		}
		fields[mod.Also.Field] = "false"
	}
	id := fleet.NewID(mod.ID, "entry")
	fresh := &fleet.Entry{Object: fleet.Object{ID: id}, Protocol: mod.ID, Port: port, Fields: map[string]fleet.Field{}}
	e.Set(mod.ID, "nodes", n.ID, "entries", id, "protocol")
	e.Set(port, "nodes", n.ID, "entries", id, "port")
	for name, field := range mod.Fields {
		value, given := fields[name]
		if field.Type == "site" && field.Default == "" {
			if !given {
				if value, err = a.chooseSite(ctx, m, n); err != nil {
					return 0, "", err
				}
				given = true
			}
			site = value
		}
		if field.Type == "domain" && value != "" {
			if err := a.checkDomain(ctx, value, n.Address); err != nil {
				return 0, "", err
			}
		}
		if given && (value != "" || !field.Optional) {
			e.Set(field.Plain(value), "nodes", n.ID, "entries", id, name)
			fresh.Fields[name] = fleet.Field{Text: value}
		}
	}
	n.Entries = append(n.Entries, fresh) // the next one takes another port or another site
	for name, value := range fields {    // unknown ones, the check names them
		if _, ok := mod.Fields[name]; !ok {
			e.Set(value, "nodes", n.ID, "entries", id, name)
		}
	}
	return port, site, nil
}

// RemoveEntry takes an entry out of the file.
func (a *App) RemoveEntry(server, entry string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	n, err := target(f.Nodes, "server", server, nodeObject)
	if err != nil {
		return err
	}
	var x *fleet.Entry
	if same := slices.DeleteFunc(slices.Clone(n.Entries), func(e *fleet.Entry) bool { return e.Protocol != entry }); len(same) == 1 {
		x = same[0]
	} else if x, err = target(n.Entries, "entry", entry, entryObject); err != nil {
		return err
	}
	e.Delete("nodes", n.ID, "entries", x.ID)
	if _, err := a.save(e); err != nil {
		return err
	}
	a.say("%s is out of %s. To close it on the server: hopium apply", x.Title(), fileName)
	return nil
}
