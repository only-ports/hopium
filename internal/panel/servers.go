package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/store"
)

func (p *Panel) state(r *request, _ api.None) (api.State, error) {
	out, err := p.everything()
	if err == nil && r.key != nil && r.key.Group != "" {
		return only(out, r.key.Group), nil
	}
	return out, err
}

func (p *Panel) everything() (api.State, error) {
	var out api.State
	a := p.app()
	f, mods, err := a.Read()
	if err != nil {
		out.Problems = problems(err)
		return out, nil
	}
	if out.Allow, err = a.Allow(); err != nil {
		return out, err
	}
	came, err := p.store.UsedProfiles()
	if err != nil {
		return out, err
	}
	count, err := p.count(a, f)
	if err != nil {
		return out, err
	}
	pages, err := a.Pages()
	if err != nil {
		return out, err
	}
	fine, err := a.FineTexts(f)
	if err != nil {
		return out, err
	}
	if err := p.describe(a, f, &out); err != nil {
		out.Problems = problems(err)
		return out, nil
	}
	if list := p.backups(); len(list) > 0 {
		out.Backup = list[0].At
	}
	for _, m := range mods {
		out.Protocols = append(out.Protocols, toProtocol(m))
	}
	slices.SortFunc(out.Protocols, func(a, b api.Protocol) int { return strings.Compare(a.ID, b.ID) })
	marks := p.marksNow(a)
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range f.Nodes {
		s := api.Server{ID: n.ID, Name: n.Title(), Address: n.Address, SSH: n.SSH, Fine: fine[n.ID], Look: p.looks[n.ID]}
		for _, x := range n.Exits {
			s.Exits = append(s.Exits, api.Exit{ID: x.ID, Name: x.Title(), Type: x.Type, Address: x.Address, HasLogin: a.HasLogin(x.ID)})
		}
		if j := p.jobs[n.ID]; j != nil {
			now := *j
			now.Steps = slices.Clone(j.Steps) // the last one still changes
			s.Job = &now
		}
		for _, e := range n.Active() {
			fields := map[string]string{}
			for name, field := range mods[e.Protocol].Fields {
				fields[name] = field.Default
				if v, ok := e.Fields[name]; ok {
					fields[name] = v.Text
				}
			}
			one := api.Entry{ID: e.ID, Protocol: e.Protocol, Port: e.Port, Fields: fields, Fine: fine[n.ID+"/"+e.ID]}
			if c, ok := p.probes[n.ID+"/"+e.ID]; ok {
				one.Check = &c
			}
			one.Links = mods.Linking(n) == e
			s.Entries = append(s.Entries, one)
		}
		out.Servers = append(out.Servers, s)
	}
	for _, g := range f.Groups {
		one := api.Group{ID: g.ID, Name: g.Title(), Off: g.Off, Routes: g.Routes, Traffic: g.Traffic.String(), Limit: g.Traffic.Bytes, Used: count.groups[g.ID]}
		if !g.Until.IsZero() {
			one.Until = g.Until.Format(time.DateOnly)
		}
		out.Groups = append(out.Groups, one)
	}
	for _, x := range f.Profiles {
		one := api.Profile{ID: x.ID, Name: x.Title(), Group: x.Group, Off: x.Off, Connected: came[x.ID], Page: pages[x.ID], PhonesGiven: x.Given,
			OwnRoutes: x.Routes != nil, OwnUntil: !x.Until.IsZero(), Traffic: x.Traffic.String(), Limit: x.Traffic.Bytes, Used: count.profiles[x.ID], Spent: count.spent[x.ID], Taken: p.takenBy(x, marks)}
		if until := f.UntilOf(x); !until.IsZero() {
			one.Until, one.Ended = until.Format(time.DateOnly), !p.Now().Before(node.End(f, x))
		}
		for _, r := range f.RoutesOf(x) {
			one.Routes = append(one.Routes, r.ID)
			for _, n := range f.Starts(r) {
				if !slices.Contains(one.Servers, n.ID) {
					one.Servers = append(one.Servers, n.ID)
				}
			}
		}
		out.Profiles = append(out.Profiles, one)
	}
	return out, nil
}

