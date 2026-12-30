package panel_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/panel"
	"github.com/only-ports/hopium/web"
)

func to[T any](x T) *T { return &x }

func (b *browser) state() api.State {
	b.t.Helper()
	return call[api.State](b, "GET /state", nil)
}

// settle applies everything that waits.
func (b *browser) settle() {
	b.t.Helper()
	call[api.None](b, "POST /apply", api.Mark{Mark: b.state().Mark})
	for range 500 {
		s := b.state()
		if !slices.ContainsFunc(s.Servers, func(x api.Server) bool {
			return x.Job != nil && (x.Job.State == "running" || x.Job.State == "queued")
		}) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatal("the work does not end")
}

// two makes a panel with two servers that work.
func two(t *testing.T, now time.Time) (b *browser, first, second string) {
	b = openAt(t, now)
	b.becomeOwner()
	var ids []string
	for _, address := range []string{"192.0.2.10", "192.0.2.20"} {
		id := b.addServer(address)
		call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{})
		if s := b.wait(id); s.Job.State != "done" {
			t.Fatalf("%+v", s.Job)
		}
		ids = append(ids, id)
	}
	return b, ids[0], ids[1]
}

func TestRoutes(t *testing.T) {
	b, first, second := two(t, time.Now())
	if s := b.state(); len(s.Waiting) != 0 || !s.CanUndo {
		t.Fatalf("%+v", s.Waiting)
	}
	group := b.state().Groups[0].ID
	list := call[api.ID](b, "POST /filters", api.FilterEdit{Name: to("Video"), Lines: &[]string{"https://www.example.net/x", "geosite:youtube", "198.51.100.0/24"}}).ID
	b.refused(http.StatusUnprocessableEntity, "filter-line", "POST /filters", api.FilterEdit{Name: to("Bad"), Lines: &[]string{"two words"}})
	exit := call[api.ID](b, "POST /servers/"+second+"/exits", api.ExitEdit{Name: "Office", Type: "socks", Address: "127.0.0.1:1080", Login: &api.Proxy{User: "me", Password: "a secret"}}).ID
	far := call[api.ID](b, "POST /routes", api.RouteEdit{Name: to("Far"), Places: &[][]string{{first}, {second}}, Groups: &[]string{group},
		Rules: &[]api.Rule{{Filter: list, Target: api.Target{Leave: "first"}}}, Rest: &api.Target{Exit: exit}}).ID
	b.refused(http.StatusUnprocessableEntity, "rule-place", "PATCH /routes/"+far, api.RouteEdit{Places: &[][]string{{first}}})

	s := b.state()
	if len(s.Waiting) != 2 || s.Waiting[0].Server != second || !s.Servers[1].Exits[0].HasLogin {
		t.Fatalf("the one that receives traffic goes first: %+v", s.Waiting)
	}
	if data, _ := os.ReadFile(filepath.Join(b.dir, "hopium.yaml")); strings.Contains(string(data), "a secret") {
		t.Error("a password is in the file")
	}
	b.refused(http.StatusConflict, "changes-old", "POST /apply", api.Mark{Mark: "old"})
	b.settle()
	if s := b.state(); len(s.Waiting) != 0 || s.Servers[0].Job.State != "done" {
		t.Fatalf("%+v", s.Waiting)
	}
	for site, want := range map[string]api.Found{
		"www.youtube.com": {Filter: list, Line: "geosite:youtube"}, "example.net": {Filter: list, Line: "example.net"},
		"198.51.100.7": {Filter: list, Line: "198.51.100.0/24"}, "example.org": {Exit: exit},
	} {
		got := call[api.Found](b, "GET /routes/"+far+"/where?site="+site, nil)
		if got.Filter != want.Filter || got.Line != want.Line || got.Exit != want.Exit || want.Exit != "" && got.Next[0][0] != second {
			t.Errorf("%s: %+v", site, got)
		}
	}

	// A profile works on both routes at once, and what people do is no change that waits.
	one := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Anna", Group: group})
	if s := b.state(); len(one.Problems) != 0 || len(s.Waiting) != 0 || len(s.Profiles[0].Routes) != 3 {
		t.Fatalf("%+v %+v", one, s.Waiting)
	}

	// All the way back, but the profile that has come meanwhile is known as removed.
	call[api.None](b, "DELETE /routes/"+far, nil)
	if s := b.state(); len(s.Waiting) != 2 || len(s.Routes) != 2 {
		t.Fatalf("%+v", s.Waiting)
	}
	call[api.None](b, "POST /versions/back", api.ID{})
	if s := b.state(); len(s.Waiting) != 0 || len(s.Routes) != 3 || len(s.Profiles) != 1 {
		t.Fatalf("%+v", s)
	}
	versions := call[[]api.Version](b, "GET /versions", nil)
	i := slices.IndexFunc(versions, func(v api.Version) bool {
		return slices.ContainsFunc(v.Changes, func(c api.Change) bool { return c.Kind == "route" && c.Action == "+" && c.Name == "Far" })
	})
	if i < 0 || i+1 >= len(versions) {
		t.Fatalf("%+v", versions)
	}
	call[api.None](b, "POST /versions/back", api.ID{ID: versions[len(versions)-2].ID})
	if s := b.state(); len(s.Waiting) == 0 || len(s.Profiles) != 0 || len(s.Filters) != 0 {
		t.Fatalf("%+v", s)
	}
	if data, _ := os.ReadFile(filepath.Join(b.dir, "hopium.yaml")); !strings.Contains(string(data), "removed:") {
		t.Error("the id of a profile can be given out again")
	}

	// A server that goes leaves no hole behind.
	call[api.None](b, "POST /versions/back", api.ID{})
	call[api.None](b, "POST /servers/"+second+"/remove", api.RemoveServer{Code: password})
	for range 500 {
		if s = b.state(); len(s.Servers) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	r := s.Routes[slices.IndexFunc(s.Routes, func(r api.Route) bool { return r.ID == far })]
	if !r.Off || !r.Rest.Block || len(r.Places) != 1 || len(s.Routes) != 2 {
		t.Errorf("%+v", s.Routes)
	}
}

func TestLimits(t *testing.T) {
	b, first, _ := two(t, time.Date(2027, 3, 5, 12, 0, 0, 0, time.UTC))
	group := b.state().Groups[0]
	small := call[api.ID](b, "POST /groups", api.GroupEdit{Name: to("Friends"), Routes: &group.Routes, Traffic: to("1 GB a month"), Until: to("2027-03-07")}).ID
	b.refused(http.StatusUnprocessableEntity, "traffic-wrong", "PATCH /groups/"+small, api.GroupEdit{Traffic: to("a lot")})
	anna := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Anna", Group: small}).ID
	boris := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Boris", Group: small, Traffic: "100 MB in all"}).ID
	profile := func(id string) api.Profile {
		s := b.state()
		return s.Profiles[slices.IndexFunc(s.Profiles, func(p api.Profile) bool { return p.ID == id })]
	}
	if p := profile(anna); p.Until != "2027-03-07" || p.OwnUntil || p.Spent {
		t.Errorf("%+v", p)
	}
	on := func(id string) bool { // the server lets the profile in
		data, err := os.ReadFile(filepath.Join(b.dir, "spent.json"))
		return err != nil || !strings.Contains(string(data), id)
	}
	count := func(name string, n int64) {
		t.Helper()
		if err := b.p.Count(first, map[string]int64{name: n}); err != nil {
			t.Fatal(err)
		}
		b.p.Tend(t.Context())
	}
	count(boris+"|x", 100e6)
	if !profile(boris).Spent || profile(anna).Spent || on(boris) || !on(anna) {
		t.Error("his own limit is over")
	}
	b.at(b.now.Add(time.Hour))
	count(anna+"|x", 950e6)
	if !profile(anna).Spent || on(anna) || b.state().Groups[1].Used < 1e9 {
		t.Error("the limit of the group is over:", profile(anna).Used)
	}
	if out := call[api.Access](b, "PATCH /groups/"+small, api.GroupEdit{Traffic: to("2 GB a month")}); len(out.Problems) != 0 || !on(anna) || on(boris) {
		t.Error("more traffic opens the group again, but not the one with a limit of his own:", out)
	}
	call[api.Access](b, "PATCH /profiles/"+anna, api.ProfileEdit{Traffic: to("500 MB a month")})
	if on(anna) {
		t.Error("a smaller limit works at once")
	}
	b.at(time.Date(2027, 4, 1, 0, 30, 0, 0, time.UTC))
	b.p.Tend(t.Context())
	if !on(anna) || on(boris) {
		t.Error("a new month")
	}
	rows := call[api.Traffic](b, "GET /traffic?days=30", nil).Rows
	if !slices.ContainsFunc(rows, func(r api.TrafficRow) bool { return r.Profile == anna && r.Route == "x" }) {
		t.Errorf("%+v", rows)
	}
	var told []string
	for _, e := range call[[]api.Event](b, "GET /journal", nil) {
		told = append(told, e.Code)
	}
	for _, want := range []string{"traffic-spent", "access-soon"} {
		if !slices.Contains(told, want) {
			t.Errorf("nobody has heard of %s: %v", want, told)
		}
	}

	// People move with their links.
	link := call[[]api.Link](b, "GET /profiles/"+anna+"/links", nil)[0].Text
	call[api.Access](b, "POST /groups/"+small+"/remove", api.RemoveGroup{To: group.ID})
	if p := profile(anna); p.Group != group.ID || call[[]api.Link](b, "GET /profiles/"+anna+"/links", nil)[0].Text != link {
		t.Errorf("%+v", p)
	}
	call[api.Access](b, "POST /groups/"+group.ID+"/remove", api.RemoveGroup{})
	if s := b.state(); len(s.Profiles) != 0 || len(s.Groups) != 0 {
		t.Errorf("%+v", s.Profiles)
	}
}

func TestBackup(t *testing.T) {
	b, _, _ := two(t, time.Now())
	group := b.state().Groups[0].ID
	id := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Anna", Group: group}).ID
	link := call[[]api.Link](b, "GET /profiles/"+id+"/links", nil)[0].Text
	b.refused(http.StatusUnprocessableEntity, "backup-no-password", "POST /settings/backup", nil)
	call[api.None](b, "POST /settings/backup-password", api.BackupPassword{Password: "for the backups", Code: password})
	for day := range 20 { // two weeks and more
		name := "hopium-" + b.now.AddDate(0, 0, -30+day).UTC().Format("20060102T150405Z") + ".tar.gz.age"
		if err := os.WriteFile(filepath.Join(b.dir, "backups", name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b.p.Daily(t.Context()) // there is one of today
	b.at(b.now.Add(24 * time.Hour))
	b.p.Daily(t.Context())
	list := call[api.Settings](b, "GET /settings", nil).Backups.List
	if len(list) != 14 || list[0].At-list[1].At != 86400 {
		t.Fatalf("%+v", list)
	}
	file := call[api.File](b, "POST /settings/take-backup", api.TakeBackup{Name: list[0].Name, Code: password})
	b.refused(http.StatusNotFound, "not-found", "POST /settings/take-backup", api.TakeBackup{Name: "../secrets/seed", Code: password})

	// Another machine.
	fresh := open(t)
	fresh.world = b.world
	fresh.at(b.now)
	in := api.Restore{Code: fresh.firstCode(), Password: "not that one", Data: file.Data}
	fresh.refused(http.StatusUnprocessableEntity, "backup-password", "POST /setup/restore", in)
	in.Password = "for the backups"
	damaged := in
	damaged.Data = file.Data[:len(file.Data)/2]
	fresh.refused(http.StatusUnprocessableEntity, "backup-damaged", "POST /setup/restore", damaged)
	call[api.None](fresh, "POST /setup/restore", in)
	call[api.Session](fresh, "POST /login", api.Login{Password: password})
	if got := call[[]api.Link](fresh, "GET /profiles/"+id+"/links", nil)[0].Text; got != link {
		t.Error("the link is another one")
	}
	if s := fresh.state(); len(s.Servers) != 2 || len(s.Waiting) != 0 || len(s.Problems) != 0 {
		t.Errorf("%+v", s)
	}
	fresh.refused(http.StatusConflict, "owner-exists", "POST /setup/restore", in)
}

func TestNotices(t *testing.T) {
	got := make(chan string, 20)
	secret := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/hook":
			m := hmac.New(sha256.New, []byte(secret))
			m.Write(body)
			if r.Header.Get("Hopium-Signature") != "sha256="+hex.EncodeToString(m.Sum(nil)) {
				t.Error("the signature is wrong")
			}
			got <- string(body)
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			_, _ = io.WriteString(w, `{"ok": true, "result": [{"message": {"chat": {"id": 7, "first_name": "Owner"}}}]}`)
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			v, _ := url.ParseQuery(string(body))
			got <- v.Get("chat_id") + " " + v.Get("text")
			_, _ = io.WriteString(w, `{"ok": true, "result": {}}`)
		}
	}))
	defer s.Close()
	defer panel.UseTelegram(s.URL)()
	next := func() string {
		select {
		case x := <-got:
			return x
		case <-time.After(5 * time.Second):
			t.Fatal("no message")
			return ""
		}
	}

	b := open(t)
	b.becomeOwner()
	b.refused(http.StatusUnprocessableEntity, "telegram-token", "POST /settings/telegram", api.Token{Token: "hello"})
	call[api.None](b, "POST /settings/telegram", api.Token{Token: "123456789:AAEabcdefghijklmnopqrstuvwxyz012345"})
	if x := next(); !strings.HasPrefix(x, "7 ") {
		t.Error(x)
	}
	secret = call[api.Secret](b, "POST /settings/webhook", api.Webhook{URL: s.URL + "/hook"}).Secret
	if x := call[api.Settings](b, "GET /settings", nil); x.Telegram != "Owner" || x.Webhook == "" || !slices.Contains(x.Notices, "servers") {
		t.Errorf("%+v", x)
	}

	// A server that has stopped answering: one look is not enough to be sure, and it is told once.
	id := b.addServer("192.0.2.10")
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{})
	b.wait(id)
	b.p.Tend(t.Context())
	call[api.None](b, "PATCH /servers/"+id, api.ServerEdit{SSH: to("root@192.0.2.99")})
	for range 4 {
		b.p.Tend(t.Context())
	}
	both := next() + next()
	if !strings.Contains(both, `"event":"server-down"`) || strings.Count(both, "server-down") != 2 {
		t.Error(both)
	}
	call[api.None](b, "PATCH /servers/"+id, api.ServerEdit{SSH: to("root@192.0.2.10")})
	b.p.Tend(t.Context())
	if both = next() + next(); strings.Count(both, "server-up") != 2 {
		t.Error(both)
	}
	b.p.Say = web.Say
	if said := b.p.InWords("ru", map[string]string{"name": "Anna", "protocol": "vless-xhttp", "limit": "50 GB"}); said["protocol"] != "VLESS XHTTP" || said["limit"] != web.Say("ru", "units.gb", map[string]string{"n": "50"}) || said["name"] != "Anna" {
		t.Error(said)
	}
	call[api.None](b, "POST /settings/notices", api.Notices{Notices: []string{}})
	if x := call[api.Settings](b, "GET /settings", nil); len(x.Notices) != 0 {
		t.Error(x.Notices)
	}
	if len(got) != 0 {
		t.Error("more messages than events:", <-got)
	}
}

