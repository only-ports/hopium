package fleet

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Fine are settings of Xray that have no field of their own. They are laid over what Hopium has made: a named field
// changes, null removes it, a list is replaced as a whole. The names are those of Xray.
type Fine map[string]any

// What may be set. Xray says nothing about a name that it does not know, so everything else is a mistake here. Routes,
// access and counting rest on the fields that are missing.
var (
	fineNode = paths(
		"log.loglevel", "log.dnsLog", "log.maskAddress",
		"dns.servers", "dns.hosts", "dns.queryStrategy", "dns.clientIp", "dns.disableCache", "dns.serveStale", "dns.serveExpiredTTL",
		"dns.disableFallback", "dns.disableFallbackIfMatch", "dns.enableParallelQuery", "dns.useSystemHosts",
		"policy.levels.0.connIdle", "policy.levels.0.bufferSize", "policy.levels.0.handshake", "policy.levels.0.uplinkOnly", "policy.levels.0.downlinkOnly",
		"routing.domainStrategy",
	)
	fineEntry = paths(
		"streamSettings.sockopt.tcpKeepAliveIdle", "streamSettings.sockopt.tcpKeepAliveInterval", "streamSettings.sockopt.tcpUserTimeout",
		"streamSettings.sockopt.tcpCongestion", "streamSettings.sockopt.tcpFastOpen", "streamSettings.sockopt.tcpMaxSeg", "streamSettings.sockopt.tcpMptcp",
		"streamSettings.sockopt.tcpWindowClamp", "streamSettings.sockopt.v6only", "streamSettings.sockopt.mark",
		"streamSettings.xhttpSettings.noSSEHeader", "streamSettings.xhttpSettings.xPaddingBytes", "streamSettings.xhttpSettings.scMaxBufferedPosts",
		"streamSettings.xhttpSettings.scMaxEachPostBytes", "streamSettings.xhttpSettings.scStreamUpServerSecs", "streamSettings.xhttpSettings.serverMaxHeaderBytes",
		"streamSettings.realitySettings.limitFallbackUpload", "streamSettings.realitySettings.limitFallbackDownload",
		"streamSettings.realitySettings.maxTimeDiff", "streamSettings.realitySettings.minClientVer", "streamSettings.realitySettings.maxClientVer",
	)
)

// FineFields returns the names that a server and an entry can have, for people who type them.
func FineFields() (server, entry []string) { return sortedKeys(fineNode), sortedKeys(fineEntry) }

func paths(list ...string) map[string]bool {
	out := map[string]bool{}
	for _, p := range list {
		out[p] = true
	}
	return out
}

func (r *reader) fine(to *Fine, known map[string]bool) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.MappingNode {
			r.bad(n, "file-not-fields")
			return
		}
		*to = r.fields(n, "", known).(map[string]any)
	}
}

// fields reads what is allowed. Below an allowed path everything belongs to it.
func (r *reader) fields(n *yaml.Node, at string, known map[string]bool) any {
	if known[at] {
		return plainValue(n)
	}
	if n.Kind != yaml.MappingNode {
		r.bad(n, "fine-unknown", "field", at, "near", near(at, known))
		return nil
	}
	out := map[string]any{}
	for i := 0; i < len(n.Content); i += 2 {
		path := strings.TrimPrefix(at+"."+n.Content[i].Value, ".")
		if !known[path] && !slices.ContainsFunc(sortedKeys(known), func(k string) bool { return strings.HasPrefix(k, path+".") }) {
			r.at(n.Content[i].Line, "fine-unknown", "field", path, "near", near(at, known))
			continue
		}
		out[n.Content[i].Value] = r.fields(n.Content[i+1], path, known)
	}
	return out
}

// near returns what could stand at a place.
func near(at string, known map[string]bool) string {
	var out []string
	for _, k := range sortedKeys(known) {
		rest, ok := strings.CutPrefix(k, at+".")
		if at == "" {
			rest, ok = k, true
		}
		word, _, _ := strings.Cut(rest, ".")
		if ok && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	return strings.Join(out, ", ")
}

func plainValue(n *yaml.Node) any {
	switch n.Kind {
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i < len(n.Content); i += 2 {
			out[n.Content[i].Value] = plainValue(n.Content[i+1])
		}
		return out
	case yaml.SequenceNode:
		out := []any{}
		for _, c := range n.Content {
			out = append(out, plainValue(c))
		}
		return out
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return n.Value
	}
	return v
}

// Over lays the settings over a config.
func (f Fine) Over(config map[string]any) { lay(config, f) }

func lay(to map[string]any, from map[string]any) {
	for name, v := range from {
		inner, ok := v.(map[string]any)
		switch {
		case v == nil:
			delete(to, name)
		case !ok:
			to[name] = v
		default:
			under, ok := to[name].(map[string]any)
			if !ok {
				under = map[string]any{}
				to[name] = under
			}
			lay(under, inner)
		}
	}
}

// FineText returns the settings at a path of the file as they are written there, or nothing.
func (e *Editor) FineText(path ...string) string {
	n := e.node(path...)
	if n == nil || empty(n) {
		return ""
	}
	out, err := yaml.Dump(n, yaml.WithIndent(2))
	if err != nil {
		return ""
	}
	return string(out)
}

// SetFine writes settings that somebody has typed.
func (e *Editor) SetFine(text string, path ...string) error {
	if strings.TrimSpace(text) == "" {
		e.Delete(path...)
		return nil
	}
	n, err := tree("", []byte(text))
	if err != nil {
		return err
	}
	e.set(n, path...)
	return nil
}
