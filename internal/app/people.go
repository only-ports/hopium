package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

// NewProfile is what somebody gets.
type NewProfile struct {
	Name  string
	Group string // may be empty while there is only one
	Until string // the last day, or empty

	Traffic string // a limit, or empty
}

// AddProfile gives access to somebody, prints the links and returns the id. It works at once and nobody else
// notices.
func (a *App) AddProfile(ctx context.Context, x NewProfile) (string, error) {
	done, err := a.open()
	if err != nil {
		return "", err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return "", err
	}
	if len(f.Groups) == 0 {
		return "", problem.New("no-nodes")
	}
	group := f.Groups[0]
	if x.Group != "" {
		if group, err = target(f.Groups, "group", x.Group, groupObject); err != nil {
			return "", err
		}
	} else if len(f.Groups) > 1 {
		return "", problem.New("group-needed")
	}
	id := fleet.NewID(x.Name, "profile")
	e.Set(x.Name, "profiles", id, "name")
	e.Set(group.ID, "profiles", id, "group")
	if x.Until != "" {
		day, err := time.Parse(time.DateOnly, x.Until)
		if err != nil {
			return "", problem.New("until-wrong", "text", x.Until)
		}
		e.Set(day, "profiles", id, "until")
	}
	set(e, &x.Traffic, "profiles", id, "traffic")
	if f, err = a.result(e); err != nil {
		return "", err
	}
	e.Number(f)
	if f, err = a.save(e); err != nil {
		return "", err
	}
	a.say("%s is in %s.", x.Name, group.Title())
	failed := a.access(ctx, e, f, nil, []string{id}, nil)
	return id, errors.Join(failed, a.printLinks(e, f, f.Profile(id), Show{Code: true}))
}

// RemoveProfile takes access away for good.
func (a *App) RemoveProfile(ctx context.Context, name string) error {
	return a.change(ctx, name, "Remove %s for good? The link will never work again.", func(e *fleet.Editor, p *fleet.Profile) {
		e.Forget(p, a.Now())
	})
}

// ReplaceKeys makes the old link useless and prints a new one.
func (a *App) ReplaceKeys(ctx context.Context, name string) error {
	return a.change(ctx, name, "Give %s a new link? The old one will stop working.", func(e *fleet.Editor, p *fleet.Profile) {
		e.Set(p.Revision+1, "profiles", p.ID, "revision")
		e.Delete("profiles", p.ID, "phones_given")
	})
}

// ProfileEdit is what can be changed about a profile. What is nil stays.
type ProfileEdit struct {
	Name  *string
	Until *string // empty is no end
	Off   *bool

	Traffic *string   // empty is no limit
	Group   *string   // the id of another group
	Routes  *[]string // instead of those of the group, an empty list goes back to them
}

// EditProfile changes a profile everywhere at once.
func (a *App) EditProfile(ctx context.Context, id string, x ProfileEdit) error {
	var day time.Time
	if x.Until != nil && *x.Until != "" {
		var err error
		if day, err = time.Parse(time.DateOnly, *x.Until); err != nil {
			return problem.New("until-wrong", "text", *x.Until)
		}
	}
	return a.change(ctx, id, "Change %s?", func(e *fleet.Editor, p *fleet.Profile) {
		if x.Name != nil {
			e.Set(*x.Name, "profiles", p.ID, "name")
		}
		if x.Until != nil {
			e.Delete("profiles", p.ID, "until")
			if !day.IsZero() {
				e.Set(day, "profiles", p.ID, "until")
			}
		}
		if x.Off != nil {
			e.Delete("profiles", p.ID, "off")
			if *x.Off {
				e.Set(true, "profiles", p.ID, "off")
			}
		}
		set(e, x.Traffic, "profiles", p.ID, "traffic")
		set(e, x.Group, "profiles", p.ID, "group")
		if x.Routes != nil {
			e.Delete("profiles", p.ID, "routes")
			if len(*x.Routes) > 0 {
				e.Set(*x.Routes, "profiles", p.ID, "routes")
			}
		}
	})
}

