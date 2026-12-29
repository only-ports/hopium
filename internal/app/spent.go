package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/node"
)

// spentName is a file with the ids of profiles that have used up their traffic. The panel counts and writes it. It is no
// part of hopium.yaml, because nobody has decided it.
const spentName = "spent.json"

func (a *App) spent() (map[string]bool, error) {
	data, err := os.ReadFile(filepath.Join(a.Dir, spentName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// SetSpent tells who has used up their traffic. Servers let them in no more, and those who are off the list again. The
// profiles of again go to the servers in any case: some server was silent the last time. It returns whether a server had
// to change.
func (a *App) SetSpent(ctx context.Context, ids, again []string) (bool, error) {
	done, err := a.open()
	if err != nil {
		return false, err
	}
	defer done()
	was, err := a.spent()
	if err != nil {
		return false, err
	}
	changed := slices.Clone(again)
	now := map[string]bool{}
	for _, id := range ids {
		if now[id] = true; !was[id] && !slices.Contains(changed, id) {
			changed = append(changed, id)
		}
	}
	for id := range was {
		if !now[id] && !slices.Contains(changed, id) {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return false, nil
	}
	slices.Sort(ids)
	data, err := json.Marshal(append([]string{}, ids...))
	if err != nil {
		return false, err
	}
	if err := fleet.WriteFile(filepath.Join(a.Dir, spentName), append(data, '\n'), 0o644); err != nil {
		return false, err
	}
	e, f, err := a.edit()
	if err != nil {
		return false, err
	}
	changed = slices.DeleteFunc(changed, func(id string) bool { return f.Profile(id) == nil })
	return true, a.access(ctx, e, f, nil, changed, nil)
}

// Measure returns the counters of a server: bytes by "profile|route" and by "link:" with the id of another server.
func (a *App) Measure(ctx context.Context, id string) (map[string]int64, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	_, f, err := a.edit()
	if err != nil {
		return nil, err
	}
	n, err := target(f.Nodes, "server", id, nodeObject)
	if err != nil {
		return nil, err
	}
	m, err := a.Connect(ctx, n)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	return node.Traffic(ctx, m)
}
