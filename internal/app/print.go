package app

import (
	"context"
	"strings"
)

// PrintWhere tells how a route treats a site.
func (a *App) PrintWhere(ctx context.Context, route, site string) error {
	x, err := a.Where(ctx, route, site)
	if err != nil {
		return err
	}
	f, _, err := a.Read()
	if err != nil {
		return err
	}
	rule := "No rule fits"
	if x.Filter != "" {
		rule = sprintf("The rule about %s fits, by the line %s", f.Name(x.Filter), x.Line)
		if x.Set != "" {
			rule += sprintf(" (set %s)", f.Name(x.Set))
		}
	}
	if x.Way.Block {
		a.say("%s. The site is blocked.", rule)
		return nil
	}
	path := []string{f.Name(x.From)}
	for _, place := range x.Way.Next {
		var names []string
		for _, id := range place {
			names = append(names, f.Name(id))
		}
		path = append(path, strings.Join(names, " or "))
	}
	if x.Way.Exit != "" {
		path = append(path, f.Name(x.Way.Exit))
	}
	a.say("%s. The way: %s > the internet.", rule, strings.Join(path, " > "))
	return nil
}

// PrintVersions tells what has changed in the file, the newest first.
func (a *App) PrintVersions() error {
	list, err := a.Versions(30)
	if err != nil {
		return err
	}
	for i, v := range list {
		now := ""
		if i == 0 {
			now = "  (now)"
		}
		a.say("%s%s", v.ID, now)
		for _, c := range v.Changes {
			text := sprintf("  %s %s %s", c.Action, c.Kind, c.Name)
			for j, d := range c.Details {
				text += []string{": ", ", "}[min(j, 1)] + d.Text()
			}
			a.say("%s", text)
		}
	}
	return nil
}

// PrintGoBack makes an older version the present one.
func (a *App) PrintGoBack(id string) error {
	if err := a.confirm("Go back? Servers change only with the next apply."); err != nil {
		return err
	}
	if err := a.GoBack(id); err != nil {
		return err
	}
	a.say("Done. To bring it to the servers: hopium apply")
	return nil
}

// PrintLists renews the lists from the network.
func (a *App) PrintLists(ctx context.Context) error {
	changed, err := a.FetchLists(ctx)
	if len(changed) > 0 {
		a.say("New: %s. To bring them to the servers: hopium apply", strings.Join(changed, ", "))
	} else if err == nil {
		a.say("Nothing has changed.")
	}
	return err
}