func (a *App) change(ctx context.Context, name, question string, edit func(*fleet.Editor, *fleet.Profile)) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	p, err := target(f.Profiles, "profile", name, profileObject)
	if err != nil {
		return err
	}
	if err := a.confirm(sprintf(question, p.Title())); err != nil {
		return err
	}
	before := nodesOf(f, p)
	edit(e, p)
	if f, err = a.save(e); err != nil {
		return err
	}
	failed := a.access(ctx, e, f, before, []string{p.ID}, nil)
	if now := f.Profile(p.ID); now != nil {
		return errors.Join(failed, a.printLinks(e, f, now, Show{Code: true}))
	}
	return failed
}

func nodesOf(f *fleet.Fleet, p *fleet.Profile) map[string]bool {
	out := map[string]bool{}
	for _, r := range f.RoutesOf(p) {
		for _, n := range f.Starts(r) {
			out[n.ID] = true
		}
	}
	return out
}

// access brings profiles and groups to the nodes they are about and leaves alone every other change that waits in the
// file. Before is where they had access until now.
func (a *App) access(ctx context.Context, e *fleet.Editor, f *fleet.Fleet, before map[string]bool, profiles, groups []string) error {
	data, err := e.Bytes()
	if err != nil {
		return err
	}
	where := maps.Clone(before)
	if where == nil {
		where = map[string]bool{}
	}
	for _, id := range profiles {
		if p := f.Profile(id); p != nil {
			maps.Copy(where, nodesOf(f, p))
		}
	}
	// All servers at once: somebody waits for the link.
	problems := make([]error, len(f.Nodes))
	var wait sync.WaitGroup
	for i, n := range f.Nodes {
		if where[n.ID] {
			wait.Go(func() { problems[i] = a.accessAt(ctx, n, data, profiles, groups) })
		}
	}
	wait.Wait()
	var failed []error
	var silent []string
	for i, err := range problems {
		if err != nil {
			failed = append(failed, err, problem.New("access-waits", "node", f.Nodes[i].Title()))
			silent = append(silent, f.Nodes[i].ID)
		}
	}
	if len(f.Nodes) > 1 {
		a.spread(ctx, silent...)
	}
	a.settle()
	return errors.Join(failed...)
}

func (a *App) accessAt(ctx context.Context, n *fleet.Node, text []byte, profiles, groups []string) error {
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
		a.say("%s: Hopium is not there yet. Run: hopium apply", n.Title())
		return nil
	}
	data, err := fleet.Carry(s.Description, text, profiles, groups)
	if err != nil {
		return err
	}
	f, err := fleet.Parse("applied", data)
	if err != nil {
		return err
	}
	there := f.Node(n.ID)
	if there == nil {
		return problem.New("access-needs-restart", "node", n.Title())
	}
	p, _, err := a.planFor(ctx, s, f, data, there)
	if err != nil {
		return err
	}
	if len(p.Restart) > 0 {
		return problem.New("access-needs-restart", "node", n.Title())
	}
	if !p.Empty() {
		if err := a.put(ctx, &visit{node: there, machine: m, plan: p, data: data}); err != nil {
			return err
		}
	} else if err := a.remember(n.ID, s.Description); err != nil {
		return err
	}
	a.say("%s: done, nobody else has noticed.", n.Title())
	return nil
}

// Show is how links are given out.
type Show struct {
	Code   bool   // draw QR codes
	Phone  int    // whose code it is where every phone has its own key, the first one by default
	Folder string // where to write the files for these phones
}

// Link prints the links of a profile, or of everybody.
func (a *App) Link(name string, x Show) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	if e.Number(f) { // addresses of phones are made from the numbers
		if f, err = a.save(e); err != nil {
			return err
		}
	}
	people := f.Profiles
	if name != "" {
		p, err := target(f.Profiles, "profile", name, profileObject)
		if err != nil {
			return err
		}
		people = []*fleet.Profile{p}
	}
	for _, p := range people {
		if err := a.printLinks(e, f, p, x); err != nil {
			return err
		}
	}
	return nil
}

