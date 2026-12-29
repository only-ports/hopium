package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/problem"
)

const (
	listsDir   = "lists"      // what came from the network, by the ids of filters
	loginsName = "exits.json" // logins of exits, among the secrets
)

// list returns the long list of a filter.
func (a *App) list(x *fleet.Filter) ([]byte, error) {
	path := x.File
	if x.URL != "" {
		path = filepath.Join(listsDir, x.ID+".txt")
	}
	info, err := os.Stat(filepath.Join(a.Dir, path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, problem.New("list-missing", "filter", x.Title(), "path", path)
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > fleet.MaxList {
		return nil, problem.New("list-long", "filter", x.Title(), "limit", fleet.MaxList>>20)
	}
	return os.ReadFile(filepath.Join(a.Dir, path))
}

func (a *App) logins() (map[string]node.Login, error) {
	out := map[string]node.Login{}
	data, err := keys.ReadSecret(a.secret(loginsName))
	if problem.Code(err) == "secret-missing" {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &out) != nil {
		return nil, problem.New("secret-damaged", "path", a.secret(loginsName))
	}
	return out, nil
}

// HasLogin tells whether an exit has a login.
func (a *App) HasLogin(exit string) bool {
	all, err := a.logins()
	return err == nil && all[exit].User != ""
}

// setLogin keeps the login of an exit, or forgets it when there is no user.
func (a *App) setLogin(exit string, x node.Login) error {
	all, err := a.logins()
	if err != nil {
		return err
	}
	delete(all, exit)
	if x.User != "" {
		all[exit] = x
	}
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return fleet.WriteFile(a.secret(loginsName), append(data, '\n'), 0o600)
}

// fetch gets the list of a filter from the network and tells whether it is a new one.
func (a *App) fetch(ctx context.Context, id, url string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, problem.New("list-silent", "url", url, "detail", err)
	}
	resp, err := a.Web.Do(r)
	if err != nil {
		return false, problem.New("list-silent", "url", url, "detail", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, problem.New("list-silent", "url", url, "detail", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, fleet.MaxList+1))
	if err != nil {
		return false, problem.New("list-silent", "url", url, "detail", err)
	}
	if len(data) > fleet.MaxList {
		return false, problem.New("list-long", "filter", url, "limit", fleet.MaxList>>20)
	}
	sites, addresses, strange := fleet.ParseList(data)
	if len(sites)+len(addresses) == 0 || strange > len(sites)+len(addresses) { // some page and not a list
		return false, problem.New("list-strange", "url", url)
	}
	path := filepath.Join(a.Dir, listsDir, id+".txt")
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, fleet.WriteFile(path, data, 0o644)
}

// FetchLists renews all lists from the network. A list that does not come stays as it was. It returns the names of
// filters that have changed, servers get them with the next Apply.
func (a *App) FetchLists(ctx context.Context) ([]string, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	var changed []string
	var failed []error
	for _, x := range f.Filters {
		if x.URL == "" {
			continue
		}
		if fresh, err := a.fetch(ctx, x.ID, x.URL); err != nil {
			failed = append(failed, err)
		} else if fresh {
			changed = append(changed, x.Title())
		}
	}
	return changed, errors.Join(failed...)
}

func resolve(ctx context.Context, site string) []netip.Addr {
	found, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", site)
	for i := range found {
		found[i] = found[i].Unmap()
	}
	return found
}

// Length returns how many lines the long list of a filter has.
func (a *App) Length(x *fleet.Filter) int {
	data, err := a.list(x)
	if err != nil {
		return 0
	}
	sites, addresses, _ := fleet.ParseList(data)
	return len(sites) + len(addresses)
}

// Through gives a client whose requests leave from a server.
func (a *App) Through(ctx context.Context, n *fleet.Node, use func(*http.Client) error) error {
	if err := a.load(); err != nil {
		return err
	}
	m, err := a.Connect(ctx, n)
	if err != nil {
		return err
	}
	defer m.Close()
	t := &http.Transport{DialContext: m.DialContext, DisableKeepAlives: true}
	return use(&http.Client{Transport: t, Timeout: 20 * time.Second})
}
