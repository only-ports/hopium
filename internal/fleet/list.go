package fleet

import (
	"bytes"
	"net/netip"
	"slices"
	"strings"
)

// MaxList is how long a list from a file or the network may be, in bytes.
const MaxList = 4 << 20

// ParseList reads sites and addresses, one in a line. It takes plain lists, lists for a hosts file and simple lines
// of ad blockers. What it does not understand is left out and counted.
func ParseList(data []byte) (sites, addresses []string, strange int) {
	seen := map[string]bool{}
	for line := range bytes.Lines(data) {
		s := strings.TrimSpace(string(line))
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "!") || strings.HasPrefix(s, "[") {
			continue
		}
		s, _, _ = strings.Cut(s, " #")
		words := strings.Fields(s)
		if len(words) == 2 { // 0.0.0.0 example.org
			if _, err := netip.ParseAddr(words[0]); err == nil {
				words = words[1:]
			}
		}
		if len(words) != 1 {
			strange++
			continue
		}
		s = words[0]
		if inner, ok := strings.CutPrefix(s, "||"); ok {
			s = strings.TrimSuffix(inner, "^")
		}
		s = strings.TrimPrefix(strings.TrimPrefix(s, "*."), ".")
		if seen[s] {
			continue
		}
		seen[s] = true
		switch {
		case IsNetwork(s):
			addresses = append(addresses, s)
		case IsSite(s):
			sites = append(sites, s)
		default:
			strange++
		}
	}
	return sites, addresses, strange
}

// Fill returns a description with the long lists inside, so that it needs no other file. Only filters that some rule
// looks at are filled.
func Fill(data []byte, read func(*Filter) ([]byte, error)) ([]byte, error) {
	f, err := Parse("filled", data)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, r := range f.Routes {
		for _, x := range f.Rules(r) {
			used[x.Filter] = true
		}
	}
	var e *Editor
	for _, x := range f.Filters {
		if !used[x.ID] || x.File == "" && x.URL == "" {
			continue
		}
		list, err := read(x)
		if err != nil {
			return nil, err
		}
		if e == nil {
			if e, err = EditBytes("filled", data); err != nil {
				return nil, err
			}
		}
		sites, addresses, _ := ParseList(list)
		for name, both := range map[string][2][]string{"sites": {x.Sites, sites}, "addresses": {x.Addresses, addresses}} {
			if all := joined(both[0], both[1]); len(all) > 0 {
				e.Set(all, "filters", x.ID, name)
			}
		}
	}
	if e == nil {
		return data, nil
	}
	return e.Bytes()
}

func joined(a, b []string) []string {
	seen := map[string]bool{}
	return slices.DeleteFunc(slices.Concat(a, b), func(s string) bool {
		was := seen[s]
		seen[s] = true
		return was
	})
}
