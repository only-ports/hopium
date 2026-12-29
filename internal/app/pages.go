package app

import (
	"context"
	"net"
	"slices"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/problem"
)

// domainOf returns the domain of a server, or nothing.
func domainOf(n *fleet.Node) string {
	for _, e := range n.Active() {
		if d := e.Fields["domain"].Text; d != "" {
			return d
		}
	}
	return ""
}

// Pages returns the addresses where profiles lie for ordinary apps, by their ids. A server has them only after it has
// got its domain.
func (a *App) Pages() (map[string]string, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	knowing := 0
	for _, n := range f.Nodes {
		in, err := a.applied(n.ID)
		if err != nil {
			return nil, err
		}
		if in == nil || in.Node(n.ID) == nil || !slices.ContainsFunc(in.Node(n.ID).Active(), func(e *fleet.Entry) bool { return a.mods[e.Protocol].Runs == module.Gate }) {
			continue
		}
		if knowing++; knowing > listNodes {
			break
		}
		domain := domainOf(in.Node(n.ID))
		if domain == "" {
			continue
		}
		for _, u := range in.Uses(in.Node(n.ID)) {
			if out[u.Profile.ID] == "" {
				out[u.Profile.ID] = "https://" + domain + "/" + a.seed.Page(u.Profile.ID, u.Profile.Revision)
			}
		}
	}
	return out, nil
}

// checkDomain makes sure that a name leads to a server: otherwise it gets no certificate.
func (a *App) checkDomain(ctx context.Context, domain, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	found, err := a.Lookup(ctx, domain)
	if err != nil || len(found) == 0 {
		return problem.New("domain-unknown", "domain", domain, "address", address)
	}
	wanted := []string{address}
	if net.ParseIP(address) == nil {
		if wanted, err = a.Lookup(ctx, address); err != nil {
			return problem.New("domain-unknown", "domain", address, "address", address)
		}
	}
	for _, ip := range found { // the authority may take any of them
		if !slices.Contains(wanted, ip) {
			return problem.New("domain-elsewhere", "domain", domain, "found", ip, "address", address)
		}
	}
	return nil
}

// CheckLink is what the panel comes in with to see whether an entry works.
type CheckLink struct{ Entry, Protocol, Text string }

// CheckLinks returns one for every entry that a server has now.
func (a *App) CheckLinks(id string) ([]CheckLink, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	in, err := a.applied(id)
	if err != nil || in == nil || in.Node(id) == nil {
		return nil, err
	}
	n := in.Node(id)
	var out []CheckLink
	for _, plain := range n.Active() {
		e, err := a.mods.Bind(a.seed, n, plain)
		if err != nil {
			return nil, err
		}
		text, err := e.CheckLink()
		if err != nil {
			return nil, err
		}
		out = append(out, CheckLink{e.ID, e.Protocol, text})
	}
	return out, nil
}

// FineTexts returns the fine settings as they are written: by the id of a server, and by server/entry.
func (a *App) FineTexts(f *fleet.Fleet) (map[string]string, error) {
	e, err := fleet.Edit(a.path())
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range f.Nodes {
		out[n.ID] = e.FineText("nodes", n.ID, "xray")
		for _, x := range n.Entries {
			out[n.ID+"/"+x.ID] = e.FineText("nodes", n.ID, "entries", x.ID, "xray")
		}
	}
	return out, nil
}
