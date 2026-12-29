package app

import (
	"context"
	"maps"
	"slices"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/problem"
)

// GroupEdit is what can be changed about a group. What is nil stays.
type GroupEdit struct {
	Name    *string
	Routes  *[]string
	Until   *string // empty is no end
	Traffic *string // empty is no limit
	Off     *bool
}

func (x GroupEdit) write(e *fleet.Editor, id string) error {
	set(e, x.Name, "groups", id, "name")
	if x.Routes != nil {
		e.Set(*x.Routes, "groups", id, "routes")
	}
	if err := setDay(e, x.Until, "groups", id, "until"); err != nil {
		return err
	}
	set(e, x.Traffic, "groups", id, "traffic")
	setFlag(e, x.Off, "groups", id, "off")
	return nil
}

// AddGroup writes a group and returns its id. Nobody is in it yet, so no server has to know.
func (a *App) AddGroup(x GroupEdit) (string, error) {
	if x.Name == nil || *x.Name == "" {
		return "", problem.New("name-needed")
	}
	if x.Routes == nil {
		x.Routes = &[]string{}
	}
	id := fleet.NewID(*x.Name, "group")
	return id, a.alter(func(e *fleet.Editor, _ *fleet.Fleet) error { return x.write(e, id) })
}

// EditGroup changes a group for everybody in it at once.
func (a *App) EditGroup(ctx context.Context, name string, x GroupEdit) error {
	return a.regroup(ctx, name, func(e *fleet.Editor, _ *fleet.Fleet, g *fleet.Group) error { return x.write(e, g.ID) })
}

// RemoveGroup takes a group out. Its profiles go to another one, without a name they are removed for good.
func (a *App) RemoveGroup(ctx context.Context, name, to string) error {
	return a.regroup(ctx, name, func(e *fleet.Editor, f *fleet.Fleet, g *fleet.Group) error {
		other := ""
		if to != "" {
			next, err := target(f.Groups, "group", to, groupObject)
			if err != nil {
				return err
			}
			if other = next.ID; other == g.ID {
				return problem.New("group-same")
			}
		}
		for _, p := range f.Profiles {
			switch {
			case p.Group != g.ID:
			case other == "":
				e.Forget(p, a.Now())
			default:
				e.Set(other, "profiles", p.ID, "group")
			}
		}
		e.Delete("groups", g.ID)
		return nil
	})
}

func (a *App) regroup(ctx context.Context, name string, edit func(*fleet.Editor, *fleet.Fleet, *fleet.Group) error) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, f, err := a.edit()
	if err != nil {
		return err
	}
	g, err := target(f.Groups, "group", name, groupObject)
	if err != nil {
		return err
	}
	var ids []string
	before := map[string]bool{}
	for _, p := range f.Profiles {
		if p.Group == g.ID {
			ids = append(ids, p.ID)
			maps.Copy(before, nodesOf(f, p))
		}
	}
	if err := edit(e, f, g); err != nil {
		return err
	}
	if f, err = a.save(e); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	groups := []string{g.ID}
	for _, id := range ids {
		if p := f.Profile(id); p != nil && !slices.Contains(groups, p.Group) {
			groups = append(groups, p.Group)
		}
	}
	return a.access(ctx, e, f, before, ids, groups)
}
