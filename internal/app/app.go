// Package app is what can be done with a fleet, from the terminal and from the browser.
package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/internal/node"
	"github.com/only-ports/hopium/internal/probe"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/programs"
	"github.com/only-ports/hopium/internal/remote"
	"github.com/only-ports/hopium/modules"
)

// App works in a folder with hopium.yaml and the secrets next to it.
type App struct {
	Dir   string
	Cache string // for downloads
	In    *bufio.Reader
	Out   io.Writer
	Ask   bool // somebody can answer
	Yes   bool // the answer to every question
	Mute  bool // nobody reads Out, so no links are printed and no key of a phone counts as handed out
	Now   func() time.Time

	// Connect opens a connection to a node. Tests put their own here.
	Connect func(ctx context.Context, n *fleet.Node) (remote.Machine, error)
	// Programs returns Xray and the gate for a processor.
	Programs func(ctx context.Context, arch string) (xray, gate []byte, err error)
	// Data returns a list of sites or addresses that comes with Xray.
	Data func(ctx context.Context, arch, name string) ([]byte, error)
	// Dial connects from here, to see whether a node can be reached.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)

	// HTTP3 tells whether an entry can be reached by HTTP/3 from here, by a link.
	HTTP3 func(ctx context.Context, link string) bool

	// Lookup finds the addresses of a name.
	Lookup func(ctx context.Context, name string) ([]string, error)

	Web  *http.Client                                // for lists of filters
	Wait time.Duration                               // for another command that works in this folder
	Step func(code string, values map[string]string) // is told what is being done, see the texts of the pages

	mods module.Set
	seed keys.Seed
	key  remote.Key

	saying sync.Mutex // several servers may have something to say at once
}

const (
	fileName   = "hopium.yaml"
	secretsDir = "secrets"
	appliedDir = "applied" // the descriptions that servers work by
	seedName   = "seed"
	keyName    = "ssh_key"
)

func (a *App) path() string              { return filepath.Join(a.Dir, fileName) }
func (a *App) secret(name string) string { return filepath.Join(a.Dir, secretsDir, name) }

func (a *App) say(format string, args ...any) {
	a.saying.Lock()
	defer a.saying.Unlock()
	fmt.Fprintf(a.Out, format+"\n", args...)
}

func (a *App) step(code string, values ...any) {
	if a.Step == nil {
		return
	}
	named := map[string]string{}
	for i := 0; i+1 < len(values); i += 2 {
		named[fmt.Sprint(values[i])] = fmt.Sprint(values[i+1])
	}
	a.Step(code, named)
}

// load reads the secrets and the protocols.
func (a *App) load() (err error) {
	if _, err := os.Stat(a.path()); err != nil {
		return problem.New("file-missing", "path", a.path())
	}
	if a.mods, err = module.Load(modules.FS); err != nil {
		return err
	}
	if a.seed, err = keys.ReadSeed(a.secret(seedName)); err != nil {
		return err
	}
	if a.key, err = remote.ReadKey(a.secret(keyName)); err != nil {
		return err
	}
	if a.Connect == nil {
		a.Connect = func(ctx context.Context, n *fleet.Node) (remote.Machine, error) {
			return remote.Connect(ctx, n.Title(), n.SSH, a.key, n.HostKey)
		}
	}
	if a.Programs == nil {
		a.Programs = func(ctx context.Context, arch string) (xray, gate []byte, err error) {
			if gate, err = programs.Gate(arch); err != nil {
				return nil, nil, err
			}
			xray, err = programs.Xray(ctx, a.Cache, arch)
			return xray, gate, err
		}
	}
	if a.Data == nil {
		a.Data = func(ctx context.Context, arch, name string) ([]byte, error) {
			return programs.Data(ctx, a.Cache, arch, name)
		}
	}
	if a.Lookup == nil {
		a.Lookup = net.DefaultResolver.LookupHost
	}
	if a.Web == nil {
		a.Web = http.DefaultClient
	}
	if a.HTTP3 == nil {
		a.HTTP3 = probe.HTTP3
	}
	if a.Dial == nil {
		a.Dial = (&net.Dialer{}).DialContext
	}
	return nil
}

