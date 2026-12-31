package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
)

// listNodes is how many servers know the lists of everybody. The lists hold keys for other servers too, so a break-in
// on one of these opens more than that one.
const listNodes = 2

// remember keeps the description that a server works by. The lists for phones name only what is already there.
func (a *App) remember(id string, description []byte) error {
	path := filepath.Join(a.Dir, appliedDir, id+".yaml")
	if len(description) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, description) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fleet.WriteFile(path, description, 0o600)
}

// applied returns the description that a server works by, or nil.
func (a *App) applied(id string) (*fleet.Fleet, error) {
	data, err := os.ReadFile(filepath.Join(a.Dir, appliedDir, id+".yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := fleet.Parse("applied", data)
	if err != nil {
		return nil, err
	}
	return f, a.mods.Check(f)
}

// place is a server together with the description it works by.
type place struct {
	node *fleet.Node
	in   *fleet.Fleet
}

// places returns all servers in the order of the file. One of them is about to get the given description.
func (a *App) places(f *fleet.Fleet, n *fleet.Node) ([]place, error) {
	_, now, err := a.edit()
	if err != nil {
		return nil, err
	}
	var out []place
	for _, m := range now.Nodes {
		in := f
		if m.ID != n.ID {
			if in, err = a.applied(m.ID); err != nil {
				return nil, err
			}
			if in == nil || in.Node(m.ID) == nil {
				continue
			}
		}
		if there := in.Node(m.ID); there != nil {
			out = append(out, place{there, in})
		}
	}
	return out, nil
}

// lists returns what the gate of a server tells phones, or nothing when it is not one of those that do it.
func (a *App) lists(f *fleet.Fleet, n *fleet.Node) (map[string]gateconfig.List, error) {
	all, err := a.places(f, n)
	if err != nil {
		return nil, err
	}
	var knowing []string
	for _, p := range all {
		if slices.ContainsFunc(p.node.Active(), func(e *fleet.Entry) bool { return a.mods[e.Protocol].Runs == module.Gate }) {
			knowing = append(knowing, p.node.ID)
		}
	}
	if !slices.Contains(knowing[:min(len(knowing), listNodes)], n.ID) {
		return nil, nil
	}
	spent, err := a.spent()
	if err != nil {
		return nil, err
	}
	hasPages := domainOf(n) != ""
	mark := sha256.Sum256(append([]byte("lists of a fleet"), a.seed[:]...))
	out := map[string]gateconfig.List{}
	for _, u := range f.Uses(n) {
		if _, done := out[u.Profile.ID]; done {
			continue
		}
		list := gateconfig.List{ID: u.Profile.ID + "@" + hex.EncodeToString(mark[:6]), Title: u.Profile.Title(), Spent: spent[u.Profile.ID], Servers: []gateconfig.Server{}}
		if until := f.UntilOf(u.Profile); !until.IsZero() {
			list.Until = until.Format(time.DateOnly)
		}
		if hasPages {
			list.Page = a.seed.Page(u.Profile.ID, u.Profile.Revision)
		}
		for _, p := range all {
			if list.Servers, err = a.listOf(list.Servers, p, u.Profile.ID); err != nil {
				return nil, err
			}
		}
		out[u.Profile.ID] = list
	}
	return out, nil
}

// Marks tells what the lists of all profiles look like now, by their ids, to compare them with what apps have taken.
func (a *App) Marks() (map[string]string, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range f.Nodes {
		in, err := a.applied(n.ID)
		if err != nil {
			return nil, err
		}
		if in == nil || in.Node(n.ID) == nil {
			continue
		}
		lists, err := a.lists(in, in.Node(n.ID))
		if err != nil {
			return nil, err
		}
		for id, l := range lists {
			out[id] = l.Mark()
		}
	}
	return out, nil
}

// listOf adds the entries of one server for a profile.
func (a *App) listOf(to []gateconfig.Server, at place, id string) ([]gateconfig.Server, error) {
	p := at.in.Profile(id)
	if p == nil {
		return to, nil
	}
	ways, err := a.ways(at.in, p)
	if err != nil {
		return nil, err
	}
	for _, w := range ways {
		if w.Node != at.node {
			continue
		}
		s := gateconfig.Server{ID: at.node.ID + "/" + w.Entry.ID + "/" + w.use.Route.ID, Title: w.Title}
		for _, phone := range w.Entry.Phones() {
			text, err := w.Text(phone)
			if err != nil {
				return nil, err
			}
			if phone == 0 {
				s.Text = text
			} else {
				s.Phones = append(s.Phones, text)
			}
		}
		to = append(to, s)
	}
	return to, nil
}

// put carries a plan out and remembers what the server works by now.
func (a *App) put(ctx context.Context, v *visit) error {
	tell := a.step
	if v.isAside {
		tell = func(string, ...any) {}
	}
	if err := node.Apply(ctx, v.machine, v.plan, tell); err != nil {
		return err
	}
	if v.plan.Remove {
		return a.remember(v.node.ID, nil)
	}
	return a.remember(v.node.ID, v.data)
}

// spread tells the servers with lists what has changed on the others. Changes that wait in the file are left alone. When
// it does not work, only phones learn about the change later, so this is no reason to call the change itself failed.
func (a *App) spread(ctx context.Context, except ...string) {
	_, f, err := a.edit()
	if err != nil {
		return
	}
	for _, n := range f.Nodes {
		if slices.Contains(except, n.ID) {
			continue
		}
		if in, err := a.applied(n.ID); err != nil || in == nil || in.Node(n.ID) == nil {
			continue
		} else if lists, err := a.lists(in, in.Node(n.ID)); err != nil || lists == nil {
			continue
		}
		a.step("lists", "node", n.Title())
		if err := a.renew(ctx, n); err != nil {
			a.step("lists-wait", "node", n.Title())
			a.say("%s", problem.New("lists-wait", "node", n.Title()).Text())
		}
	}
	a.settle()
}

func (a *App) renew(ctx context.Context, n *fleet.Node) error {
	m, err := a.Connect(ctx, n)
	if err != nil {
		return err
	}
	defer m.Close()
	v := &visit{node: n, machine: m, isAside: true}
	if v.state, err = node.Look(ctx, m); err != nil || v.state.List == nil {
		return err
	}
	v.data = v.state.Description
	f, err := fleet.Parse("applied", v.data)
	if err != nil {
		return err
	}
	if v.node = f.Node(n.ID); v.node == nil {
		return nil
	}
	if v.plan, v.config, err = a.planFor(ctx, v.state, f, v.data, v.node); err != nil || !v.plan.OnlyLists() {
		return err
	}
	return a.put(ctx, v)
}
