package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// xrayFile is a config of Xray. The gate knows only where the people are in it.
type xrayFile map[string]any

type inbound map[string]any

type user map[string]any

func readXray(path string) (xrayFile, error) {
	var x xrayFile
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &x)
	}
	return x, err
}

// inbounds returns those that have people.
func (x xrayFile) inbounds() []inbound {
	var out []inbound
	list, _ := x["inbounds"].([]any)
	for _, i := range list {
		in, _ := i.(map[string]any)
		if settings, _ := in["settings"].(map[string]any); settings != nil {
			if _, ok := settings["clients"].([]any); ok {
				out = append(out, in)
			}
		}
	}
	return out
}

func (in inbound) tag() string { s, _ := in["tag"].(string); return s }

func (in inbound) users() []user {
	var out []user
	for _, c := range in["settings"].(map[string]any)["clients"].([]any) {
		if u, ok := c.(map[string]any); ok {
			out = append(out, u)
		}
	}
	return out
}

func (in inbound) keep(match func(user) bool) {
	out := []any{}
	for _, u := range in.users() {
		if match(u) {
			out = append(out, map[string]any(u))
		}
	}
	in["settings"].(map[string]any)["clients"] = out
}

func (u user) name() string { s, _ := u["email"].(string); return s }

// same tells if the running Xray knows the user with the same keys and settings.
func (u user) same(account map[string]any) bool {
	for name, v := range u {
		if name != "email" && name != "level" && account[name] != v {
			return false
		}
	}
	return true
}

// Sync makes the running Xray know exactly the people of its config whose access has not ended. Nobody else
// notices. It returns how many have changed.
func Sync(ctx context.Context, p Paths, now time.Time) (int, error) {
	c, _, err := Read(p.Config)
	if err != nil {
		return 0, err
	}
	x, err := readXray(p.XrayConfig)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, in := range x.inbounds() {
		in.keep(func(u user) bool { return !ended(c.Ends, u.name(), now) })
		n, err := p.syncInbound(ctx, in)
		if err != nil {
			return changed, fmt.Errorf("%s: %w", in.tag(), err)
		}
		changed += n
	}
	return changed, nil
}

func (p Paths) syncInbound(ctx context.Context, in inbound) (int, error) {
	gone, fresh, err := p.compare(ctx, in)
	if err != nil || len(gone)+len(fresh) == 0 {
		return 0, err
	}
	// Xray says that all is well even when it is not, so the answers are only kept for the message.
	said := ""
	if len(gone) > 0 {
		out, err := p.api(ctx, "rmu", nil, append([]string{"-tag=" + in.tag()}, gone...)...)
		if err != nil {
			return 0, err
		}
		said += out
	}
	if len(fresh) > 0 {
		in.keep(func(u user) bool { return slices.Contains(fresh, u.name()) })
		settings := in["settings"]
		data, err := json.Marshal(map[string]any{"inbounds": []any{map[string]any{"tag": in.tag(), "port": 1,
			"protocol": in["protocol"], "settings": settings}}})
		if err != nil {
			return 0, err
		}
		out, err := p.api(ctx, "adu", data, "stdin:")
		if err != nil {
			return 0, err
		}
		said += out
	}
	now, err := p.known(ctx, in.tag())
	if err != nil {
		return 0, err
	}
	for _, u := range in.users() {
		if slices.Contains(fresh, u.name()) && !u.same(now[u.name()]) {
			return 0, errors.New("Xray did not take a profile: " + strings.TrimSpace(said))
		}
	}
	for _, name := range gone {
		if _, still := now[name]; still && !slices.Contains(fresh, name) {
			return 0, errors.New("Xray did not let a profile go: " + strings.TrimSpace(said))
		}
	}
	changed := map[string]bool{}
	for _, name := range append(gone, fresh...) {
		changed[name] = true
	}
	return len(changed), nil
}

// compare returns names to remove from the running Xray and names to add. A profile with new keys is in both.
func (p Paths) compare(ctx context.Context, in inbound) (gone, fresh []string, err error) {
	now, err := p.known(ctx, in.tag())
	if err != nil {
		return nil, nil, err
	}
	wanted := map[string]bool{}
	for _, u := range in.users() {
		wanted[u.name()] = true
		if account, ok := now[u.name()]; !ok {
			fresh = append(fresh, u.name())
		} else if !u.same(account) {
			gone, fresh = append(gone, u.name()), append(fresh, u.name())
		}
	}
	for name := range now {
		if !wanted[name] {
			gone = append(gone, name)
		}
	}
	return gone, fresh, nil
}

// known asks the running Xray who may use an inbound.
func (p Paths) known(ctx context.Context, tag string) (map[string]map[string]any, error) {
	out, err := p.api(ctx, "inbounduser", nil, "-tag="+tag)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Users []struct {
			Email   string         `json:"email"`
			Account map[string]any `json:"account"`
		} `json:"users"`
	}
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		return nil, fmt.Errorf("Xray said: %s", strings.TrimSpace(out))
	}
	known := map[string]map[string]any{}
	for _, u := range answer.Users {
		known[u.Email] = u.Account
	}
	return known, nil
}

func (p Paths) api(ctx context.Context, command string, stdin []byte, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.Xray, append([]string{"api", command, "--server=unix:" + p.API}, args...)...)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", errors.New(strings.TrimSpace(errOut.String() + out.String() + " " + err.Error()))
	}
	return out.String(), nil
}
