package panel

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
)

const (
	soonDays = 3  // before the end of access its owner should know
	mostPart = 80 // percent of a limit that are worth a message
)

// Watch looks after the servers until the context ends: whether they work, how much went through, whose access ends,
// and once a day the lists from the network and the backup.
func (p *Panel) Watch(ctx context.Context, every time.Duration) {
	day := ""
	for {
		p.whole.RLock()
		p.tend(ctx)
		p.probeAll(ctx)
		if today := p.Now().UTC().Format(time.DateOnly); today != day {
			day = today
			p.daily(ctx)
		}
		isMissing := len(p.missed) > 0
		p.whole.RUnlock()
		pause := every
		if isMissing { // somebody is silent, look again soon to be sure
			pause = min(every, time.Minute)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// tend is one round over all servers.
func (p *Panel) tend(ctx context.Context) {
	f, _, err := p.app().Read()
	if err != nil {
		return // the pages show what is wrong with the file
	}
	slots := make(chan bool, 4)
	var wait sync.WaitGroup
	for _, n := range f.Nodes {
		p.mu.Lock()
		j := p.jobs[n.ID]
		p.mu.Unlock()
		if n.Off || j != nil && (j.State == "running" || j.State == "queued") {
			continue
		}
		wait.Go(func() {
			slots <- true
			defer func() { <-slots }()
			p.see(ctx, n)
		})
	}
	wait.Wait()
	if ctx.Err() != nil {
		return
	}
	p.recount(ctx)
	p.ends(f)
}

// see looks at one server and takes its counters.
func (p *Panel) see(ctx context.Context, n *fleet.Node) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	look, err := p.lookNow(ctx, n.ID)
	if err != nil && ctx.Err() == nil {
		p.Log.Println("look:", err)
		return
	}
	isDown := err != nil || look.State == "unreachable" || look.State == "stopped"
	if look.State == "empty" {
		return
	}
	p.mu.Lock()
	if isDown {
		p.missed[n.ID]++
	} else {
		delete(p.missed, n.ID)
	}
	isSure := !isDown || p.missed[n.ID] > 1
	if p.missed[n.ID] > 1 {
		delete(p.missed, n.ID) // known by now, no hurry any more
	}
	p.mu.Unlock()
	if isSure {
		if isNews, err := p.store.SetHealth(n.ID, isDown, p.Now()); err != nil {
			p.Log.Println("health:", err)
		} else if isNews {
			p.event(map[bool]string{true: "server-down", false: "server-up"}[isDown], "name", n.Title())
		}
	}
	if isDown {
		return
	}
	counters, err := p.app().Measure(ctx, n.ID)
	if err == nil {
		err = p.store.AddTraffic(p.Now(), n.ID, counters)
	}
	if err != nil {
		p.Log.Println("traffic:", err)
		return
	}
	for name, bytes := range counters {
		if id, _, ok := strings.Cut(name, "|"); ok && bytes > 0 {
			if err := p.store.UsedProfile(id, p.Now()); err != nil {
				p.Log.Println("traffic:", err)
			}
		}
	}
}

// counted is how much of the limits is used. Without a limit it is the present month.
type counted struct {
	profiles, groups map[string]int64
	spent            map[string]bool
}

func (p *Panel) count(_ *app.App, f *fleet.Fleet) (counted, error) {
	out := counted{map[string]int64{}, map[string]int64{}, map[string]bool{}}
	now := p.Now().UTC()
	month, err := p.store.UsedSince(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return out, err
	}
	total, err := p.store.Totals()
	if err != nil {
		return out, err
	}
	used := func(limit fleet.Traffic, id string) int64 {
		if limit.Once {
			return total[id]
		}
		return month[id]
	}
	for _, x := range f.Profiles {
		out.profiles[x.ID] = used(x.Traffic, x.ID)
		if g := f.Group(x.Group); g != nil {
			out.groups[g.ID] += used(g.Traffic, x.ID)
		}
	}
	over := func(limit fleet.Traffic, n int64) bool { return limit.Bytes > 0 && n >= limit.Bytes }
	for _, x := range f.Profiles {
		g := f.Group(x.Group)
		if over(x.Traffic, out.profiles[x.ID]) || g != nil && over(g.Traffic, out.groups[g.ID]) {
			out.spent[x.ID] = true
		}
	}
	return out, nil
}

// recount closes the access of those who have used up their traffic and opens it again when there is some.
func (p *Panel) recount(ctx context.Context) {
	a := p.app()
	f, _, err := a.Read()
	if err != nil {
		return
	}
	c, err := p.count(a, f)
	if err != nil {
		p.Log.Println("traffic:", err)
		return
	}
	var ids []string
	for id := range c.spent {
		ids = append(ids, id)
	}
	p.mu.Lock()
	again := p.unsure
	p.unsure = nil
	p.mu.Unlock()
	isNew, err := a.SetSpent(ctx, ids, again)
	if isNew {
		p.refresh()
	}
	if err != nil {
		p.mu.Lock()
		p.unsure = append(ids, again...) // some server was silent, try it again the next time
		p.mu.Unlock()
		p.Log.Println("limits:", err)
	}
	month := p.Now().UTC().Format("2006-01")
	tell := func(id, name string, limit fleet.Traffic, used int64) {
		if limit.Bytes == 0 {
			return
		}
		mark := id + ":" + limit.String()
		size := strings.Join(strings.Fields(limit.String())[:2], " ")
		if !limit.Once {
			mark += ":" + month
		}
		if used >= limit.Bytes {
			p.once("spent:"+mark, "traffic-spent", "name", name, "limit", size)
		} else if used >= limit.Bytes/100*mostPart {
			p.once("most:"+mark, "traffic-most", "name", name, "limit", size)
		}
	}
	for _, x := range f.Profiles {
		tell(x.ID, x.Title(), x.Traffic, c.profiles[x.ID])
	}
	for _, g := range f.Groups {
		tell(g.ID, g.Title(), g.Traffic, c.groups[g.ID])
	}
}

// once is an event that is told one time.
func (p *Panel) once(what, code string, values ...string) {
	if isFirst, err := p.store.Tell(what, p.Now()); err != nil {
		p.Log.Println("told:", err)
	} else if isFirst {
		p.event(code, values...)
	}
}

// ends tells whose access ends in a few days and whose has ended.
func (p *Panel) ends(f *fleet.Fleet) {
	for _, x := range f.Profiles {
		end := node.End(f, x)
		if x.Off || end.IsZero() {
			continue
		}
		date := f.UntilOf(x).Format(time.DateOnly)
		switch left := end.Sub(p.Now()); {
		case left < -7*24*time.Hour: // an old one, the panel was off or is new
		case left <= 0:
			p.once("ended:"+x.ID+":"+date, "access-ended", "name", x.Title(), "date", date)
		case left <= soonDays*24*time.Hour:
			p.once("soon:"+x.ID+":"+date, "access-soon", "name", x.Title(), "date", date)
		}
	}
}

// daily is for what changes slowly.
func (p *Panel) daily(ctx context.Context) {
	changed, err := p.app().FetchLists(ctx)
	if err != nil {
		p.Log.Println("lists:", err)
	}
	if len(changed) > 0 {
		slices.Sort(changed)
		p.event("list-changed", "names", strings.Join(changed, ", "))
	}
	if list := p.backups(); len(list) == 0 || p.Now().Sub(time.Unix(list[0].At, 0)) > 20*time.Hour {
		if _, err := p.backup(); err != nil {
			p.Log.Println("backup:", err)
		}
	}
}