func toProtocol(m *module.Module) api.Protocol {
	out := api.Protocol{ID: m.ID, Title: m.Title, Network: m.Network, Also: m.Also.Network, AlsoField: m.Also.Field, Port: m.Port, Names: append([]string{}, m.Names...), Phones: m.Phones, Apps: m.Apps, Fields: map[string]api.Field{}, TellsList: m.Runs == module.Gate, Links: m.Links > 0}
	for name, f := range m.Fields {
		out.Fields[name] = api.Field{Type: f.Type, Options: f.Options, Default: f.Default, Advanced: f.Advanced}
	}
	return out
}

func newServer(in api.NewServer) app.NewServer {
	x := app.NewServer{Name: strings.TrimSpace(in.Name), Address: strings.TrimSpace(in.Address), SSH: strings.TrimSpace(in.SSH),
		HostKey: in.Key, Route: strings.TrimSpace(in.Route), Group: strings.TrimSpace(in.Group)}
	for _, e := range in.Entries {
		x.Entries = append(x.Entries, app.NewEntry{Protocol: e.Protocol, Port: e.Port, Fields: e.Fields})
	}
	return x
}

func (p *Panel) meet(r *request, in api.NewServer) (api.Key, error) {
	key, err := p.app().Meet(r.Context(), newServer(in))
	return api.Key{Key: key}, err
}

func toOffer(o *app.Offer) api.Offer {
	return api.Offer{OS: o.State.OS, Arch: o.State.Arch, Tested: o.State.Tested(), Sites: append([]string{}, o.Sites...), Ports: o.Ports}
}

func (p *Panel) inspect(r *request, in api.NewServer) (api.Offer, error) {
	if in.Key == "" {
		return api.Offer{}, refuse(http.StatusBadRequest, "request-wrong", "detail", "key")
	}
	o, err := p.app().Inspect(r.Context(), newServer(in))
	if err != nil {
		return api.Offer{}, err
	}
	return toOffer(o), nil
}

func (p *Panel) offer(r *request, _ api.None) (api.Offer, error) {
	o, err := p.app().OfferEntry(r.Context(), r.PathValue("id"))
	if err != nil {
		return api.Offer{}, err
	}
	return toOffer(o), nil
}

func (p *Panel) addServer(r *request, in api.NewServer) (api.ID, error) {
	if in.Key == "" || len(in.Entries) == 0 || strings.TrimSpace(in.Name) == "" {
		return api.ID{}, refuse(http.StatusBadRequest, "request-wrong", "detail", "key, entries, name")
	}
	ctx, cancel := longWork(r.Context())
	defer cancel()
	id, err := p.app().AddServer(ctx, newServer(in))
	if err == nil {
		p.note("server-added", "name", in.Name, "address", in.Address)
	}
	return api.ID{ID: id}, err
}

func (p *Panel) editServer(r *request, in api.ServerEdit) (api.None, error) {
	id := r.PathValue("id")
	name := p.serverName(id)
	err := p.app().EditServer(id, app.ServerEdit{Name: in.Name, Address: in.Address, SSH: in.SSH, HostKey: in.Key, Fine: in.Fine})
	if err == nil {
		p.note(map[bool]string{true: "server-key", false: "server-changed"}[in.Key != nil], "name", name)
	}
	return api.None{}, err
}

func (p *Panel) serverName(id string) string {
	if f, _, err := p.app().Read(); err == nil {
		if n := f.Node(id); n != nil {
			return n.Title()
		}
	}
	return id
}

func (p *Panel) profileName(id string) string {
	if f, _, err := p.app().Read(); err == nil {
		if x := f.Profile(id); x != nil {
			return x.Title()
		}
	}
	return id
}

