package panel_test

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/demo"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/panel"
	"github.com/only-ports/hopium/internal/store"
)

// browser talks to a panel like a page does.
type browser struct {
	t      *testing.T
	dir    string
	p      *panel.Panel
	now    time.Time
	clock  atomic.Int64 // the same for the panel, which looks at it from its own work too
	cookie *http.Cookie
	secret []byte
	host   string
	origin string
	bearer string
	proxy  string // the secret that the panel knows
	shown  string // the one that comes with a request
	world  *demo.World
}

func open(t *testing.T) *browser { return openAt(t, time.Now()) }

func openAt(t *testing.T, now time.Time) *browser {
	b := &browser{t: t, dir: filepath.Join(t.TempDir(), "hopium"), now: now, host: "localhost:8737", world: demo.New(0)}
	b.at(now)
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b.start()
	t.Cleanup(func() {
		if err := b.p.Close(); err != nil {
			t.Error(err)
		}
	})
	return b
}

// at sets the clock.
func (b *browser) at(now time.Time) {
	b.now = now
	b.clock.Store(now.UnixNano())
}

func (b *browser) start() {
	b.t.Helper()
	pages := fstest.MapFS{"index.html": {Data: []byte("<title>Hopium</title>")}, "assets/a.js": {Data: []byte("1")}, "theme.js": {Data: []byte("2")}}
	p, err := panel.New(panel.Options{Dir: b.dir, Cache: b.t.TempDir(), Pages: pages, Version: "test", Adjust: b.world.Use, Prober: demo.Prober{}, Proxy: b.proxy,
		Now: func() time.Time { return time.Unix(0, b.clock.Load()) }, Log: log.New(b.t.Output(), "", 0)})
	if err != nil {
		b.t.Fatal(err)
	}
	b.p = p
}

func (b *browser) send(method, path string, in any) *httptest.ResponseRecorder {
	b.t.Helper()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			b.t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	r := httptest.NewRequest(method, path, body)
	r.Host = b.host
	if b.origin != "" {
		r.Header.Set("Origin", b.origin)
	}
	if b.bearer != "" {
		r.Header.Set("Authorization", "Bearer "+b.bearer)
	}
	if b.shown != "" {
		r.Header.Set(panel.ProxyHeader, b.shown)
	}
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	w := httptest.NewRecorder()
	b.p.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		b.cookie = c
	}
	return w
}

// call makes a call that has to work.
func call[Out any](b *browser, path string, in any) Out {
	b.t.Helper()
	method, rest, _ := strings.Cut(path, " ")
	w := b.send(method, api.Prefix+rest, in)
	if w.Code != http.StatusOK {
		b.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	for _, bad := range regexp.MustCompile(`"\w+":null`).FindAllString(w.Body.String(), -1) {
		if !strings.Contains(`"look":null "job":null "plan":null "qr":null "check":null`, bad) {
			b.t.Errorf("%s: %s in %s", path, bad, w.Body)
		}
	}
	var out Out
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		b.t.Fatal(path, err)
	}
	return out
}

// refused makes a call that must not work.
func (b *browser) refused(status int, code, path string, in any) api.Failure {
	b.t.Helper()
	method, rest, _ := strings.Cut(path, " ")
	w := b.send(method, api.Prefix+rest, in)
	var out api.Failure
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != status || len(out.Problems) == 0 || out.Problems[0].Code != code {
		b.t.Fatalf("%s: %d %s, not %d %s", path, w.Code, w.Body, status, code)
	}
	return out
}

const password = "a password of a test"

// code is what the app with codes shows. A code works once, so the clock goes on.
func (b *browser) code() string {
	b.at(b.now.Add(30 * time.Second))
	return login.Code(b.secret, b.now.Unix()/30)
}

func (b *browser) firstCode() string {
	code, err := b.p.FirstCode()
	if err != nil {
		b.t.Fatal(err)
	}
	return code
}

func (b *browser) becomeOwner() {
	b.t.Helper()
	if s := call[api.Session](b, "POST /setup/password", api.SetPassword{Code: b.firstCode(), Password: password, Language: "en"}); s.Stage != "in" || s.Language != "en" || s.NeedsCode || s.Proof != "password" {
		b.t.Fatal(s)
	}
}

// turnCodesOn connects an app with codes.
func (b *browser) turnCodesOn() {
	b.t.Helper()
	b.readSecret()
	b.refused(http.StatusUnprocessableEntity, "code-wrong", "POST /settings/app", api.Code{Code: "abcd-efgh"})
	if s := call[api.Session](b, "POST /settings/app", api.Code{Code: b.code()}); s.Stage != "in" || !s.NeedsCode || s.Proof != "code" {
		b.t.Fatal(s)
	}
}

