// Package panel is the web server of Hopium: the pages, the login and the API behind them.
package panel

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/store"
)

// Options are what a panel is made of.
type Options struct {
	Dir      string // with hopium.yaml and the secrets
	Cache    string // for downloads
	Pages    fs.FS
	Commands api.Commands
	Version  string
	Demo     bool
	Adjust   func(*app.App)                                              // puts made-up servers in the place of real ones
	Prober   Prober                                                      // comes in through entries, may be nil
	Say      func(language, key string, values map[string]string) string // the texts of the pages, for messages
	Proxy    string                                                      // the secret of a proxy that lets only the owner through, or empty
	Now      func() time.Time
	Log      *log.Logger
}

// Panel serves one folder.
type Panel struct {
	Options
	store  *store.Store
	cookie string
	mux    *http.ServeMux
	calls  map[string]call

	trying sync.Mutex // one password or code at a time, or many at once would count as one mistake
	guard  login.Guard

	mu    sync.Mutex
	looks map[string]*api.Look
	began map[string]time.Time   // when the last look at a server was begun
	busy  map[string]*sync.Mutex // a look at a server is on its way
	jobs  map[string]*api.Job
	waits struct { // what waits, as long as no file has changed
		key  string
		list []api.Waiting
		held int // access is on its way to the servers, for a moment they do not know it yet
	}
	taken map[string]map[string]gateconfig.Taken // what apps have, by the id of a profile and the number of a phone
	marks struct {                               // of the lists as they are now, as long as no file has changed
		key string
		now map[string]string
	}
	work sync.WaitGroup

	whole  sync.RWMutex         // held by calls, restoring a backup needs the panel for itself
	probes map[string]api.Check // by server/entry
	probed time.Time
	missed map[string]int // how many looks in a row a server has not answered
	unsure []string       // profiles that some server does not know yet to be out of traffic
}

// Database is the name of the file of the panel in the folder.
const Database = "panel.db"

const firstCode = "first_code"

// New prepares a folder and opens a panel on it.
func New(o Options) (*Panel, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	p := &Panel{Options: o, mux: http.NewServeMux(), calls: map[string]call{}, looks: map[string]*api.Look{}, began: map[string]time.Time{}, busy: map[string]*sync.Mutex{}, jobs: map[string]*api.Job{}, missed: map[string]int{}, probes: map[string]api.Check{}}
	if err := p.app().Prepare(); err != nil {
		return nil, err
	}
	var err error
	if p.store, err = store.Open(filepath.Join(o.Dir, Database)); err != nil {
		return nil, err
	}
	if p.cookie, err = p.cookieName(); err != nil {
		return nil, errors.Join(err, p.store.Close())
	}
	if err := p.store.Option(takenOption, &p.taken); err != nil {
		return nil, errors.Join(err, p.store.Close())
	}
	if err := p.recallJobs(); err != nil {
		return nil, errors.Join(err, p.store.Close())
	}
	p.register()
	return p, nil
}

// Close waits for the work on servers and closes the database.
func (p *Panel) Close() error {
	p.work.Wait()
	return p.store.Close()
}

// app makes the operations for one call. They wait for each other in the folder.
func (p *Panel) app() *app.App {
	a := &app.App{Dir: p.Dir, Cache: p.Cache, Out: io.Discard, Yes: true, Mute: true, Now: p.Now, Wait: 20 * time.Second}
	if p.Adjust != nil {
		p.Adjust(a)
	}
	return a
}

// ServeHTTP answers only under names of this machine. Anybody else can make a name that leads here, and their
// page would then be allowed to talk to the panel.
func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; "+
		"manifest-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	name, port := splitHost(r.Host)
	isAPI := strings.HasPrefix(r.URL.Path, api.Prefix+"/")
	switch ip, err := netip.ParseAddr(name); {
	case strings.EqualFold(name, "localhost"):
	case err == nil && ip.IsLoopback() && !isAPI:
		// Passkeys and cookies belong to a name, so there is only one.
		host := "localhost"
		if port != "" {
			host += ":" + port
		}
		http.Redirect(w, r, "http://"+host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
		return
	case isAPI:
		fail(w, http.StatusMisdirectedRequest, api.Failure{Problems: []api.Problem{{Code: "address-foreign"}}})
		return
	} // the pages open anywhere, without the API they only explain where to go
	p.mux.ServeHTTP(w, r)
}

func splitHost(host string) (name, port string) {
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	return strings.Trim(name, "[]"), port
}

// pages serves the files. Every other path is a page that index.html draws itself.
func (p *Panel) pages(w http.ResponseWriter, r *http.Request) {
	name := strings.Trim(r.URL.Path, "/")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(w, http.StatusNotFound, api.Failure{Problems: []api.Problem{{Code: "not-found"}}})
		return
	}
	info, err := fs.Stat(p.Pages, cleanName(name))
	switch {
	case err == nil && !info.IsDir() && strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // the name changes with the content
	case err == nil && !info.IsDir():
		w.Header().Set("Cache-Control", "no-cache")
	case strings.HasPrefix(name, "assets/"):
		http.NotFound(w, r)
		return
	default:
		name = "index.html"
		w.Header().Set("Cache-Control", "no-cache")
	}
	if name == "" {
		name = "index.html"
	}
	http.ServeFileFS(w, r, p.Pages, cleanName(name))
}

func cleanName(name string) string {
	if name == "" || !fs.ValidPath(name) {
		return "index.html"
	}
	return name
}

// note writes into the journal. A full disk must not stop the work itself.
func (p *Panel) note(code string, values ...string) {
	m := map[string]string{}
	for i := 0; i+1 < len(values); i += 2 {
		m[values[i]] = values[i+1]
	}
	if err := p.store.Note(p.Now(), code, m); err != nil {
		p.Log.Println("journal:", err)
	}
}

// longWork is a context for a change that has to end even when the page is closed.
func longWork(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
}

// peopleWork is longWork for a change of access. It is no change that waits, so the pages do not see it as one.
func (p *Panel) peopleWork(ctx context.Context) (context.Context, func()) {
	ctx, cancel := longWork(ctx)
	p.mu.Lock()
	p.waits.held++
	p.mu.Unlock()
	return ctx, func() {
		cancel()
		p.mu.Lock()
		p.waits.held--
		p.mu.Unlock()
	}
}

// problems takes an error apart.
func problems(err error) []api.Problem {
	var out []api.Problem
	switch x := err.(type) {
	case nil:
	case problem.List:
		for _, e := range x {
			out = append(out, toProblem(e))
		}
	case *problem.Error:
		out = append(out, toProblem(x))
	case interface{ Unwrap() []error }:
		for _, e := range x.Unwrap() {
			out = append(out, problems(e)...)
		}
	case interface{ Unwrap() error }:
		out = problems(x.Unwrap())
	}
	if out == nil && err != nil {
		out = []api.Problem{{Code: "went-wrong", Values: map[string]string{"detail": err.Error()}}}
	}
	return out
}

func toProblem(e *problem.Error) api.Problem {
	return api.Problem{Code: e.Code, Values: e.Values, Line: e.Line}
}

func toProblems(list []*problem.Error) []api.Problem {
	var out []api.Problem
	for _, e := range list {
		out = append(out, toProblem(e))
	}
	return out
}
