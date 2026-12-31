package node

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/remote"
)

// State is what a node looks like now.
type State struct {
	OS          string // for people
	System      string // debian, ubuntu
	Release     string // 12, 24.04
	Arch        string // as uname names it
	Clock       time.Duration
	Systemd     bool
	Congestion  string // bbr is the good one
	Firewall    string // ufw or firewalld, empty when none of them is on
	Units       map[string]Unit
	Files       map[string]string // sha256 by path, "-" when there is none
	Listeners   []Listener
	List        *List  // nil when Hopium was never here
	Description []byte // that was applied last

	// Asked tells when apps have taken the list, by the id of a profile and the number of a phone.
	Asked map[string]map[string]gateconfig.Taken

	open []string // what the firewall lets through, as it writes it
}

// Unit is a service of Hopium.
type Unit struct {
	Active bool
	PID    string
}

// Listener is a program that has a port.
type Listener struct {
	Port
	Address string
	Program string
	pids    []string
}

// Paths of the files that Hopium has on a node.
var paths = []string{xrayBinary, gateBinary, unitDir + xrayUnit, unitDir + gateUnit, xrayConfig, gateConfig, listFile, description}

// Look reads the state of a node and changes nothing.
func Look(ctx context.Context, m remote.Machine) (*State, error) {
	out, err := run(ctx, m, "look", append([]string{listFile, manifest}, paths...)...)
	if err != nil {
		return nil, err
	}
	return parseState(out, time.Now()), nil
}

// run runs one of our scripts. It gets its own name first, so that a made-up machine knows what it is asked.
func run(ctx context.Context, m remote.Machine, name string, args ...string) (string, error) {
	text, err := files.ReadFile("files/" + name + ".sh")
	if err != nil {
		return "", err
	}
	return m.Run(ctx, strings.Join(append([]string{"bash -s --", name}, args...), " "), bytes.NewReader(text), nil)
}

func parseState(text string, now time.Time) *State {
	s := &State{Units: map[string]Unit{}, Files: map[string]string{}}
	for line := range strings.Lines(text) {
		kind, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		words := strings.Fields(rest)
		switch {
		case kind == "OS":
			s.OS = rest
		case kind == "SYSTEM" && len(words) == 2:
			s.System, s.Release = words[0], words[1]
		case kind == "ARCH":
			s.Arch = rest
		case kind == "TIME":
			if n, err := strconv.ParseInt(rest, 10, 64); err == nil {
				s.Clock = time.Unix(n, 0).Sub(now)
			}
		case kind == "SYSTEMD":
			s.Systemd = true
		case kind == "BBR":
			s.Congestion = rest
		case kind == "FIREWALL":
			s.Firewall = rest
		case kind == "OPEN":
			s.open = append(s.open, rest)
		case kind == "UNIT" && len(words) == 3:
			s.Units[words[0]] = Unit{words[1] == "active", words[2]}
		case kind == "FILE" && len(words) == 2:
			s.Files[words[1]] = words[0]
		case kind == "LIST":
			var l List
			if data, err := base64.StdEncoding.DecodeString(rest); err == nil && json.Unmarshal(data, &l) == nil {
				s.List = &l
			}
		case kind == "TAKEN":
			if data, err := base64.StdEncoding.DecodeString(rest); err == nil {
				_ = json.Unmarshal(data, &s.Asked)
			}
		case kind == "DESCRIPTION":
			s.Description, _ = base64.StdEncoding.DecodeString(rest)
			if z, err := gzip.NewReader(bytes.NewReader(s.Description)); err == nil { // long lists are in it too
				if text, err := io.ReadAll(z); err == nil {
					s.Description = text
				}
			}
		case kind == "LISTEN" && len(words) >= 3:
			s.Listeners = append(s.Listeners, parseListener(words))
		}
	}
	return s
}

// parseListener reads: tcp 443 0.0.0.0:443 users:(("nginx",pid=12,fd=6),("nginx",pid=13,fd=6))
func parseListener(words []string) Listener {
	l := Listener{Address: words[2]}
	l.Network = words[0]
	l.Port.Port, _ = strconv.Atoi(words[1])
	if len(words) > 3 {
		if _, after, ok := strings.Cut(words[3], `"`); ok {
			l.Program, _, _ = strings.Cut(after, `"`)
		}
		for _, part := range strings.Split(words[3], ",") {
			if pid, ok := strings.CutPrefix(part, "pid="); ok {
				l.pids = append(l.pids, pid)
			}
		}
	}
	return l
}

// Taken returns the foreign program that has a port, or nil.
func (s *State) Taken(p Port) *Listener {
	for i, l := range s.Listeners {
		if l.Port != p {
			continue
		}
		ours := false
		for _, u := range s.Units {
			ours = ours || slices.Contains(l.pids, u.PID)
		}
		if !ours {
			return &s.Listeners[i]
		}
	}
	return nil
}

// Blocked returns the ports that the firewall of the node keeps closed.
func (s *State) Blocked(ports []Port) []Port {
	if s.Firewall == "" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(ports), func(p Port) bool {
		return slices.ContainsFunc(s.open, func(rule string) bool { return lets(rule, p) })
	})
}

// lets reads a rule: 443, 443/tcp, 80,443/tcp, 1000:2000/udp, 1000-2000/udp or Anywhere.
func lets(rule string, p Port) bool {
	numbers, network, given := strings.Cut(rule, "/")
	if given && network != p.Network {
		return false
	}
	for part := range strings.SplitSeq(numbers, ",") {
		low, high, isRange := strings.Cut(strings.Replace(part, ":", "-", 1), "-")
		if !isRange {
			high = low
		}
		a, err1 := strconv.Atoi(low)
		b, err2 := strconv.Atoi(high)
		if part == "Anywhere" || err1 == nil && err2 == nil && a <= p.Port && p.Port <= b {
			return true
		}
	}
	return false
}

// Tested tells if Hopium was tried on this system.
func (s *State) Tested() bool {
	major, _, _ := strings.Cut(s.Release, ".")
	n, _ := strconv.Atoi(major)
	return s.System == "debian" && n >= 12 || s.System == "ubuntu" && n >= 22
}