func (b *browser) readSecret() {
	b.t.Helper()
	text := strings.ReplaceAll(call[api.AppSetup](b, "GET /settings/app", nil).Secret, " ", "")
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(text)
	if err != nil {
		b.t.Fatal(err)
	}
	b.secret = secret
}

func newServer(address string) api.NewServer {
	return api.NewServer{Name: "Riverside", Address: address, SSH: "root@" + address, Route: "Main", Group: "Mine"}
}

// addServer goes the way of the pages and returns the id.
func (b *browser) addServer(address string) string {
	b.t.Helper()
	in := newServer(address)
	in.Key = call[api.Key](b, "POST /servers/meet", in).Key
	if in.Key != demo.Key {
		b.t.Fatal(in.Key)
	}
	offer := call[api.Offer](b, "POST /servers/inspect", in)
	if len(offer.Sites) != 2 || offer.Sites[0] == offer.Sites[1] {
		b.t.Fatal("two protocols need two sites:", offer.Sites)
	}
	for _, id := range []string{"vless-xhttp", "amneziawg"} {
		if len(offer.Ports[id]) == 0 {
			b.t.Fatal("no port for", id)
		}
		e := api.NewEntry{Protocol: id, Port: offer.Ports[id][0], Fields: map[string]string{}}
		if id == "vless-xhttp" {
			e.Fields["site"] = offer.Sites[0]
		}
		in.Entries = append(in.Entries, e)
	}
	return call[api.ID](b, "POST /servers", in).ID
}

func (b *browser) server(id string) api.Server {
	b.t.Helper()
	for _, s := range call[api.State](b, "GET /state", nil).Servers {
		if s.ID == id {
			return s
		}
	}
	b.t.Fatal("no server", id)
	return api.Server{}
}

func (b *browser) wait(id string) api.Server {
	b.t.Helper()
	for range 500 {
		if s := b.server(id); s.Job == nil || s.Job.State != "running" {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatal("the work does not end")
	return api.Server{}
}

func TestFirstRun(t *testing.T) {
	b := open(t)
	if s := call[api.Session](b, "GET /session", nil); s.Stage != "new" {
		t.Fatal(s)
	}
	b.becomeOwner()
	if s := call[api.State](b, "GET /state", nil); len(s.Servers) != 0 || !strings.Contains(s.Allow, "authorized_keys") {
		t.Fatal(s)
	}
	id := b.addServer("192.0.2.10")
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{})
	s := b.wait(id)
	if s.Job.State != "done" || s.Look == nil || s.Look.State != "works" || len(s.Look.Plan.Changes) != 0 {
		t.Fatalf("%+v %+v", s.Job, s.Look)
	}
	group := call[api.State](b, "GET /state", nil).Groups[0].ID
	one := call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Me", Group: group})
	if len(one.Problems) != 0 {
		t.Fatal(one)
	}
	links := call[[]api.Link](b, "GET /profiles/"+one.ID+"/links", nil)
	if len(links) != 2 {
		t.Fatal(links)
	}
	for _, l := range links {
		if l.Protocol == "vless-xhttp" {
			if !strings.HasPrefix(l.Text, "vless://") || l.QR == nil {
				t.Fatal(l)
			}
			continue
		}
		file := call[api.PhoneFile](b, "POST /profiles/"+one.ID+"/phones", api.Phone{File: l.File, Phone: 2})
		if !strings.Contains(file.Text, "[Interface]") || !strings.HasSuffix(file.Name, "-2.conf") {
			t.Fatal(file)
		}
	}
	came := false
	for range 100 {
		if came = call[api.Arrived](b, "GET /profiles/"+one.ID+"/arrived", nil).Used; came {
			break
		}
	}
	state := call[api.State](b, "GET /state", nil)
	if x := state.Profiles[0]; !came || !x.Connected || !reflect.DeepEqual(x.PhonesGiven, []int{2}) || !reflect.DeepEqual(x.Servers, []string{id}) {
		t.Fatalf("%v %+v", came, x)
	}

	// The rest of a life: a port, an ended profile, new keys, the removal.
	entry := state.Servers[0].Entries[0]
	call[api.None](b, "PATCH /servers/"+id+"/entries/"+entry.ID, api.EntryEdit{Port: to(9443), Fields: &entry.Fields})
	look := call[api.Look](b, "GET /servers/"+id+"/look", nil)
	if len(look.Plan.Changes) == 0 {
		t.Fatalf("%+v", look)
	}
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{Plan: "another"}) // somebody has changed it meanwhile
	if s := b.wait(id); s.Job.State != "failed" || s.Job.Problems[0].Code != "plan-old" {
		t.Fatalf("%+v", s.Job)
	}
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{Plan: look.Plan.ID})
	if s := b.wait(id); s.Job.State != "done" {
		t.Fatalf("%+v", s.Job)
	}
	off := true
	call[api.Access](b, "PATCH /profiles/"+one.ID, api.ProfileEdit{Off: &off})
	if !call[api.State](b, "GET /state", nil).Profiles[0].Off {
		t.Fatal("still on")
	}
	call[api.Access](b, "POST /profiles/"+one.ID+"/replace", nil)
	call[api.Access](b, "DELETE /profiles/"+one.ID, nil)
	b.refused(http.StatusUnprocessableEntity, "password-wrong", "POST /servers/"+id+"/remove", api.RemoveServer{Code: "000000"})
	call[api.None](b, "POST /servers/"+id+"/remove", api.RemoveServer{Code: password})
	for range 500 {
		if state = call[api.State](b, "GET /state", nil); len(state.Servers) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(state.Servers) != 0 {
		t.Fatal(state.Servers)
	}
	if list := call[[]api.Event](b, "GET /journal", nil); len(list) < 10 {
		t.Fatal(list)
	}
}

