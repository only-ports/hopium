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

// Traffic returns how many bytes profiles have sent and received since Xray has started, by their ids.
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
		id, _, _ := strings.Cut(name, "|")
		sum[id] += s.Value
	}
	return sum, nil
}
