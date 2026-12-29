package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/problem"
)

const (
	versionsDir  = "versions" // every hopium.yaml that ever was, by time
	settledName  = "settled"  // names the last one that all servers worked by
	keepVersions = 500
	versionTime  = "20060102T150405.000Z"
)

// Version is hopium.yaml as it was once.
type Version struct {
	ID      string
	At      time.Time
	Changes []fleet.Difference // against the one before it
}

func (a *App) version(name string) string { return filepath.Join(a.Dir, versionsDir, name) }

// keep adds the present file to the versions, unless it is the last one already. A change by hand is noticed here too.
func (a *App) keep() error {
	data, err := os.ReadFile(a.path())
	if err != nil {
		return err
	}
	ids, err := a.versionIDs()
	if err != nil {
		return err
	}
	at := a.Now().UTC()
	if n := len(ids); n > 0 {
		if last, err := os.ReadFile(a.version(ids[n-1] + ".yaml")); err == nil && bytes.Equal(last, data) {
			return nil
		}
		if last, err := time.Parse(versionTime, ids[n-1]); err == nil && !at.After(last.Add(time.Millisecond)) {
			at = last.Add(time.Millisecond) // two in one moment, or the clock went back
		}
	}
	if err := os.MkdirAll(a.version(""), 0o700); err != nil {
		return err
	}
	for _, id := range ids[:max(0, len(ids)-keepVersions)] {
		_ = os.Remove(a.version(id + ".yaml"))
	}
	return fleet.WriteFile(a.version(at.Format(versionTime)+".yaml"), data, 0o600)
}

func (a *App) versionIDs() ([]string, error) {
	files, err := os.ReadDir(a.version(""))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if id, ok := strings.CutSuffix(f.Name(), ".yaml"); ok && !strings.HasPrefix(id, ".") {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Versions returns the last versions with what has changed in each, the newest first.
func (a *App) Versions(limit int) ([]Version, error) {
	if err := a.load(); err != nil {
		return nil, err
	}
	if err := a.keep(); err != nil {
		return nil, err
	}
	ids, err := a.versionIDs()
	if err != nil {
		return nil, err
	}
	var out []Version
	var before *fleet.Fleet
	for i, id := range ids[max(0, len(ids)-limit-1):] {
		data, err := os.ReadFile(a.version(id + ".yaml"))
		if err != nil {
			return nil, err
		}
		f, err := fleet.Parse(id, data)
		if err != nil {
			continue // a mistake by hand that nobody could apply
		}
		v := Version{ID: id}
		v.At, _ = time.Parse(versionTime, id)
		if before != nil {
			if v.Changes = fleet.Diff(before, f); len(v.Changes) == 0 {
				before = f
				continue // only what Hopium writes for itself, or a comment
			}
		}
		if before = f; i > 0 || len(ids) <= limit {
			out = append(out, v)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// GoBack makes an older version the present one. Servers change with the next Apply. An empty id is the last version
// that all of them worked by.
func (a *App) GoBack(id string) error {
	done, err := a.open()
	if err != nil {
		return err
	}
	defer done()
	if id == "" {
		name, err := os.ReadFile(a.version(settledName))
		if err != nil {
			return problem.New("version-unknown-id", "id", settledName)
		}
		id = strings.TrimSpace(string(name))
	}
	if _, err := time.Parse(versionTime, id); err != nil {
		return problem.New("version-unknown-id", "id", id)
	}
	old, err := os.ReadFile(a.version(id + ".yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return problem.New("version-unknown-id", "id", id)
	}
	if err != nil {
		return err
	}
	now, err := os.ReadFile(a.path())
	if err != nil {
		return err
	}
	data, err := fleet.Back(old, now)
	if err != nil {
		return err
	}
	f, err := fleet.Parse(fileName, data)
	if err != nil {
		return err
	}
	if err := errors.Join(a.mods.Check(f), a.keep()); err != nil {
		return err
	}
	if err := fleet.WriteFile(a.path(), data, 0o644); err != nil {
		return err
	}
	return a.keep()
}

// settle remembers the present version as the one that servers work by, when nothing waits.
func (a *App) settle() {
	if list, err := a.waiting(); err != nil || len(list) > 0 {
		return
	}
	if err := a.keep(); err != nil {
		return
	}
	if ids, err := a.versionIDs(); err == nil && len(ids) > 0 {
		_ = fleet.WriteFile(a.version(settledName), []byte(ids[len(ids)-1]+"\n"), 0o600)
	}
}

// CanUndo tells whether GoBack without an id has where to go.
func (a *App) CanUndo() bool {
	_, err := os.Stat(a.version(settledName))
	return err == nil
}

// Stamp changes with every file that Waiting looks at.
func (a *App) Stamp() string {
	var out strings.Builder
	see := func(path string) {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintln(&out, path, info.Size(), info.ModTime().UnixNano())
		}
	}
	see(a.secret(loginsName))
	for _, dir := range []string{"", appliedDir, listsDir} { // the first one has lists of filters too
		files, _ := os.ReadDir(filepath.Join(a.Dir, dir))
		for _, f := range files {
			if f.Type().IsRegular() && !strings.HasPrefix(f.Name(), "panel.db") && !strings.HasPrefix(f.Name(), ".") {
				see(filepath.Join(a.Dir, dir, f.Name()))
			}
		}
	}
	return out.String()
}
