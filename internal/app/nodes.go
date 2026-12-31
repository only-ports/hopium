package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/programs"
	"github.com/only-ports/hopium/internal/remote"
)

// visit is a node during a command.
type visit struct {
	node    *fleet.Node
	machine remote.Machine
	state   *node.State
	plan    *node.Plan
	config  *node.Config
	data    []byte // the description the plan is made from
	isAside bool   // it is a small part of something else, its steps are not told
}

// chosen returns the nodes a command is about: one or all.
func chosen(f *fleet.Fleet, name string) ([]*fleet.Node, error) {
	if name == "" {
		if len(f.Nodes) == 0 {
			return nil, problem.New("no-nodes")
		}
		return f.Nodes, nil
	}
	n, err := target(f.Nodes, "server", name, nodeObject)
	return []*fleet.Node{n}, err
}

// Check reads the file and tells what is wrong with it.
func (a *App) Check() error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	_, f, err := a.edit()
	if err != nil {
		return err
	}
	a.say("%s is right: %s, %s.", fileName, count(len(f.Nodes), "server"), count(len(f.Profiles), "profile"))
	return nil
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprint(n, " ", what, "s")
}

// Plan shows what Apply would do.
func (a *App) Plan(ctx context.Context, name string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	_, visits, err := a.prepare(ctx, name)
	defer leave(visits)
	a.show(visits)
	return err
}

// Apply brings nodes to what the file says.
func (a *App) Apply(ctx context.Context, name string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, visits, failed := a.prepare(ctx, name)
	defer leave(visits)
	if e == nil {
		return failed
	}
	work := a.show(visits)
	if len(work) == 0 {
		return failed
	}
	if err := a.confirm("Apply?"); err != nil {
		return err
	}
	if _, err := a.save(e); err != nil { // numbers and records
		return err
	}
	for i, v := range work {
		if err := a.carryOut(ctx, v); err != nil {
			for _, rest := range work[i+1:] {
				a.say("%s: not touched.", rest.node.Title())
			}
			return errors.Join(failed, err)
		}
	}
	a.spread(ctx)
	return failed
}

// prepare looks at nodes and makes plans. The editor holds what Hopium itself writes into the file: numbers and
// records of profiles that were deleted by hand. Without an editor nothing can be done at all, otherwise the
// error is about nodes that are left out.
func (a *App) prepare(ctx context.Context, name string) (*fleet.Editor, []*visit, error) {
	e, f, err := a.edit()
	if err != nil {
		return nil, nil, err
	}
	nodes, err := chosen(f, name)
	if err != nil {
		return nil, nil, err
	}
	if name == "" {
		nodes = f.Order()
	}
	var failed []error
	var visits []*visit
	for _, n := range nodes {
		a.step("connect", "address", n.SSH)
		m, err := a.Connect(ctx, n)
		if err == nil {
			v := &visit{node: n, machine: m}
			visits = append(visits, v)
			a.step("state")
			v.state, err = node.Look(ctx, m)
		}
		if err != nil {
			failed = append(failed, err)
		}
	}
	for _, v := range visits {
		if v.state != nil {
			recordVanished(e, f, v.state.List, a.Now())
			if err := a.remember(v.node.ID, v.state.Description); err != nil {
				return nil, visits, err
			}
		}
	}
	e.Number(f)
	f, data, err := a.wanted(e)
	if err != nil {
		return nil, visits, err
	}
	for _, v := range visits {
		if v.state == nil {
			continue
		}
		v.node, v.data = f.Node(v.node.ID), data
		a.step("programs", "xray", programs.XrayVersion)
		v.plan, v.config, err = a.planFor(ctx, v.state, f, data, v.node)
		if err == nil && len(v.plan.Restart) > 0 && len(v.config.Sites) > 0 {
			a.step("sites", "sites", strings.Join(v.config.Sites, ", "))
			err = checkSites(ctx, v)
		}
		if err != nil {
			v.plan = nil
			failed = append(failed, err)
		}
	}
	return e, visits, errors.Join(failed...)
}

