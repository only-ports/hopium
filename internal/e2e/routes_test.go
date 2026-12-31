package e2e

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/remote"
)

// from returns the address that this machine sees somebody come from. The site is only a name in the request.
func (w *world) from(d dialer, name string) string {
	c := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DialContext: d, DisableKeepAlives: true}}
	r, _ := http.NewRequestWithContext(w.Context(), "GET", "http://"+w.here+"/ip", nil)
	r.Host = name
	resp, err := c.Do(r)
	if err != nil {
		return "nobody"
	}
	defer resp.Body.Close()
	b := make([]byte, 100)
	n, _ := resp.Body.Read(b)
	host, _, _ := net.SplitHostPort(string(b[:n]))
	return host
}

func (w *world) leaves(d dialer, name, want, why string) {
	w.Helper()
	if got := w.from(d, name); got != want {
		w.Errorf("%s: %s leaves at %s, not at %s", why, name, got, want)
	}
}

// soon waits for the check of spare servers.
func (w *world) soon(d dialer, name, want, why string) {
	w.Helper()
	start := time.Now()
	for time.Since(start) < 50*time.Second {
		if w.from(d, name) == want {
			w.Logf("%s: after %s", why, time.Since(start).Round(time.Second))
			return
		}
		time.Sleep(time.Second)
	}
	w.leaves(d, name, want, why)
}

// socks starts a proxy at this machine, so what goes through it comes from here.
func (w *world) socks(user, password string) string {
	config, _ := json.Marshal(map[string]any{
		"inbounds": []any{map[string]any{"listen": "0.0.0.0", "port": 1080, "protocol": "socks",
			"settings": map[string]any{"auth": "password", "accounts": []any{map[string]any{"user": user, "pass": password}}}}},
		"outbounds": []any{map[string]any{"protocol": "freedom"}},
	})
	path := filepath.Join(w.TempDir(), "socks.json")
	w.ok(os.WriteFile(path, config, 0o600))
	cmd := exec.Command(w.xray, "run", "-config", path)
	w.ok(cmd.Start())
	w.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return net.JoinHostPort(w.here, "1080")
}