func (p *Panel) look(r *request, _ api.None) (api.Look, error) {
	id := r.PathValue("id")
	if f, _, err := p.app().Read(); err != nil {
		return api.Look{}, err
	} else if f.Node(id) == nil {
		return api.Look{}, refuse(http.StatusNotFound, "not-found")
	}
	p.mu.Lock()
	asked := time.Now()
	one := p.busy[id]
	if one == nil {
		one = &sync.Mutex{}
		p.busy[id] = one
	}
	j, last := p.jobs[id], p.looks[id]
	p.mu.Unlock()
	if j != nil && (j.State == "running" || j.State == "queued") {
		if last == nil {
			last = &api.Look{State: "empty"}
		}
		return *last, nil // the work on it ends with a look anyway
	}
	one.Lock()
	defer one.Unlock()
	p.mu.Lock()
	last, began := p.looks[id], p.began[id]
	p.mu.Unlock()
	if last != nil && began.After(asked) { // somebody else has looked while this call was waiting
		return *last, nil
	}
	return p.lookNow(r.Context(), id)
}

func (p *Panel) lookNow(ctx context.Context, id string) (api.Look, error) {
	began := time.Now()
	seen, err := p.app().Look(ctx, id)
	if ctx.Err() != nil {
		return api.Look{}, ctx.Err()
	}
	out := api.Look{At: p.Now().Unix()}
	if err != nil {
		out.State, out.Problems = "unreachable", problems(err)
	} else {
		s := seen.State
		out.OS, out.Arch, out.Tested, out.BBR = s.OS, s.Arch, s.Tested(), s.Congestion == "bbr"
		out.State = "empty"
		p.took(s.Asked)
		if s.List != nil {
			out.State, out.Xray = "works", s.List.Xray
			for _, u := range s.Units {
				if !u.Active {
					out.State = "stopped"
				}
			}
		}
		out.Plan, out.Problems, out.Advice = toPlan(seen.Plan), problems(seen.Trouble), toProblems(seen.Advice)
	}
	p.mu.Lock()
	p.looks[id], p.began[id] = &out, began
	j := p.jobs[id]
	isOver := j != nil && j.State == "failed" && j.Kind == "apply" && out.State == "works" && len(out.Problems) == 0 && out.Plan != nil && len(out.Plan.Changes) == 0
	if isOver { // everything is applied, so nobody has to know that it did not work once
		delete(p.jobs, id)
	}
	p.mu.Unlock()
	if isOver {
		return out, p.store.DeleteJob(id)
	}
	return out, nil
}

// lookAround renews what is known about the other servers: a change on one may have reached them too.
func (p *Panel) lookAround(ctx context.Context, except string) {
	f, _, err := p.app().Read()
	if err != nil {
		return
	}
	for _, n := range f.Nodes {
		p.mu.Lock()
		j := p.jobs[n.ID]
		isKnown := p.looks[n.ID] != nil && (j == nil || j.State != "running")
		p.mu.Unlock()
		if n.ID == except || !isKnown {
			continue
		}
		if _, err := p.lookNow(ctx, n.ID); err != nil {
			p.Log.Println("look:", err)
		}
	}
}

func toPlan(x *node.Plan) *api.Plan {
	if x == nil {
		return nil
	}
	out := &api.Plan{ID: x.ID, Restarts: len(x.Restart) > 0, Cut: x.Cut, First: x.First}
	for _, c := range x.Changes {
		out.Changes = append(out.Changes, api.Change{Action: string(c.Action), Kind: c.Kind, Name: c.Name, Port: c.Port, Details: toProblems(c.Details)})
	}
	return out
}

func (p *Panel) apply(r *request, in api.Apply) (api.None, error) {
	id := r.PathValue("id")
	return api.None{}, p.start(id, "apply", func(ctx context.Context, a *app.App) error {
		return a.ApplyPlan(ctx, id, in.Plan)
	})
}

func (p *Panel) removeServer(r *request, in api.RemoveServer) (api.None, error) {
	if err := p.again(r, in.Code); err != nil {
		return api.None{}, err
	}
	id := r.PathValue("id")
	return api.None{}, p.start(id, "remove", func(ctx context.Context, a *app.App) error {
		return a.RemoveServer(ctx, id, in.Gone)
	})
}