// open is load for a command that changes something. Only one at a time works in a folder.
func (a *App) open() (done func(), err error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(a.secret(".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(a.Wait); syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil; time.Sleep(100 * time.Millisecond) {
		if !time.Now().Before(end) {
			lock.Close()
			return nil, problem.New("folder-busy", "path", a.Dir)
		}
	}
	return func() { lock.Close() }, nil
}

// edit opens hopium.yaml for changes and checks it as a whole.
func (a *App) edit() (*fleet.Editor, *fleet.Fleet, error) {
	e, err := fleet.Edit(a.path())
	if err != nil {
		return nil, nil, err
	}
	f, err := a.result(e)
	return e, f, err
}

func (a *App) result(e *fleet.Editor) (*fleet.Fleet, error) {
	f, _, err := e.Result()
	if err != nil {
		return nil, err
	}
	return f, a.mods.Check(f)
}

// save writes the changes if the file still makes sense with them.
func (a *App) save(e *fleet.Editor) (*fleet.Fleet, error) {
	if _, err := a.result(e); err != nil {
		return nil, err
	}
	if err := a.keep(); err != nil { // what somebody has written by hand
		return nil, err
	}
	f, err := e.Save()
	if err != nil {
		return nil, err
	}
	return f, a.keep()
}

// wanted returns the description that servers should work by, with the long lists inside.
func (a *App) wanted(e *fleet.Editor) (*fleet.Fleet, []byte, error) {
	data, err := e.Bytes()
	if err != nil {
		return nil, nil, err
	}
	full, err := fleet.Fill(data, a.list)
	if err != nil {
		return nil, nil, err
	}
	f, err := fleet.Parse(fileName, full)
	return f, full, err
}

// confirm asks a question that is answered with yes or no.
func (a *App) confirm(question string) error {
	if a.Yes {
		return nil
	}
	if !a.Ask {
		return problem.New("confirm-needed")
	}
	fmt.Fprint(a.Out, question+" [y/N] ")
	answer, _ := a.In.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return ErrNo
}

// ErrNo means that the answer to a question was no.
var ErrNo = errors.New("nothing was changed")

// target finds an object by its id or its name.
func target[T any](list []T, kind, wanted string, object func(T) fleet.Object) (T, error) {
	var found []T
	for _, x := range list {
		o := object(x)
		if o.ID == wanted {
			return x, nil
		}
		if strings.EqualFold(o.Name, wanted) {
			found = append(found, x)
		}
	}
	var none T
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		var known []string
		for _, x := range list {
			known = append(known, object(x).Title())
		}
		if len(known) == 0 {
			known = []string{"nothing yet"}
		}
		return none, problem.New("target-unknown", "kind", kind, "name", wanted, "known", strings.Join(known, ", "))
	}
	var ids []string
	for _, x := range found {
		ids = append(ids, object(x).ID)
	}
	return none, problem.New("target-several", "name", wanted, "ids", strings.Join(ids, ", "))
}

func nodeObject(n *fleet.Node) fleet.Object       { return n.Object }
func entryObject(e *fleet.Entry) fleet.Object     { return e.Object }
func routeObject(r *fleet.Route) fleet.Object     { return r.Object }
func filterObject(x *fleet.Filter) fleet.Object   { return x.Object }
func setObject(x *fleet.RuleSet) fleet.Object     { return x.Object }
func groupObject(g *fleet.Group) fleet.Object     { return g.Object }
func profileObject(p *fleet.Profile) fleet.Object { return p.Object }

// plan compares a node with a description. The data is what the fleet was read from.
func (a *App) plan(ctx context.Context, m remote.Machine, f *fleet.Fleet, data []byte, n *fleet.Node) (*node.Plan, *node.Config, *node.State, error) {
	s, err := node.Look(ctx, m)
	if err != nil {
		return nil, nil, nil, err
	}
	p, c, err := a.planFor(ctx, s, f, data, n)
	return p, c, s, err
}

func (a *App) planFor(ctx context.Context, s *node.State, f *fleet.Fleet, data []byte, n *fleet.Node) (*node.Plan, *node.Config, error) {
	lists, err := a.lists(f, n)
	if err != nil {
		return nil, nil, err
	}
	logins, err := a.logins()
	if err != nil {
		return nil, nil, err
	}
	spent, err := a.spent()
	if err != nil {
		return nil, nil, err
	}
	c, err := node.Render(f, a.mods, a.seed, n, node.Beyond{Lists: lists, Logins: logins, Spent: spent})
	if err != nil {
		return nil, nil, err
	}
	w := node.Wanted{Config: c, Description: data}
	if !c.Empty {
		if w.Xray, w.Gate, err = a.Programs(ctx, s.Arch); err != nil {
			return nil, nil, err
		}
		w.Data = map[string][]byte{}
		for _, name := range c.Data {
			if w.Data[name], err = a.Data(ctx, s.Arch, name); err != nil {
				return nil, nil, err
			}
		}
		if err := known(f, w.Data); err != nil {
			return nil, nil, err
		}
	}
	p, err := node.Make(n, s, w)
	return p, c, err
}
