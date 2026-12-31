package panel

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
)

func toRules(list []*fleet.Rule) []api.Rule {
	var out []api.Rule
	for _, x := range list {
		out = append(out, api.Rule{Set: x.Set, Filter: x.Filter, Target: api.Target(x.Target)})
	}
	return out
}

func fromRules(list *[]api.Rule) *[]*fleet.Rule {
	if list == nil {
		return nil
	}
	out := []*fleet.Rule{}
	for _, x := range *list {
		out = append(out, &fleet.Rule{Set: x.Set, Filter: x.Filter, Target: fleet.Target(x.Target)})
	}
	return &out
}

func toChange(c node.Change) api.Change {
	return api.Change{Action: string(c.Action), Kind: c.Kind, Name: c.Name, Port: c.Port, Details: toProblems(c.Details)}
}

// describe adds routes, rules and what waits to the state.
func (p *Panel) describe(a *app.App, f *fleet.Fleet, out *api.State) error {
	for _, x := range f.Filters {
		one := api.Filter{ID: x.ID, Name: x.Title(), Lines: slices.Concat(x.Sites, x.Addresses), URL: x.URL, File: x.File}
		if x.URL != "" || x.File != "" {
			one.Long = a.Length(x)
		}
		out.Filters = append(out.Filters, one)
	}
	for _, x := range f.RuleSets {
		out.RuleSets = append(out.RuleSets, api.RuleSet{ID: x.ID, Name: x.Title(), Rules: toRules(x.Rules)})
	}
	for _, r := range f.Routes {
		out.Routes = append(out.Routes, api.Route{ID: r.ID, Name: r.Title(), Off: r.Off, Places: r.Places, Rules: toRules(r.Rules), Rest: api.Target(r.Rest)})
	}
	var err error
	if out.Mark, err = a.Mark(); err != nil {
		return err
	}
	out.CanUndo = a.CanUndo()
	out.Waiting, err = p.waiting(a)
	return err
}

// waiting is asked for with every state, so it is made anew only when some file has changed.
func (p *Panel) waiting(a *app.App) ([]api.Waiting, error) {
	key := a.Stamp()
	p.mu.Lock()
	if p.waits.key == key || p.waits.held > 0 {
		defer p.mu.Unlock()
		return p.waits.list, nil
	}
	p.mu.Unlock()
	list, err := a.Waiting()
	if err != nil {
		return nil, err
	}
	var out []api.Waiting
	for _, w := range list {
		one := api.Waiting{Server: w.Node.ID, Cut: w.Cut}
		for _, c := range w.Changes {
			one.Changes = append(one.Changes, toChange(c))
		}
		out = append(out, one)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waits.key, p.waits.list = key, out
	return out, nil
}

// applyAll brings everything that waits to the servers, one after another. When one fails, it goes back to its old
// settings and the next ones are not touched.
func (p *Panel) applyAll(_ *request, in api.Mark) (api.None, error) {
	a := p.app()
	mark, err := a.Mark()
	if err != nil {
		return api.None{}, err
	}
	if mark != in.Mark {
		return api.None{}, refuse(http.StatusConflict, "changes-old")
	}
	list, err := a.Waiting()
	if err != nil || len(list) == 0 {
		return api.None{}, err
	}
	p.mu.Lock()
	for _, j := range p.jobs {
		if j.State == "running" || j.State == "queued" {
			p.mu.Unlock()
			return api.None{}, refuse(http.StatusConflict, "servers-busy")
		}
	}
	for _, w := range list {
		p.jobs[w.Node.ID] = &api.Job{Kind: "apply", State: "queued", Started: p.Now().Unix()}
	}
	p.mu.Unlock()
	p.work.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		for i, w := range list {
			id := w.Node.ID
			j := &api.Job{Kind: "apply", State: "running", Started: p.Now().Unix()}
			p.mu.Lock()
			p.jobs[id] = j
			p.mu.Unlock()
			if err := p.do(ctx, id, w.Node.Title(), j, func(ctx context.Context, a *app.App) error {
				err := a.Bring(ctx, id)
				if err == nil && i == len(list)-1 { // all of them are ready, now apps may learn about it
					if err := a.Spread(ctx); err != nil {
						p.Log.Println("lists:", err)
					}
				}
				return err
			}); err != nil {
				p.mu.Lock()
				for _, rest := range list[i+1:] {
					delete(p.jobs, rest.Node.ID)
				}
				p.mu.Unlock()
				if err := p.app().Spread(ctx); err != nil { // about those that did work
					p.Log.Println("lists:", err)
				}
				break
			}
		}
		p.lookAround(ctx, "")
	})
	return api.None{}, nil
}