// start begins long work on a server. It does not need the page that has asked for it.
func (p *Panel) start(id, kind string, work func(ctx context.Context, a *app.App) error) error {
	f, _, err := p.app().Read()
	if err != nil {
		return err
	}
	n := f.Node(id)
	if n == nil {
		return refuse(http.StatusNotFound, "not-found")
	}
	name := n.Title()
	j := &api.Job{Kind: kind, State: "running", Started: p.Now().Unix()}
	p.mu.Lock()
	if old := p.jobs[id]; old != nil && (old.State == "running" || old.State == "queued") {
		p.mu.Unlock()
		return refuse(http.StatusConflict, "node-busy", "node", name)
	}
	p.jobs[id] = j
	p.mu.Unlock()
	p.work.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		if p.do(ctx, id, name, j, work) == nil {
			p.lookAround(ctx, id)
		}
	})
	return nil
}

// do carries a job out and writes down how it went.
func (p *Panel) do(ctx context.Context, id, name string, j *api.Job, work func(ctx context.Context, a *app.App) error) error {
	if err := p.keepJob(id, *j); err != nil {
		p.Log.Println("job:", err)
	}
	a := p.app()
	a.Step = func(code string, values map[string]string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		j.Steps = stepped(j.Steps, p.Now().UnixMilli(), code, values)
	}
	failed := work(ctx, a)
	p.mu.Lock()
	j.Steps = ended(j.Steps, p.Now().UnixMilli(), failed != nil)
	p.mu.Unlock()
	gone := j.Kind == "remove" && failed == nil
	if !gone {
		if failed == nil {
			a.Step("look", nil)
		}
		if _, err := p.lookNow(ctx, id); err != nil {
			p.Log.Println("look:", err)
		}
	}
	p.mu.Lock()
	j.State, j.Problems, j.Ended = "done", problems(failed), p.Now().Unix()
	j.Steps = ended(j.Steps, p.Now().UnixMilli(), false)
	if failed != nil {
		j.State = "failed"
	}
	done := *j // nobody changes it any more
	if gone {
		delete(p.jobs, id)
		delete(p.looks, id)
		delete(p.began, id)
	}
	p.mu.Unlock()
	var err error
	switch {
	case gone:
		err = p.store.DeleteJob(id)
		p.note("server-removed", "name", name)
	case failed != nil:
		p.event("server-failed", "name", name)
		err = p.keepJob(id, done)
	default:
		p.note("server-applied", "name", name)
		err = p.keepJob(id, done)
	}
	if err != nil {
		p.Log.Println("job:", err)
	}
	return failed
}

// stepped adds a step. The one before is over then.
func stepped(steps []api.JobStep, now int64, code string, values map[string]string) []api.JobStep {
	if n := len(steps); n > 0 {
		last := &steps[n-1]
		switch code {
		case last.Code:
			if code == "upload" { // some more has been sent
				last.Values = values
				return steps
			}
		case "lists-wait": // that was tried just now
			last.Code, last.IsTrouble, last.Ended = code, true, now
			return steps
		case "back":
			last.IsTrouble = true
		}
		if last.Ended == 0 {
			last.Ended = now
		}
	}
	return append(steps, api.JobStep{Code: code, Values: values, Started: now})
}

// ended closes the last step. When the job has failed and nothing was taken back, it is the one that did not work.
func ended(steps []api.JobStep, now int64, isFailed bool) []api.JobStep {
	if n := len(steps); n > 0 && steps[n-1].Ended == 0 {
		steps[n-1].Ended = now
		steps[n-1].IsTrouble = isFailed && steps[n-1].Code != "back"
	}
	return steps
}

func stepsOption(server string) string { return "steps:" + server }