func checkSites(ctx context.Context, v *visit) error {
	for _, site := range v.config.Sites {
		if err := node.CheckSite(ctx, v.machine, site); err != nil {
			return fmt.Errorf("%s: %w", v.node.Title(), err)
		}
	}
	return nil
}

// recordVanished remembers profiles that a node knows and the file does not, so that nobody gets their ids.
func recordVanished(e *fleet.Editor, f *fleet.Fleet, on *node.List, now time.Time) {
	if on == nil {
		return
	}
	for _, p := range on.Profiles {
		known := f.Profile(p.ID) != nil || slices.ContainsFunc(f.Removed, func(x *fleet.Removed) bool { return x.ID == p.ID })
		if !known {
			e.Record(&fleet.Profile{Object: fleet.Object{ID: p.ID}, Revision: p.Revision, Number: p.Number}, now)
		}
	}
}

func leave(visits []*visit) {
	for _, v := range visits {
		v.machine.Close()
	}
}

// show prints the plans and returns those with something to do.
func (a *App) show(visits []*visit) []*visit {
	var work []*visit
	for _, v := range visits {
		if v.plan == nil {
			continue
		}
		if v.plan.Empty() {
			a.say("%s: nothing to do.", v.plan.Name)
			continue
		}
		work = append(work, v)
		a.printPlan(v.plan)
		if v.plan.First && !v.state.Tested() {
			a.say("  %s", problem.New("advice-system", "os", v.state.OS).Text())
		}
	}
	return work
}

func (a *App) printPlan(p *node.Plan) {
	a.say("%s:", p.Name)
	for _, c := range p.Changes {
		a.say("  %s", c)
	}
	switch {
	case p.Cut == 0:
	case p.Remove:
		a.say("  %s will not get in through this server any more.", count(p.Cut, "profile"))
	default:
		a.say("  %s will lose the connection for a second.", count(p.Cut, "profile"))
	}
}

func (a *App) carryOut(ctx context.Context, v *visit) error {
	a.say("%s: applying...", v.plan.Name)
	if err := a.put(ctx, v); err != nil {
		return err
	}
	a.say("%s: done.", v.plan.Name)
	if len(v.plan.Restart) > 0 && !v.plan.Remove {
		for _, x := range a.advise(ctx, v, nil) {
			a.say("%s: %s", v.plan.Name, x.Text())
			if x.Code == "advice-bbr" {
				a.say("  To turn it on, run this on the server:")
				a.say(`  printf 'net.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n' > /etc/sysctl.d/90-bbr.conf && sysctl --system`)
			}
		}
	}
	return nil
}