func TestKeys(t *testing.T) {
	b, _, _ := two(t, time.Now())
	group := b.state().Groups[0]
	other := call[api.ID](b, "POST /groups", api.GroupEdit{Name: to("Friends"), Routes: &group.Routes}).ID
	anna := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Anna", Group: group.ID}).ID
	b.refused(http.StatusUnprocessableEntity, "password-wrong", "POST /keys", api.NewKey{Name: "Bot", Level: "all", Code: "000000"})
	make := func(level, group, until string) *browser {
		key := call[api.Secret](b, "POST /keys", api.NewKey{Name: level, Level: level, Group: group, Until: until, Code: password}).Secret
		program := &browser{t: t, dir: b.dir, p: b.p, now: b.now, host: b.host, bearer: key}
		return program
	}
	look, access, all, friends := make("look", "", ""), make("access", "", ""), make("all", "", b.now.UTC().Format(time.DateOnly)), make("access", other, "")

	call[api.State](look, "GET /state", nil)
	look.refused(http.StatusForbidden, "key-weak", "GET /profiles/"+anna+"/links", nil)
	look.refused(http.StatusForbidden, "key-weak", "POST /profiles", api.NewProfile{Name: "X", Group: group.ID})
	call[[]api.Link](access, "GET /profiles/"+anna+"/links", nil)
	access.refused(http.StatusForbidden, "key-weak", "POST /routes", api.RouteEdit{})
	call[api.ID](all, "POST /filters", api.FilterEdit{Name: to("Video"), Lines: &[]string{"example.org"}})
	for _, path := range []string{"GET /settings", "GET /keys", "GET /journal", "POST /settings/take-backup"} {
		all.refused(http.StatusForbidden, "key-weak", path, nil)
	}
	mine := call[api.Access](friends, "POST /profiles", api.NewProfile{Name: "Carl", Group: group.ID}).ID
	s := call[api.State](friends, "GET /state", nil)
	if len(s.Servers) != 0 || len(s.Profiles) != 1 || s.Profiles[0].ID != mine || len(s.Groups) != 1 || s.Allow != "" {
		t.Errorf("a key of one group sees %+v", s)
	}
	friends.refused(http.StatusNotFound, "not-found", "GET /profiles/"+anna+"/links", nil)
	friends.refused(http.StatusForbidden, "key-weak", "PATCH /profiles/"+mine, api.ProfileEdit{Group: &group.ID})
	call[api.Access](friends, "DELETE /profiles/"+mine, nil)

	b.at(b.now.Add(25 * time.Hour))
	all.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
	for _, k := range call[[]api.ProgramKey](b, "GET /keys", nil) {
		call[api.None](b, "POST /keys/delete", api.SessionID{ID: k.ID})
	}
	look.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
}

