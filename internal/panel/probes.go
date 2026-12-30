package panel

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/probe"
)

// probeEvery is how often the panel comes in through every entry.
const probeEvery = 10 * time.Minute

// Prober looks at entries from the place of the panel.
type Prober interface {
	Online(ctx context.Context) bool
	Look(ctx context.Context, text string) probe.Result
}

// probe comes in through all entries of a server and returns the names of those that do not work now.
func (p *Panel) probe(ctx context.Context, n *fleet.Node) {
	links, err := p.app().CheckLinks(n.ID)
	if err != nil {
		p.Log.Println("check:", err)
		return
	}
	var wait sync.WaitGroup
	for _, l := range links {
		wait.Go(func() {
			r := p.Prober.Look(ctx, l.Text)
			if r.State == probe.Silent || r.State == probe.Freezes { // once more, a single failure happens to everybody
				r = p.Prober.Look(ctx, l.Text)
			}
			if ctx.Err() != nil {
				return
			}
			key := n.ID + "/" + l.Entry
			p.mu.Lock()
			p.probes[key] = api.Check{At: p.Now().Unix(), State: r.State, Milliseconds: r.Took.Milliseconds(), NoHTTP3: r.NoHTTP3}
			p.mu.Unlock()
			if r.State == probe.Unknown || r.State == probe.Old {
				return
			}
			isBad := r.State != probe.Works
			if isNews, err := p.store.SetHealth(key, isBad, p.Now()); err != nil {
				p.Log.Println("check:", err)
			} else if isNews {
				p.event(map[bool]string{true: "entry-blocked", false: "entry-back"}[isBad], "name", n.Title(), "protocol", l.Protocol)
			}
		})
	}
	wait.Wait()
}

// probeAll looks at servers that answer over SSH: for the others there is a message already.
func (p *Panel) probeAll(ctx context.Context) {
	if p.Prober == nil || p.Now().Sub(p.probed) < probeEvery-time.Minute {
		return
	}
	p.probed = p.Now()
	f, _, err := p.app().Read()
	if err != nil || !p.Prober.Online(ctx) {
		return
	}
	for _, n := range f.Nodes {
		p.mu.Lock()
		look := p.looks[n.ID]
		p.mu.Unlock()
		if !n.Off && look != nil && look.State == "works" {
			p.probe(ctx, n)
		}
	}
}

// check looks at the entries of one server now.
func (p *Panel) check(r *request, _ api.None) (api.None, error) {
	f, _, err := p.app().Read()
	if err != nil {
		return api.None{}, err
	}
	n := f.Node(r.PathValue("id"))
	if n == nil {
		return api.None{}, refuse(http.StatusNotFound, "not-found")
	}
	if p.Prober == nil {
		return api.None{}, nil
	}
	ctx, cancel := longWork(r.Context())
	defer cancel()
	if !p.Prober.Online(ctx) {
		return api.None{}, refuse(http.StatusUnprocessableEntity, "panel-offline")
	}
	p.probe(ctx, n)
	return api.None{}, nil
}
