// Package gate serves entries that Xray can not. It runs on a node, accepts profiles and passes their
// traffic to the Xray next to it under the name of the profile, so that routes and counting live in one place.
// It also takes away access whose time has come: nobody else is there to do it while the panel is off.
package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// leaveWithin is how long entries may take to say goodbye.
const leaveWithin = 2 * time.Second

// server is a running entry.
type server interface {
	serve(ctx context.Context) error
	// access replaces the list of profiles. Nobody who stays may notice.
	access(users []gateconfig.User, ends map[string]time.Time) error
}

// protocols that the gate can serve, by the field "protocol" of the settings.
var protocols = map[string]func(e gateconfig.Entry, c gateconfig.Config, l *lists) (server, error){
	"amneziawg": newAmneziaWG,
	"placebo":   newPlacebo,
}

// Paths are the files the gate works with.
type Paths struct {
	Config     string // of the gate
	XrayConfig string // as the panel wrote it
	XrayRun    string // without ended access, for the start of Xray
	Xray       string // the program
	API        string // the socket that controls Xray
	State      string // the gate writes here what it has read
	Taken      string // and here who has asked for a list
}

// Read reads the config of the gate.
func Read(path string) (gateconfig.Config, string, error) {
	var c gateconfig.Config
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &c)
	}
	sum := sha256.Sum256(data)
	return c, hex.EncodeToString(sum[:]), err
}

func open(c gateconfig.Config, l *lists) ([]server, error) {
	var out []server
	for _, e := range c.Entries {
		name, _ := e.Settings["protocol"].(string)
		start := protocols[name]
		if start == nil {
			return nil, fmt.Errorf("%s: unknown protocol %q", e.ID, name)
		}
		s, err := start(e, c, l)
		if err == nil {
			err = s.access(e.Users, c.Ends)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.ID, err)
		}
		out = append(out, s)
	}
	for _, x := range c.Links {
		s, err := newLink(x)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	for _, x := range c.Shared {
		if x.Rest != "" { // otherwise an entry of the gate stands there
			out = append(out, frontServer{x})
		}
	}
	return out, nil
}

// Check tells if the gate would start with this config.
func Check(path string) error {
	c, _, err := Read(path)
	if err == nil {
		_, err = open(c, newLists(c, ""))
	}
	return err
}

// Run serves until the context ends. Reload asks to read the lists of profiles again.
func Run(ctx context.Context, p Paths, reload <-chan os.Signal) error {
	c, sum, err := Read(p.Config)
	if err != nil {
		return err
	}
	l := newLists(c, p.Taken)
	servers, err := open(c, l)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	errs := make(chan error, len(servers))
	var wait sync.WaitGroup
	for _, s := range servers {
		wait.Go(func() { errs <- s.serve(ctx) })
	}
	defer func() {
		cancel()
		// The kernel tells clients that a connection of TCP is over. Over UDP the entries do it, otherwise phones would
		// wait for seconds after every restart.
		closed := make(chan struct{})
		go func() { wait.Wait(); close(closed) }()
		select {
		case <-closed:
		case <-time.After(leaveWithin):
		}
	}()
	p.say(sum)
	// Whose time has come while Xray was running. Those who came too late are already left out at its start.
	next := time.NewTimer(0)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-errs:
			if ctx.Err() != nil {
				return nil
			}
			return errors.Join(errors.New("an entry has stopped"), err)
		case <-reload:
			fresh, sum, err := Read(p.Config)
			if err == nil {
				err = replace(servers, c, fresh)
			}
			if err != nil {
				log.Println("the old lists stay:", err)
				continue
			}
			c = fresh
			l.set(c)
			p.say(sum)
			next.Reset(0)
		case <-next.C:
			wait, err := p.end(ctx, c, time.Now())
			if err != nil {
				log.Println("Xray does not answer, access that has ended may still work:", err)
				wait = 10 * time.Second
			}
			next.Reset(wait)
		}
	}
}

// say writes which config is in use, so that applying can wait for it.
func (p Paths) say(sum string) {
	if err := replaceFile(p.State, []byte(sum+"\n")); err != nil {
		log.Println(err)
	}
}

// replaceFile never leaves a half of a file.
func replaceFile(path string, data []byte) error {
	if err := os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

func replace(servers []server, was, now gateconfig.Config) error {
	a, b := was, now
	a.Entries, b.Entries, a.Ends, b.Ends, a.Lists, b.Lists = bare(was.Entries), bare(now.Entries), nil, nil, nil, nil
	if !reflect.DeepEqual(a, b) {
		return errors.New("more than the lists has changed, a restart is needed")
	}
	for i, s := range servers[:min(len(servers), len(now.Entries))] { // links and shared ports come after the entries
		if err := s.access(now.Entries[i].Users, now.Ends); err != nil {
			return err
		}
	}
	return nil
}

func bare(entries []gateconfig.Entry) []gateconfig.Entry {
	out := []gateconfig.Entry{}
	for _, e := range entries {
		e.Users = nil
		out = append(out, e)
	}
	return out
}

// end takes ended access away from the running Xray and returns when to look again. The clock of
// a machine may jump, so it never waits for long.
func (p Paths) end(ctx context.Context, c gateconfig.Config, now time.Time) (time.Duration, error) {
	const usual = time.Minute
	if len(c.Ends) == 0 {
		return usual, nil
	}
	wait, ended := usual, false
	for _, at := range c.Ends {
		if left := at.Sub(now); left > 0 {
			wait = min(wait, left)
		} else {
			ended = true
		}
	}
	if !ended {
		return wait, nil
	}
	_, err := Sync(ctx, p, now)
	return max(wait, time.Second), err
}

// StartConfig prepares the start of Xray: its config without those whose access has ended and no sockets of
// an Xray that was killed, which a new one would stumble over.
func StartConfig(p Paths, now time.Time) error {
	c, _, err := Read(p.Config)
	if err != nil {
		return err
	}
	config, err := readXray(p.XrayConfig)
	if err != nil {
		return err
	}
	for _, in := range config.inbounds() {
		in.keep(func(u user) bool { return !ended(c.Ends, u.name(), now) })
	}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.XrayRun), 0o700); err != nil {
		return err
	}
	sockets := []string{p.API, c.Xray}
	for _, x := range c.Shared {
		sockets = slices.AppendSeq(sockets, maps.Values(x.Names))
	}
	for _, socket := range sockets {
		if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.WriteFile(p.XrayRun, data, 0o600)
}

func ended(ends map[string]time.Time, name string, now time.Time) bool {
	at, ok := ends[name]
	return ok && !now.Before(at)
}