func (p *Panel) versions(*request, api.None) ([]api.Version, error) {
	list, err := p.app().Versions(60)
	var out []api.Version
	for _, v := range list {
		one := api.Version{ID: v.ID, At: v.At.Unix()}
		for _, d := range v.Changes {
			one.Changes = append(one.Changes, api.Change{Action: d.Action, Kind: d.Kind, Name: d.Name, Details: toProblems(d.Details)})
		}
		out = append(out, one)
	}
	return out, err
}

func (p *Panel) goBack(_ *request, in api.ID) (api.None, error) {
	err := p.app().GoBack(in.ID)
	if err == nil {
		p.note("went-back")
	}
	return api.None{}, err
}

func fromRoute(in api.RouteEdit) app.RouteEdit {
	out := app.RouteEdit{Name: trimmed(in.Name), Off: in.Off, Rules: fromRules(in.Rules), Rest: (*fleet.Target)(in.Rest)}
	if in.Places != nil {
		out.Places = *in.Places
	}
	return out
}

func trimmed(s *string) *string {
	if s != nil {
		t := strings.TrimSpace(*s)
		return &t
	}
	return nil
}

func (p *Panel) addRoute(_ *request, in api.RouteEdit) (api.ID, error) {
	var groups []string
	if in.Groups != nil {
		groups = *in.Groups
	}
	id, err := p.app().AddRoute(fromRoute(in), groups...)
	if err == nil {
		p.note("route-added", "name", *trimmed(in.Name))
	}
	return api.ID{ID: id}, err
}

