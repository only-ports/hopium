package panel

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
)

const takenOption = "taken"

// took remembers which apps have asked a server for the settings of a profile. An app may ask another server the next time,
// and the last answer counts.
func (p *Panel) took(now map[string]map[string]gateconfig.Taken) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := map[string]map[string]gateconfig.Taken{}
	for id, phones := range p.taken {
		next[id] = maps.Clone(phones)
	}
	isNews := false
	for id, phones := range now {
		if next[id] == nil {
			next[id] = map[string]gateconfig.Taken{}
		}
		for phone, x := range phones {
			if x.At > next[id][phone].At {
				next[id][phone], isNews = x, true
			}
		}
	}
	if !isNews {
		return
	}
	if f, _, err := p.app().Read(); err == nil {
		maps.DeleteFunc(next, func(id string, _ map[string]gateconfig.Taken) bool { return f.Profile(id) == nil })
	}
	p.taken = next
	if err := p.store.SetOption(takenOption, next); err != nil {
		p.Log.Println("taken:", err)
	}
}

// marksNow is asked for with every state, so it is made anew only when some file has changed.
func (p *Panel) marksNow(a *app.App) map[string]string {
	key := a.Stamp()
	p.mu.Lock()
	if p.marks.key == key {
		defer p.mu.Unlock()
		return p.marks.now
	}
	p.mu.Unlock()
	now, err := a.Marks()
	if err != nil {
		p.Log.Println("lists:", err)
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.marks.key, p.marks.now = key, now
	return now
}

// takenBy is called with the lock.
func (p *Panel) takenBy(x *fleet.Profile, marks map[string]string) []api.Taken {
	out := []api.Taken{}
	mark, isTold := marks[x.ID]
	if !isTold {
		return out // no server tells apps about it now
	}
	for phone, last := range p.taken[x.ID] {
		n, _ := strconv.Atoi(phone)
		out = append(out, api.Taken{Phone: n, Page: phone == gateconfig.ByPage, At: last.At, Fresh: last.Mark == mark})
	}
	slices.SortFunc(out, func(a, b api.Taken) int { return cmp.Or(cmp.Compare(a.Phone, b.Phone), cmp.Compare(b.At, a.At)) })
	return out
}