// A change on one server reaches the lists of the others by itself, so an older plan for them may have nothing to do.
func TestPlanThatIsDoneAlready(t *testing.T) {
	b := open(t)
	b.becomeOwner()
	first := b.addServer("192.0.2.10")
	call[api.None](b, "POST /servers/"+first+"/apply", api.Apply{})
	b.wait(first)
	call[api.Access](b, "POST /profiles", api.NewProfile{Name: "Me", Group: call[api.State](b, "GET /state", nil).Groups[0].ID})
	second := b.addServer("192.0.2.20")
	call[api.None](b, "POST /servers/"+second+"/apply", api.Apply{})
	b.wait(second)

	old := b.server(first).Look.At
	b.at(b.now.Add(time.Hour))
	call[api.None](b, "POST /servers/"+second+"/remove", api.RemoveServer{Code: password})
	for range 500 {
		if len(call[api.State](b, "GET /state", nil).Servers) == 1 && b.server(first).Look.At != old {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s := b.server(first); s.Look.At == old || len(s.Look.Plan.Changes) != 0 {
		t.Fatalf("the page of the other server is old: %+v", s.Look)
	}
	call[api.None](b, "POST /servers/"+first+"/apply", api.Apply{Plan: "from before"})
	if s := b.wait(first); s.Job.State != "done" {
		t.Fatalf("%+v", s.Job)
	}

	// A failure is shown until it does not matter any more.
	entry := b.server(first).Entries[0]
	call[api.None](b, "PATCH /servers/"+first+"/entries/"+entry.ID, api.EntryEdit{Port: to(9443), Fields: &entry.Fields})
	call[api.None](b, "POST /servers/"+first+"/apply", api.Apply{Plan: "from before"})
	b.wait(first)
	call[api.Look](b, "GET /servers/"+first+"/look", nil)
	if s := b.server(first); s.Job == nil || s.Job.State != "failed" {
		t.Fatalf("the change still waits: %+v", s.Job)
	}
	call[api.None](b, "PATCH /servers/"+first+"/entries/"+entry.ID, api.EntryEdit{Port: &entry.Port, Fields: &entry.Fields})
	call[api.Look](b, "GET /servers/"+first+"/look", nil)
	if s := b.server(first); s.Job != nil {
		t.Fatalf("nothing waits, but the failure is still there: %+v", s.Job)
	}
}

func TestCalls(t *testing.T) {
	b := open(t)
	for _, problem := range b.p.Mismatch() {
		t.Error(problem)
	}
}

func TestStrangers(t *testing.T) {
	b := open(t)
	for _, c := range api.Calls {
		method, path, _ := strings.Cut(c.Path, " ")
		if path == "/session" || path == "/login" || path == "/setup/password" || path == "/setup/restore" {
			continue
		}
		b.refused(http.StatusUnauthorized, "login-needed", method+" "+path, nil)
	}
	b.host = "evil.example:8737"
	b.refused(http.StatusMisdirectedRequest, "address-foreign", "GET /session", nil)
	if w := b.send("GET", "/", nil); w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("the page that explains does not open", w.Code)
	}
	b.host = "127.0.0.1:8737"
	b.refused(http.StatusMisdirectedRequest, "address-foreign", "GET /session", nil)
	if w := b.send("GET", "/servers?x=1", nil); w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != "http://localhost:8737/servers?x=1" {
		t.Error(w.Code, w.Header())
	}
	b.host = "localhost:8737"
	b.origin = "http://localhost:3000"
	b.refused(http.StatusForbidden, "origin-foreign", "POST /login", api.Login{})
	b.origin = "http://localhost:8737"
	b.refused(http.StatusConflict, "no-owner", "POST /login", api.Login{})
	b.refused(http.StatusBadRequest, "request-wrong", "POST /login", map[string]string{"pasword": "x"})
	b.refused(http.StatusNotFound, "not-found", "GET /nothing", nil)
	if w := b.send("GET", "/access/new", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Hopium") {
		t.Error("a page does not open by its address")
	}
	if w := b.send("GET", "/assets/old.js", nil); w.Code != http.StatusNotFound {
		t.Error("an old file is a page", w.Code)
	}
}

func TestOwner(t *testing.T) {
	b := open(t)
	first := b.firstCode()
	b.refused(http.StatusUnprocessableEntity, "password-short", "POST /setup/password", api.SetPassword{Code: first, Password: "short"})
	b.refused(http.StatusUnprocessableEntity, "first-code-wrong", "POST /setup/password", api.SetPassword{Code: "AAAA-AAAA", Password: password})
	b.start() // the code stays the same after a restart
	if again := b.firstCode(); again != first {
		t.Fatal(again)
	}
	call[api.Session](b, "POST /setup/password", api.SetPassword{Code: strings.ToLower(first), Password: password})
	b.refused(http.StatusConflict, "owner-exists", "POST /setup/password", api.SetPassword{Code: first, Password: password})
	whole := b.cookie

	// The password is enough until the owner turns codes on.
	b.cookie = nil
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
	b.refused(http.StatusUnprocessableEntity, "password-wrong", "POST /login", api.Login{Password: "wrong"})
	if s := call[api.Session](b, "POST /login", api.Login{Password: password}); s.Stage != "in" {
		t.Fatal(s)
	}
	b.turnCodesOn()
	b.refused(http.StatusConflict, "app-connected", "GET /settings/app", nil)
	b.refused(http.StatusUnprocessableEntity, "code-wrong", "POST /settings/app/off", api.Code{Code: password})
	call[api.Session](b, "POST /settings/spare-codes", api.Code{Code: b.code()})
	old := b.secret
	if s := call[api.Session](b, "POST /settings/app/off", api.Code{Code: b.code()}); s.NeedsCode || s.Proof != "password" {
		t.Fatal(s)
	}
	if s := call[api.Settings](b, "GET /settings", nil); s.SpareCodes != 0 {
		t.Fatal("spare codes without codes", s.SpareCodes)
	}
	b.turnCodesOn()
	if string(old) == string(b.secret) {
		t.Error("the app from before fits again")
	}

	b.cookie = nil
	b.refused(http.StatusUnprocessableEntity, "login-wrong", "POST /login", api.Login{Password: password})
	code := b.code()
	call[api.Session](b, "POST /login", api.Login{Password: password, Code: code})
	b.refused(http.StatusUnprocessableEntity, "login-wrong", "POST /login", api.Login{Password: password, Code: code})
	spare := call[api.SpareCodes](b, "POST /settings/spare-codes", api.Code{Code: b.code()}).Codes
	call[api.Session](b, "POST /login", api.Login{Password: password, Code: spare[0]})
	b.refused(http.StatusUnprocessableEntity, "login-wrong", "POST /login", api.Login{Password: password, Code: spare[0]})
	if s := call[api.Settings](b, "GET /settings", nil); s.SpareCodes != len(spare)-1 || len(s.Sessions) != 4 {
		t.Fatalf("%+v", s)
	}
	call[api.None](b, "POST /settings/password", api.NewPassword{Current: password, Password: "another " + password, Code: b.code()})
	if s := call[api.Settings](b, "GET /settings", nil); len(s.Sessions) != 1 {
		t.Fatalf("others are still in: %+v", s)
	}
	b.cookie = whole
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)

	// Guessing gets slower, also for the right answer.
	var pause int
	for range 20 {
		w := b.send("POST", api.Prefix+"/login", api.Login{Password: "wrong", Code: "123456"})
		if w.Code == http.StatusTooManyRequests {
			var f api.Failure
			if err := json.Unmarshal(w.Body.Bytes(), &f); err != nil {
				t.Fatal(err)
			}
			pause = f.Pause
			break
		}
	}
	if pause == 0 {
		t.Fatal("no pause")
	}
	b.refused(http.StatusTooManyRequests, "too-many-tries", "POST /login", api.Login{Password: "another " + password, Code: b.codeNow()})
	b.at(b.now.Add(time.Duration(pause+1) * time.Second))
	call[api.Session](b, "POST /login", api.Login{Password: "another " + password, Code: b.code()})
	b.at(b.now.Add(31 * 24 * time.Hour))
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
}