func (p *Panel) keepJob(id string, j api.Job) error {
	if err := p.store.SetOption(stepsOption(id), filled(j.Steps)); err != nil {
		return err
	}
	text, err := json.Marshal(filled(j.Problems))
	if err != nil {
		return err
	}
	return p.store.SetJob(store.Job{Server: id, Kind: j.Kind, State: j.State, Problems: text, Started: time.Unix(j.Started, 0), Ended: time.Unix(j.Ended, 0)})
}

// recallJobs reads the jobs of the last run. One that was not over then has failed: nobody knows how it went on.
func (p *Panel) recallJobs() error {
	list, err := p.store.Jobs()
	if err != nil {
		return err
	}
	for _, old := range list {
		j := &api.Job{Kind: old.Kind, State: old.State, Started: old.Started.Unix(), Ended: old.Ended.Unix()}
		if err := json.Unmarshal(old.Problems, &j.Problems); err != nil {
			return err
		}
		if err := p.store.Option(stepsOption(old.Server), &j.Steps); err != nil {
			return err
		}
		if j.State == "running" {
			j.State, j.Ended, j.Problems = "failed", p.Now().Unix(), []api.Problem{{Code: "panel-restarted"}}
			if err := p.keepJob(old.Server, *j); err != nil {
				return err
			}
		}
		p.jobs[old.Server] = j
	}
	return nil
}

func (p *Panel) improve(r *request, in api.Improve) (api.None, error) {
	ctx, cancel := longWork(r.Context())
	defer cancel()
	id := r.PathValue("id")
	if err := p.app().Improve(ctx, id, in.Advice); err != nil {
		return api.None{}, err
	}
	switch in.Advice {
	case "advice-bbr":
		p.note("server-bbr", "name", p.serverName(id))
	case "advice-firewall":
		p.note("server-ports", "name", p.serverName(id))
	}
	_, err := p.lookNow(ctx, id)
	return api.None{}, err
}

func (p *Panel) addEntry(r *request, in api.NewEntry) (api.None, error) {
	ctx, cancel := longWork(r.Context())
	defer cancel()
	id := r.PathValue("id")
	err := p.app().AddEntry(ctx, app.NewEntry{Server: id, Protocol: in.Protocol, Port: in.Port, Fields: in.Fields})
	if err == nil {
		p.note("entry-added", "name", p.serverName(id), "protocol", in.Protocol)
	}
	return api.None{}, err
}

func (p *Panel) editEntry(r *request, in api.EntryEdit) (api.None, error) {
	ctx, cancel := longWork(r.Context())
	defer cancel()
	id := r.PathValue("id")
	x := app.EntryEdit{Fine: in.Fine, Links: in.Links}
	if in.Port != nil {
		x.Port = *in.Port
	}
	if in.Fields != nil {
		x.Fields = *in.Fields
	}
	err := p.app().EditEntry(ctx, id, r.PathValue("entry"), x)
	if err == nil {
		p.note("entry-changed", "name", p.serverName(id), "protocol", p.protocolOf(id, r.PathValue("entry")))
	}
	return api.None{}, err
}

func (p *Panel) protocolOf(server, entry string) string {
	if f, _, err := p.app().Read(); err == nil && f.Node(server) != nil {
		for _, e := range f.Node(server).Entries {
			if e.ID == entry {
				return e.Protocol
			}
		}
	}
	return entry
}

func (p *Panel) removeEntry(r *request, _ api.None) (api.None, error) {
	id, entry := r.PathValue("id"), r.PathValue("entry")
	f, _, err := p.app().Read()
	if err != nil {
		return api.None{}, err
	}
	n := f.Node(id)
	if n == nil {
		return api.None{}, refuse(http.StatusNotFound, "not-found")
	}
	i := slices.IndexFunc(n.Entries, func(e *fleet.Entry) bool { return e.ID == entry })
	if i < 0 {
		return api.None{}, refuse(http.StatusNotFound, "not-found")
	}
	if err := p.app().RemoveEntry(id, entry); err != nil {
		return api.None{}, err
	}
	p.note("entry-removed", "name", n.Title(), "protocol", n.Entries[i].Protocol, "port", strconv.Itoa(n.Entries[i].Port))
	return api.None{}, nil
}