// Way is an entry of a server for one profile: a link, or a file for every phone.
type Way struct {
	Node  *fleet.Node
	Entry *module.Entry
	Title string
	File  string // the name of files, without the number of a phone and the ending
	use   fleet.Use
}

// Route is the name of the way behind it.
func (w *Way) Route() string { return w.use.Route.Title() }

// Text is the link, or the file of a phone.
func (w *Way) Text(phone int) (string, error) { return w.Entry.Link(w.use, phone, w.Title) }

// ways returns everything a profile can connect to.
func (a *App) ways(f *fleet.Fleet, p *fleet.Profile) ([]*Way, error) {
	var out []*Way
	names := map[string]bool{}
	for _, r := range f.RoutesOf(p) {
		starts := slices.DeleteFunc(f.Starts(r), func(n *fleet.Node) bool { return n.Off })
		for _, n := range starts {
			for _, plain := range n.Active() {
				e, err := a.mods.Bind(a.seed, n, plain)
				if err != nil {
					return nil, err
				}
				w := &Way{Node: n, Entry: e, Title: r.Title(), use: fleet.Use{Profile: p, Route: r}}
				if len(starts) > 1 {
					w.Title += ", " + n.Title()
				}
				if len(n.Active()) > 1 {
					w.Title += " " + e.Module.Title
				}
				if e.Module.Phones > 0 {
					w.File = tunnelName(r.ID, names)
				}
				out = append(out, w)
			}
		}
	}
	return out, nil
}

// Ways returns everything a profile can connect to.
func (a *App) Ways(id string) ([]*Way, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	e, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	if e.Number(f) { // addresses of phones are made from the numbers
		done, err := a.open()
		if err != nil {
			return nil, err
		}
		defer done()
		if e, f, err = a.edit(); err != nil { // it could have changed before the lock
			return nil, err
		}
		if e.Number(f) {
			if f, err = a.save(e); err != nil {
				return nil, err
			}
		}
	}
	p, err := target(f.Profiles, "profile", id, profileObject)
	if err != nil {
		return nil, err
	}
	return a.ways(f, p)
}

// GivePhone returns the file of a phone and remembers that its key is taken.
func (a *App) GivePhone(id, file string, phone int) (string, error) {
	done, err := a.open()
	if err != nil {
		return "", err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return "", err
	}
	p, err := target(f.Profiles, "profile", id, profileObject)
	if err != nil {
		return "", err
	}
	ways, err := a.ways(f, p)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(ways, func(w *Way) bool { return w.File != "" && w.File == file })
	if i < 0 {
		return "", problem.New("target-unknown", "kind", "file", "name", file, "known", p.Title())
	}
	if last := ways[i].Entry.Module.Phones; phone < 1 || phone > last {
		return "", problem.New("phone-unknown", "phone", phone, "last", last)
	}
	text, err := ways[i].Text(phone)
	if err != nil {
		return "", err
	}
	return text, a.given(e, p, phone)
}

// given writes down which phones have got their key as a file or a code.
func (a *App) given(e *fleet.Editor, p *fleet.Profile, phones ...int) error {
	was := len(p.Given)
	for _, phone := range phones {
		if !slices.Contains(p.Given, phone) {
			p.Given = append(p.Given, phone)
		}
	}
	if len(p.Given) == was {
		return nil
	}
	slices.Sort(p.Given)
	e.Set(p.Given, "profiles", p.ID, "phones_given")
	_, err := a.save(e)
	return err
}

func (a *App) printLinks(e *fleet.Editor, f *fleet.Fleet, p *fleet.Profile, x Show) error {
	if a.Mute {
		return nil
	}
	ways, err := a.ways(f, p)
	if err != nil {
		return err
	}
	for _, w := range ways {
		a.say("\n%s, %s (for %s):", p.Title(), w.Title, orNone(w.Entry.Module.Apps))
		if w.File != "" {
			if err := a.givePhones(e, p, w, x); err != nil {
				return err
			}
			continue
		}
		link, err := w.Text(0)
		if err != nil {
			return err
		}
		if x.Code {
			if err := a.printCode(link); err != nil {
				return err
			}
		}
		a.say("%s", link)
	}
	if len(ways) == 0 {
		a.say("%s has no links: the profile or its routes are switched off.", p.Title())
	}
	return nil
}