func TestProxy(t *testing.T) {
	b := open(t)
	b.proxy = "a secret of the proxy and of the panel"
	b.start()
	// Without the secret it is a panel like any other, also with a wrong one.
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
	b.shown = "a guess"
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)

	b.shown = b.proxy
	if s := call[api.Session](b, "GET /session", nil); s.Stage != "in" || !s.ByProxy || s.Proof != "" {
		t.Fatalf("%+v", s)
	}
	call[api.None](b, "POST /settings/language", api.Language{Language: "ru"})
	if s := call[api.Session](b, "GET /session", nil); s.Language != "ru" {
		t.Error("the language is lost without an owner", s)
	}
	id := b.addServer("192.0.2.10")
	call[api.None](b, "POST /servers/"+id+"/remove", api.RemoveServer{Gone: true})
	call[api.Secret](b, "POST /keys", api.NewKey{Name: "Bot", Level: "look"})
	call[api.Settings](b, "GET /settings", nil)
	b.refused(http.StatusConflict, "no-owner", "GET /settings/app", nil)
	b.refused(http.StatusConflict, "no-owner", "POST /settings/password", api.NewPassword{Password: "long enough for it"})
	b.origin = "https://evil.example"
	b.refused(http.StatusForbidden, "origin-foreign", "POST /settings/log-out", api.SessionID{})
	b.origin = ""

	// An own login next to it works as before.
	b.shown = ""
	b.becomeOwner()
	if s := call[api.Session](b, "GET /session", nil); s.ByProxy || s.Proof != "password" {
		t.Fatalf("%+v", s)
	}
	b.proxy, b.shown = "", " "
	b.start()
	b.cookie = nil
	b.refused(http.StatusUnauthorized, "login-needed", "GET /state", nil)
}