func TestFine(t *testing.T) {
	b, first, _ := two(t, time.Now())
	call[api.None](b, "PATCH /servers/"+first, api.ServerEdit{Fine: to("# tried on a slow line\npolicy:\n  levels:\n    0: {connIdle: 600}\n")})
	entry := b.server(first).Entries[0]
	call[api.None](b, "PATCH /servers/"+first+"/entries/"+entry.ID, api.EntryEdit{Fine: to("streamSettings: {sockopt: {tcpKeepAliveIdle: 60}}")})
	s := b.state()
	if len(s.Waiting) != 1 || !strings.Contains(s.Servers[0].Fine, "connIdle: 600") || !strings.Contains(s.Servers[0].Entries[0].Fine, "tcpKeepAliveIdle") {
		t.Errorf("%+v %q", s.Waiting, s.Servers[0].Fine)
	}
	for _, bad := range []string{"api: {tag: x}", "policy: {levels: {0: {statsUserUplink: false}}}", "log: {loglevle: debug}", "routing: {rules: []}", "just words"} {
		if w := b.send("PATCH", api.Prefix+"/servers/"+first, api.ServerEdit{Fine: &bad}); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", bad, w.Code, w.Body)
		}
	}
	call[api.None](b, "PATCH /servers/"+first, api.ServerEdit{Fine: to("")})
	if got := b.server(first).Fine; got != "" {
		t.Errorf("%q", got)
	}
}

func TestCheck(t *testing.T) {
	b, first, _ := two(t, time.Now())
	call[api.None](b, "POST /servers/"+first+"/check", nil)
	for _, e := range b.server(first).Entries {
		if e.Check == nil || e.Check.State != "works" {
			t.Errorf("%+v", e.Check)
		}
	}
	entry := b.server(first).Entries[0]
	call[api.None](b, "PATCH /servers/"+first+"/entries/"+entry.ID, api.EntryEdit{Port: to(2053)})
	b.settle()
	call[api.None](b, "POST /servers/"+first+"/check", nil)
	if e := b.server(first).Entries[0]; e.Check.State != "freezes" {
		t.Errorf("%+v", e.Check)
	}
	if last := call[[]api.Event](b, "GET /journal", nil)[0]; last.Code != "entry-blocked" {
		t.Errorf("%+v", last)
	}
}