// givePhones gives out an entry where every phone has a key of its own.
func (a *App) givePhones(e *fleet.Editor, p *fleet.Profile, w *Way, x Show) error {
	phone, last := max(x.Phone, 1), w.Entry.Module.Phones
	if phone > last {
		return problem.New("phone-unknown", "phone", phone, "last", last)
	}
	if x.Folder != "" {
		folder := filepath.Join(x.Folder, p.ID)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		for _, i := range w.Entry.Phones() {
			text, err := w.Text(i)
			if err != nil {
				return err
			}
			path := filepath.Join(folder, fmt.Sprintf("%s-%d.conf", w.File, i))
			if err := fleet.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
				return err
			}
			a.say("%s", path)
		}
		a.say("Each file is for one phone: two phones with the same one push each other out.")
		return a.given(e, p, w.Entry.Phones()...)
	}
	if x.Code {
		text, err := w.Text(phone)
		if err != nil {
			return err
		}
		if err := a.printCode(text); err != nil {
			return err
		}
		a.say("This code is for one phone, number %d of %d. For another one: hopium link %s --qr --phone NUMBER", phone, last, p.ID)
		return a.given(e, p, phone)
	}
	a.say("Every phone needs its own file or code, there are %d:", last)
	a.say("  hopium link %s --files FOLDER", p.ID)
	a.say("  hopium link %s --qr --phone 1", p.ID)
	return nil
}

// Arrives waits until somebody uses a profile. It returns false when the time is over.
func (a *App) Arrives(ctx context.Context, id string) (bool, error) {
	if err := a.load(); err != nil {
		return false, err
	}
	_, f, err := a.edit()
	if err != nil {
		return false, err
	}
	p, err := target(f.Profiles, "profile", id, profileObject)
	if err != nil {
		return false, err
	}
	var machines []remote.Machine
	var last error
	for _, n := range f.Nodes {
		if !nodesOf(f, p)[n.ID] {
			continue
		}
		m, err := a.Connect(ctx, n)
		if err != nil {
			last = err
			continue
		}
		defer m.Close()
		machines = append(machines, m)
	}
	if len(machines) == 0 {
		return false, last
	}
	for {
		failed := 0
		for _, m := range machines {
			used, err := node.Traffic(ctx, m)
			if node.UsedBy(used, p.ID) > 0 {
				return true, nil
			}
			if err != nil && ctx.Err() == nil {
				failed, last = failed+1, err
			}
		}
		if failed == len(machines) {
			return false, last
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// tunnelName makes the name of a file out of the id of a route. Apps call the tunnel like the file and take at
// most 15 characters, two of them are for the phone.
func tunnelName(route string, taken map[string]bool) string {
	word := route
	if i := strings.LastIndexByte(route, '-'); i > 0 {
		word = route[:i]
	}
	word = strings.Trim(word[:min(len(word), 11)], "-")
	name := word
	for i := 2; taken[name]; i++ {
		name = fmt.Sprint(word, i)
	}
	taken[name] = true
	return name
}

func (a *App) printCode(text string) error {
	c, err := qr.Encode(text, qr.L)
	if err != nil {
		return err
	}
	fmt.Fprint(a.Out, Drawing(c))
	return nil
}

// Drawing is a QR code for a terminal, two rows of it in a line. Black on white is written out, because half of
// the terminals are dark.
func Drawing(c *qr.Code) string {
	const border = 2
	var out strings.Builder
	for y := -border; y < c.Size+border; y += 2 {
		out.WriteString("\x1b[30;107m")
		for x := -border; x < c.Size+border; x++ {
			switch top, bottom := c.Black(x, y), c.Black(x, y+1); {
			case top && bottom:
				out.WriteString("\u2588") // full
			case top:
				out.WriteString("\u2580") // upper half
			case bottom:
				out.WriteString("\u2584") // lower half
			default:
				out.WriteByte(' ')
			}
		}
		out.WriteString("\x1b[0m\n")
	}
	return out.String()
}