// advise finds what only the owner can change. With the list of what is on the server, entries that wait for applying are
// left out: nothing answers there yet, and nothing is wrong with that.
func (a *App) advise(ctx context.Context, v *visit, list *node.List) []*problem.Error {
	isThere := func(p node.Port) bool {
		return list == nil || slices.ContainsFunc(list.Entries, func(e node.ListEntry) bool { return e.Port == p || e.Also != nil && *e.Also == p })
	}
	var silent, names []*problem.Error
	var wait sync.WaitGroup
	closed := v.state.Blocked(v.config.Ports)
	silent = make([]*problem.Error, len(v.config.Ports))
	for i, p := range v.config.Ports {
		switch {
		case slices.Contains(closed, p) || slices.Contains(v.config.Also, p) || !isThere(p):
		case p.Network == "udp":
			silent[i] = problem.New("advice-udp", "port", p.Port)
		default:
			wait.Go(func() {
				if !a.answers(ctx, v.node, p.Port) {
					silent[i] = problem.New("advice-port", "port", p.Port)
				}
			})
		}
	}
	entries := v.node.Active()
	names = make([]*problem.Error, len(entries))
	fast := make([]*problem.Error, len(entries))
	for i, plain := range entries {
		e, err := a.mods.Bind(a.seed, v.node, plain)
		if err != nil || !isThere(node.Port{Network: e.Module.Network, Port: e.Port}) {
			continue // an error is not possible, it has just worked for the config
		}
		if also := (node.Port{Network: e.Module.Also.Network, Port: e.Port}); e.Also && isThere(also) && !slices.Contains(closed, also) {
			wait.Go(func() {
				if link, err := e.CheckLink(); err == nil && !a.HTTP3(ctx, link) {
					fast[i] = problem.New("advice-http3", "protocol", e.Module.Title, "port", e.Port)
				}
			})
		}
		wait.Go(func() {
			for _, site := range e.Sites() {
				if !node.NamePasses(ctx, a.Dial, net.JoinHostPort(v.node.Address, strconv.Itoa(e.Port)), site) {
					names[i] = problem.New("advice-name", "site", site, "protocol", e.Module.Title, "port", e.Port, "sites", strings.Join(node.Sites, ", "))
				}
			}
		})
	}
	wait.Wait()
	var out []*problem.Error
	if len(closed) > 0 {
		var ports []string
		for _, p := range closed {
			ports = append(ports, p.String())
		}
		out = append(out, problem.New("advice-firewall", "firewall", v.state.Firewall, "ports", strings.Join(ports, ", ")))
	}
	out = append(append(append(out, silent...), names...), fast...)
	if v.state.Congestion != "" && v.state.Congestion != "bbr" {
		out = append(out, problem.New("advice-bbr"))
	}
	if off := v.state.Clock.Abs(); off > time.Minute {
		out = append(out, problem.New("advice-clock", "seconds", int(off.Seconds())))
	}
	return slices.DeleteFunc(out, func(x *problem.Error) bool { return x == nil })
}

func (a *App) answers(ctx context.Context, n *fleet.Node, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := a.Dial(ctx, "tcp", net.JoinHostPort(n.Address, strconv.Itoa(port)))
	if err == nil {
		c.Close()
	}
	return err == nil
}

// Seen is how a node was a moment ago.
type Seen struct {
	State   *node.State
	Plan    *node.Plan // nil when it could not be made
	Trouble error      // why
	Advice  []*problem.Error
}

// Look tells how a node is and what is not applied there yet.
func (a *App) Look(ctx context.Context, id string) (*Seen, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, visits, err := a.prepare(ctx, id)
	defer leave(visits)
	if len(visits) == 0 || visits[0].state == nil {
		return nil, err
	}
	v := visits[0]
	s := &Seen{State: v.state, Plan: v.plan, Trouble: err}
	if v.state.List != nil && v.config != nil {
		s.Advice = a.advise(ctx, v, v.state.List)
	}
	return s, nil
}

// ApplyPlan carries out exactly the plan that was looked at. A node without Hopium needs no look.
func (a *App) ApplyPlan(ctx context.Context, id, plan string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, visits, err := a.prepare(ctx, id)
	defer leave(visits)
	if err != nil {
		return err
	}
	v := visits[0]
	if v.plan.ID != plan && !(plan == "" && v.plan.First) && !v.plan.Empty() { // or it has been done already
		return problem.New("plan-old", "node", v.plan.Name)
	}
	if _, err := a.save(e); err != nil { // numbers and records
		return err
	}
	if v.plan.Empty() {
		return nil
	}
	if err := a.put(ctx, v); err != nil {
		return err
	}
	a.spread(ctx, v.node.ID)
	return nil
}

// Improve does for the owner what advise has found: turns BBR on or opens ports in the firewall.
func (a *App) Improve(ctx context.Context, id, code string) error {
	if err := a.load(); err != nil {
		return err
	}
	_, visits, err := a.prepare(ctx, id)
	defer leave(visits)
	if err != nil {
		return err
	}
	v := visits[0]
	switch code {
	case "advice-bbr":
		way, err := node.TurnOnBBR(ctx, v.machine)
		if err == nil && way != "bbr" {
			return problem.New("bbr-missing", "node", v.node.Title())
		}
		return err
	case "advice-firewall":
		return node.OpenPorts(ctx, v.machine, v.state.Blocked(v.config.Ports))
	}
	return nil
}