func (b *browser) codeNow() string { return login.Code(b.secret, b.now.Unix()/30) }

func TestFailures(t *testing.T) {
	b := open(t)
	b.becomeOwner()
	far := newServer("192.0.2.99")
	b.refused(http.StatusUnprocessableEntity, "ssh-unreachable", "POST /servers/meet", far)
	b.refused(http.StatusBadRequest, "request-wrong", "POST /servers/inspect", far)

	id := b.addServer("192.0.2.98")
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{})
	if s := b.wait(id); s.Job.State != "failed" || len(s.Job.Problems) == 0 {
		t.Fatalf("%+v", s.Job)
	}
	// What has happened is remembered after a restart, and work that was cut has failed.
	if err := b.p.Close(); err != nil {
		t.Fatal(err)
	}
	b.start()
	if s := b.server(id); s.Job == nil || s.Job.State != "failed" {
		t.Fatalf("%+v", s.Job)
	}
	s, err := store.Open(filepath.Join(b.dir, panel.Database))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetJob(store.Job{Server: id, Kind: "apply", State: "running", Problems: []byte("[]"), Started: b.now}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.p.Close(); err != nil {
		t.Fatal(err)
	}
	b.start()
	if s := b.server(id); s.Job.State != "failed" || s.Job.Problems[0].Code != "panel-restarted" {
		t.Fatalf("%+v", s.Job)
	}
	call[api.None](b, "POST /servers/"+id+"/apply", api.Apply{})
	if s := b.wait(id); s.Job.State != "done" {
		t.Fatalf("%+v", s.Job)
	}
	b.refused(http.StatusNotFound, "not-found", "POST /servers/nothing/apply", api.Apply{})
	b.refused(http.StatusNotFound, "not-found", "GET /servers/nothing/look", nil)

	// A mistake in the file is shown in place of the lists.
	path := filepath.Join(b.dir, "hopium.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, "\nnonsense: 1\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := call[api.State](b, "GET /state", nil); len(s.Problems) == 0 || s.Problems[0].Line == 0 {
		t.Fatalf("%+v", s)
	}
}
