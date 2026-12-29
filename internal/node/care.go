package node

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/only-ports/hopium/internal/remote"
)

// String is how firewalls write a port.
func (p Port) String() string { return fmt.Sprint(p.Port, "/", p.Network) }

// TurnOnBBR makes far connections faster. It returns the way of sending that is on afterwards.
func TurnOnBBR(ctx context.Context, m remote.Machine) (string, error) {
	out, err := run(ctx, m, "bbr")
	return strings.TrimSpace(out), err
}

// OpenPorts lets ports through the firewall of a node.
func OpenPorts(ctx context.Context, m remote.Machine, ports []Port) error {
	var args []string
	for _, p := range ports {
		args = append(args, p.String())
	}
	_, err := run(ctx, m, "firewall", args...)
	return err
}

// Traffic returns how many bytes went through since Xray has started: by the names of clients like "anna|home", and by
// "link:" with the id of a node that has sent them here.
func Traffic(ctx context.Context, m remote.Machine) (map[string]int64, error) {
	out, err := run(ctx, m, "traffic", xrayBinary, apiSocket)
	if err != nil {
		return nil, err
	}
	return parseTraffic(out)
}

func parseTraffic(text string) (map[string]int64, error) {
	var x struct {
		Stat []struct {
			Name  string
			Value int64
		}
	}
	if err := json.Unmarshal([]byte(text), &x); err != nil {
		return nil, err
	}
	sum := map[string]int64{}
	for _, s := range x.Stat { // user>>>anna-7k3f|home>>>traffic>>>uplink
		name, _ := strings.CutPrefix(s.Name, "user>>>")
		name, _, _ = strings.Cut(name, ">>>traffic")
		if strings.HasPrefix(name, linkPrefix) {
			if name == checkName {
				continue // the panel itself
			}
			name, _, _ = strings.Cut(name, ">") // several ways of one node are one link
		}
		sum[name] += s.Value
	}
	return sum, nil
}

// UsedBy returns the bytes of one profile.
func UsedBy(counters map[string]int64, profile string) int64 {
	var sum int64
	for name, n := range counters {
		if strings.HasPrefix(name, profile+"|") {
			sum += n
		}
	}
	return sum
}