func TestRoutes(t *testing.T) {
	w := setup(t)
	w.serve()
	a, ctx := w.app, t.Context()
	where := nodes()
	first, second, third := where[0], where[1], where[2]
	ids := map[string]string{}
	entries := []app.NewEntry{{Protocol: "vless-xhttp", Fields: map[string]string{"site": site}}}
	for i, name := range []string{"Warsaw", "Paris", "Oslo"} {
		if i == 2 {
			entries = []app.NewEntry{{Protocol: "vless", Fields: map[string]string{"site": site}}}
		}
		id, err := a.AddServer(ctx, app.NewServer{Name: name, Address: where[i], Entries: entries})
		w.ok(err)
		ids[name] = id
	}
	on := func(i int, command string) {
		t.Helper()
		key, err := remote.ReadKey(filepath.Join(a.Dir, "secrets", "ssh_key"))
		w.ok(err)
		f, _, err := a.Read()
		w.ok(err)
		m, err := remote.Connect(ctx, "node", f.Nodes[i].SSH, key, f.Nodes[i].HostKey)
		w.ok(err)
		defer m.Close()
		_, err = m.Run(ctx, command, nil, nil)
		w.ok(err)
	}
	str := func(s string) *string { return &s }

	video, err := a.AddFilter(ctx, app.FilterEdit{Name: str("Video"), Lines: &[]string{"video.example.com"}})
	w.ok(err)
	bad, err := a.AddFilter(ctx, app.FilterEdit{Name: str("Bad"), Lines: &[]string{"https://www.bad.example.com/page"}})
	w.ok(err)
	work, err := a.AddFilter(ctx, app.FilterEdit{Name: str("Work"), Lines: &[]string{"work.example.com", "geosite:category-ads-all"}})
	w.ok(err)
	exit, err := a.PutExit("Oslo", "", app.ExitEdit{Name: "Office", Type: fleet.ExitSOCKS, Address: w.socks("me", "secret word"), Login: &node.Login{User: "me", Password: "secret word"}})
	w.ok(err)
	usual, err := a.AddRuleSet("Usual", []*fleet.Rule{{Filter: bad, Target: fleet.Target{Block: true}}, {Filter: video, Target: fleet.Target{Leave: fleet.First}}})
	w.ok(err)
	far, err := a.AddRoute(app.RouteEdit{Name: str("Far"), Places: [][]string{{ids["Warsaw"]}, {ids["Paris"], ids["Oslo"]}},
		Rules: &[]*fleet.Rule{{Set: usual}, {Filter: work, Target: fleet.Target{Exit: exit}}}}, "Everyone")
	w.ok(err)
	w.give(app.NewProfile{Name: "Anna"})
	w.ok(a.Apply(ctx, ""))
	w.said()

	f, _, err := a.Read()
	w.ok(err)
	w.ok(a.EditProfile(ctx, f.Profiles[0].ID, app.ProfileEdit{Name: str("Anne")})) // people change without a restart
	w.said()
	ways, err := a.Ways(f.Profiles[0].ID)
	w.ok(err)
	link := ""
	for _, x := range ways {
		if x.Title == "Far" {
			link, err = x.Text(0)
			w.ok(err)
		}
	}
	d := w.open(link)
	w.leaves(d, "any.example.com", second, "the last place")
	w.leaves(d, "video.example.com", first, "a rule of a set")
	w.leaves(d, "bad.example.com", "nobody", "a blocked site")
	w.leaves(d, "work.example.com", w.here, "a proxy at the last server")
	for site, want := range map[string]string{"some.video.example.com": video, "work.example.com": work, "any.example.com": ""} {
		if found, err := a.Where(ctx, far, site); err != nil || found.Filter != want {
			t.Error(site, found, err)
		}
	}

	on(1, "systemctl stop hopium-node-xray")
	w.soon(d, "any.example.com", third, "the spare one takes over")
	w.leaves(d, "video.example.com", first, "a rule while a server is down")
	on(2, "systemctl stop hopium-node-xray")
	time.Sleep(25 * time.Second)
	w.leaves(d, "any.example.com", "nobody", "both are down")
	on(1, "systemctl start hopium-node-xray")
	on(2, "systemctl start hopium-node-xray")
	w.soon(d, "any.example.com", second, "the first one is back")

	// The same through Placebo: Warsaw and Paris get an entry of it, and Paris takes Warsaw in there.
	for _, name := range []string{"Warsaw", "Paris"} {
		w.ok(a.AddEntry(ctx, app.NewEntry{Server: name, Protocol: "placebo"}))
	}
	f, _, err = a.Read()
	w.ok(err)
	yes, no := true, false
	placebo := f.Node(ids["Paris"]).Entries[1].ID
	w.ok(a.EditEntry(ctx, "Paris", placebo, app.EntryEdit{Links: &yes}))
	w.ok(a.Apply(ctx, "Paris"))
	w.ok(a.Apply(ctx, "Warsaw"))
	w.soon(d, "any.example.com", second, "a link of Placebo")
	w.leaves(d, "work.example.com", w.here, "an exit next to a link of Placebo")
	ways, err = a.Ways(f.Profiles[0].ID)
	w.ok(err)
	for _, x := range ways {
		if strings.HasPrefix(x.Title, "Far Placebo") {
			text, err := x.Text(0)
			w.ok(err)
			c, err := w.open(text)(ctx, "udp", net.JoinHostPort(w.here, "5353"))
			w.ok(err)
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			_, _ = c.Write([]byte("over two servers"))
			b := make([]byte, 100)
			if n, err := c.Read(b); string(b[:n]) != "over two servers" {
				t.Errorf("UDP over a link of Placebo: %q %v", b[:n], err)
			}
			c.Close()
		}
	}
	w.ok(a.EditEntry(ctx, "Paris", placebo, app.EntryEdit{Links: &no}))

	// Three at a place, two of them are nowhere.
	path := filepath.Join(a.Dir, "hopium.yaml")
	text, err := os.ReadFile(path)
	w.ok(err)
	entry := "{address: 203.0.113.25%d, entries: {in: {protocol: vless, port: 443, site: " + site + "}}}"
	w.ok(os.WriteFile(path, []byte(strings.Replace(string(text), "nodes:\n", "nodes:\n  lost: "+fmt.Sprintf(entry, 0)+"\n  gone: "+fmt.Sprintf(entry, 1)+"\n", 1)), 0o644))
	w.ok(a.EditRoute(far, app.RouteEdit{Places: [][]string{{ids["Warsaw"]}, {"lost", "gone", ids["Oslo"]}}}))
	w.ok(a.Apply(ctx, "Oslo"))
	w.ok(a.Apply(ctx, "Warsaw"))
	w.soon(d, "any.example.com", third, "the third one of a place")

	// A server goes away for good.
	w.ok(a.EditRoute(far, app.RouteEdit{Places: [][]string{{ids["Warsaw"]}, {ids["Paris"], ids["Oslo"]}}}))
	w.ok(a.RemoveServer(ctx, "Oslo", false))
	f, _, err = a.Read()
	w.ok(err)
	r := f.Route(far)
	if r.Off || len(r.Places[1]) != 1 || !r.Rules[1].Target.Block {
		t.Errorf("%+v", r)
	}
	w.ok(a.Apply(ctx, "Warsaw"))
	w.leaves(d, "any.example.com", second, "without the spare one")
	w.leaves(d, "work.example.com", "nobody", "without the exit")
	if text := w.said(); !strings.Contains(text, "Warsaw > Paris") {
		t.Error("the plan does not tell the new way")
	}
}