// ServerEdit is what can be changed about a server without a look at it. What is nil stays.
type ServerEdit struct {
	Name, Address, SSH, HostKey *string
	Fine                        *string // YAML
}

// EditServer writes changes of a server into the file.
func (a *App) EditServer(id string, x ServerEdit) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	n, err := target(f.Nodes, "server", id, nodeObject)
	if err != nil {
		return err
	}
	for field, value := range map[string]*string{"name": x.Name, "address": x.Address, "ssh": x.SSH, "host_key": x.HostKey} {
		if value != nil && *value == "" {
			e.Delete("nodes", n.ID, field)
		} else if value != nil {
			e.Set(*value, "nodes", n.ID, field)
		}
	}
	if x.Fine != nil {
		if err := e.SetFine(*x.Fine, "nodes", n.ID, "xray"); err != nil {
			return err
		}
	}
	_, err = a.save(e)
	return err
}

// Status tells how nodes are.
func (a *App) Status(ctx context.Context, name string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	nodes, err := chosen(f, name)
	if err != nil {
		return err
	}
	f, data, err := a.wanted(e)
	if err != nil {
		return err
	}
	var failed []error
	for i, n := range nodes {
		if i > 0 {
			a.say("")
		}
		if err := a.status(ctx, f, data, f.Node(n.ID)); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (a *App) status(ctx context.Context, f *fleet.Fleet, data []byte, n *fleet.Node) error {
	m, err := a.Connect(ctx, n)
	if err != nil {
		return err
	}
	defer m.Close()
	s, err := node.Look(ctx, m)
	if err != nil {
		return err
	}
	if s.List == nil {
		a.say("%s, %s: Hopium is not there yet. Run: hopium apply", n.Title(), n.Address)
		return nil
	}
	word := "works"
	for _, u := range s.Units {
		if !u.Active {
			word = "DOES NOT WORK, look at it on the server: journalctl -u hopium-node-xray -u hopium-node-gate -n 50"
		}
	}
	a.say("%s, %s: %s", n.Title(), n.Address, word)
	a.say("  %s, Xray %s, BBR is %s", s.OS, s.List.Xray, map[bool]string{true: "on", false: "off"}[s.Congestion == "bbr"])
	if off := s.Clock.Abs(); off > time.Minute {
		a.say("  The clock is wrong by %s, end dates will be too.", off.Round(time.Second))
	}
	var entries, people []string
	for _, x := range s.List.Entries {
		entries = append(entries, fmt.Sprintf("%s on port %d", x.Protocol, x.Port.Port))
	}
	for _, p := range s.List.Profiles {
		text := cmp.Or(p.Name, p.ID)
		if p.Until != "" {
			if day, err := time.Parse(time.DateOnly, p.Until); err == nil && !a.Now().Before(day.AddDate(0, 0, 1)) {
				text += " (ended on " + p.Until + ")"
			} else {
				text += " (until " + p.Until + ")"
			}
		}
		people = append(people, text)
	}
	a.say("  Entries: %s", orNone(entries))
	a.say("  Profiles: %s", orNone(people))
	if p, _, err := a.planFor(ctx, s, f, data, n); err != nil {
		a.say("  %s", err)
	} else if !p.Empty() {
		a.say("  Not applied yet: %s. Look at them: hopium plan", count(len(p.Changes), "change"))
	}
	return nil
}

func orNone(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

// Trust writes down the key a server shows now.
func (a *App) Trust(ctx context.Context, name string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	n, err := target(f.Nodes, "server", name, nodeObject)
	if err != nil {
		return err
	}
	m, err := a.Connect(ctx, n)
	if err == nil {
		m.Close()
		a.say("%s: the key is known already.", n.Title())
		return nil
	}
	if code := problem.Code(err); code != "host-key-new" {
		return err
	}
	key, err := a.confirmKey(n.Title(), err)
	if err != nil {
		return err
	}
	e.Set(key, "nodes", n.ID, "host_key")
	_, err = a.save(e)
	return err
}

func (a *App) confirmKey(name string, met error) (string, error) {
	var p *problem.Error
	errors.As(met, &p)
	key := p.Values["key"]
	a.say("%s shows this key: %s", name, key)
	a.say("To be sure that it is your server, compare it with this command there:")
	a.say("  ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub")
	return key, a.confirm("Is it the same?")
}

// RemoveServer takes Hopium off a machine and the node out of the file. With gone the machine itself is lost.
func (a *App) RemoveServer(ctx context.Context, name string, gone bool) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	n, err := target(f.Nodes, "server", name, nodeObject)
	if err != nil {
		return err
	}
	withoutNode(e, f, n)
	if _, err := a.result(e); err != nil {
		return errors.Join(problem.New("server-needed", "node", n.Title()), err)
	}
	if gone {
		a.say("%s goes out of the file only. If the machine is still alive somewhere, it holds keys and lets people in.", n.Title())
		if err := a.confirm("Forget it?"); err != nil {
			return err
		}
		if _, err := a.save(e); err != nil {
			return err
		}
		err := a.remember(n.ID, nil)
		a.spread(ctx)
		return err
	}
	a.step("connect", "address", n.SSH)
	m, err := a.Connect(ctx, n)
	if err != nil {
		return err
	}
	v := &visit{node: n, machine: m}
	defer leave([]*visit{v})
	n.Off = true
	if v.plan, v.config, v.state, err = a.plan(ctx, m, f, nil, n); err != nil {
		return err
	}
	if v.plan.Empty() {
		a.say("%s: nothing of Hopium is there.", n.Title())
	} else {
		a.printPlan(v.plan)
	}
	if err := a.confirm("Remove it?"); err != nil {
		return err
	}
	if !v.plan.Empty() {
		if err := a.carryOut(ctx, v); err != nil {
			return err
		}
	}
	if _, err := a.save(e); err != nil {
		return err
	}
	a.spread(ctx)
	return nil
}

// EntryEdit is new settings of an entry. A zero port and fields that are not there stay.
type EntryEdit struct {
	Port   int
	Fields map[string]string
	Fine   *string // YAML
	Links  *bool   // other servers come in here
}

// EditEntry changes an entry in the file. Its keys stay, but links hold these settings too.
func (a *App) EditEntry(ctx context.Context, server, entry string, x EntryEdit) error {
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
	old, err := target(n.Entries, "entry", entry, entryObject)
	if err != nil {
		return err
	}
	if x.Port != 0 {
		e.Set(x.Port, "nodes", n.ID, "entries", old.ID, "port")
	}
	for name, value := range x.Fields {
		if value == "" && a.mods[old.Protocol].Fields[name].Optional {
			e.Delete("nodes", n.ID, "entries", old.ID, name)
			continue
		}
		e.Set(a.mods[old.Protocol].Fields[name].Plain(value), "nodes", n.ID, "entries", old.ID, name)
	}
	if x.Links != nil {
		for _, other := range n.Entries { // only one of them
			e.Delete("nodes", n.ID, "entries", other.ID, "links")
		}
		setFlag(e, x.Links, "nodes", n.ID, "entries", old.ID, "links")
	}
	if x.Fine != nil {
		if err := e.SetFine(*x.Fine, "nodes", n.ID, "entries", old.ID, "xray"); err != nil {
			return err
		}
	}
	if _, err := a.result(e); err != nil {
		return err
	}
	if domain := x.Fields["domain"]; domain != "" && domain != old.Fields["domain"].Text {
		if err := a.checkDomain(ctx, domain, n.Address); err != nil {
			return err
		}
	}
	if site := x.Fields["site"]; site != "" && site != old.Fields["site"].Text {
		m, err := a.Connect(ctx, n)
		if err != nil {
			return err
		}
		defer m.Close()
		if err := node.CheckSite(ctx, m, site); err != nil {
			return err
		}
	}
	_, err = a.save(e)
	return err
}

// Read returns what the file says.
func (a *App) Read() (*fleet.Fleet, module.Set, error) {
	if err := a.load(); err != nil {
		return nil, nil, err
	}
	_, f, err := a.edit()
	return f, a.mods, err
}