func (p *Panel) editRoute(r *request, in api.RouteEdit) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().EditRoute(id, fromRoute(in))
	if err == nil {
		p.note("route-changed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) removeRoute(r *request, _ api.None) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().RemoveRoute(id)
	if err == nil {
		p.note("route-removed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) where(r *request, _ api.None) (api.Found, error) {
	x, err := p.app().Where(r.Context(), r.PathValue("id"), r.URL.Query().Get("site"))
	if err != nil {
		return api.Found{}, err
	}
	return api.Found{Set: x.Set, Filter: x.Filter, Line: x.Line, Target: api.Target(x.Target), From: x.From, Next: x.Way.Next, Exit: x.Way.Exit, Block: x.Way.Block}, nil
}

func (p *Panel) addFilter(r *request, in api.FilterEdit) (api.ID, error) {
	id, err := p.app().AddFilter(r.Context(), app.FilterEdit{Name: trimmed(in.Name), Lines: in.Lines, URL: trimmed(in.URL)})
	if err == nil {
		p.note("filter-added", "name", *trimmed(in.Name))
	}
	return api.ID{ID: id}, err
}

func (p *Panel) editFilter(r *request, in api.FilterEdit) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().EditFilter(r.Context(), id, app.FilterEdit{Name: trimmed(in.Name), Lines: in.Lines, URL: trimmed(in.URL)})
	if err == nil {
		p.note("filter-changed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) removeFilter(r *request, _ api.None) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().RemoveFilter(id)
	if err == nil {
		p.note("filter-removed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) addRuleSet(_ *request, in api.RuleSetEdit) (api.ID, error) {
	name, rules := "", []*fleet.Rule{}
	if in.Name != nil {
		name = *trimmed(in.Name)
	}
	if in.Rules != nil {
		rules = *fromRules(in.Rules)
	}
	id, err := p.app().AddRuleSet(name, rules)
	if err == nil {
		p.note("rules-added", "name", name)
	}
	return api.ID{ID: id}, err
}

func (p *Panel) editRuleSet(r *request, in api.RuleSetEdit) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().EditRuleSet(id, trimmed(in.Name), fromRules(in.Rules))
	if err == nil {
		p.note("rules-changed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) removeRuleSet(r *request, _ api.None) (api.None, error) {
	id := r.PathValue("id")
	name := p.nameOf(id)
	err := p.app().RemoveRuleSet(id)
	if err == nil {
		p.note("rules-removed", "name", name)
	}
	return api.None{}, err
}

func (p *Panel) putExit(r *request, in api.ExitEdit) (api.ID, error) {
	id, exit := r.PathValue("id"), r.PathValue("entry")
	x := app.ExitEdit{Name: strings.TrimSpace(in.Name), Type: in.Type, Address: strings.TrimSpace(in.Address)}
	if in.Login != nil {
		x.Login = &node.Login{User: in.Login.User, Password: in.Login.Password}
	}
	fresh, err := p.app().PutExit(id, exit, x)
	if err == nil {
		p.note(map[bool]string{true: "exit-added", false: "exit-changed"}[exit == ""], "name", p.nameOf(id), "exit", x.Name)
	}
	return api.ID{ID: fresh}, err
}

func (p *Panel) removeExit(r *request, _ api.None) (api.None, error) {
	id, exit := r.PathValue("id"), r.PathValue("entry")
	name := p.nameOf(exit)
	err := p.app().RemoveExit(id, exit)
	if err == nil {
		p.note("exit-removed", "name", p.nameOf(id), "exit", name)
	}
	return api.None{}, err
}

func fromGroup(in api.GroupEdit) app.GroupEdit {
	return app.GroupEdit{Name: trimmed(in.Name), Routes: in.Routes, Until: in.Until, Traffic: in.Traffic, Off: in.Off}
}

func (p *Panel) addGroup(_ *request, in api.GroupEdit) (api.ID, error) {
	id, err := p.app().AddGroup(fromGroup(in))
	if err == nil {
		p.note("group-added", "name", *trimmed(in.Name))
	}
	return api.ID{ID: id}, err
}

func (p *Panel) editGroup(r *request, in api.GroupEdit) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	id := r.PathValue("id")
	name := p.nameOf(id)
	out, err := p.access(id, p.app().EditGroup(ctx, id, fromGroup(in)), "group-changed", "name", name)
	p.recount(ctx)
	return out, err
}

func (p *Panel) removeGroup(r *request, in api.RemoveGroup) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	id := r.PathValue("id")
	return p.access(id, p.app().RemoveGroup(ctx, id, in.To), "group-removed", "name", p.nameOf(id))
}

// nameOf returns how people call an object.
func (p *Panel) nameOf(id string) string {
	f, _, err := p.app().Read()
	if err != nil {
		return id
	}
	if name := f.Name(id); name != "" {
		return name
	}
	return id
}

func (p *Panel) traffic(r *request, _ api.None) (api.Traffic, error) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 1 || days > 400 {
		days = 30
	}
	out := api.Traffic{Piece: 86400}
	from := p.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	if days <= 2 {
		out.Piece = 3600
		from = p.Now().UTC().Truncate(time.Hour).Add(-time.Duration(days*24-1) * time.Hour)
	}
	out.From = from.Unix()
	rows, err := p.store.Traffic(from, out.Piece)
	for _, x := range rows {
		one := api.TrafficRow{At: x.At, Server: x.Server, Bytes: x.Bytes}
		if link, ok := strings.CutPrefix(x.Name, "link:"); ok {
			one.Link = link
		} else {
			one.Profile, one.Route, _ = strings.Cut(x.Name, "|")
		}
		out.Rows = append(out.Rows, one)
	}
	return out, err
}
