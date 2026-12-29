package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
)

// Waiting is what a server does not know yet.
type Waiting struct {
	Node    *fleet.Node // as it will be
	Changes []node.Change
	Cut     int // how many profiles lose the connection for a moment
}

// Waiting compares the file with what servers work by. It asks no server, so it is quick. They stand in the order they
// are to be changed in. Servers that Hopium was never on are not here.
func (a *App) Waiting() ([]Waiting, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	return a.waiting()
}

func (a *App) waiting() ([]Waiting, error) {
	e, _, err := a.edit()
	if err != nil {
		return nil, err
	}
	f, _, err := a.wanted(e)
	if err != nil {
		return nil, err
	}
	var out []Waiting
	for _, n := range f.Order() {
		in, err := a.applied(n.ID)
		if err != nil {
			return nil, err
		}
		if in == nil || in.Node(n.ID) == nil {
			continue
		}
		was, err := a.config(in, in.Node(n.ID))
		if err != nil {
			return nil, err
		}
		now, err := a.config(f, n)
		if err != nil {
			return nil, err
		}
		if changes, cut := node.Compare(was, now); len(changes) > 0 {
			out = append(out, Waiting{n, changes, cut})
		}
	}
	return out, nil
}

// config is what a node gets, without the lists for phones: they follow by themselves.
func (a *App) config(f *fleet.Fleet, n *fleet.Node) (*node.Config, error) {
	logins, err := a.logins()
	if err != nil {
		return nil, err
	}
	spent, err := a.spent()
	if err != nil {
		return nil, err
	}
	return node.Render(f, a.mods, a.seed, n, node.Beyond{Logins: logins, Spent: spent})
}

// Mark names the present state of the file, so that exactly what was looked at is applied.
func (a *App) Mark() (string, error) {
	data, err := os.ReadFile(a.path())
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8]), nil
}

// Bring applies the file to one server, whatever waits for it. A server that fails goes back to what it had.
func (a *App) Bring(ctx context.Context, id string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	e, visits, err := a.prepare(ctx, id)
	defer leave(visits)
	if err != nil {
		return err
	}
	if _, err := a.save(e); err != nil { // numbers and records
		return err
	}
	v := visits[0]
	if v.plan.Empty() {
		return a.remember(id, v.data)
	}
	a.step("apply")
	return a.put(ctx, v)
}

// Spread tells phones about changes on other servers.
func (a *App) Spread(ctx context.Context) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	a.spread(ctx)
	a.settle()
	return nil
}
