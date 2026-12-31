// Package module reads protocols. A protocol is a folder with a description and templates,
// so that a new one needs no change in the program.
package module

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"go.yaml.in/yaml/v4"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/problem"
)

// Programs that can serve an entry.
const (
	Xray = "xray"
	Gate = "gate"
)

// Module is a protocol.
type Module struct {
	ID      string           `yaml:"-"`
	Version int              `yaml:"version"`
	Title   string           `yaml:"title"`
	About   string           `yaml:"about"`
	Runs    string           `yaml:"runs"`    // Xray or Gate
	Network string           `yaml:"network"` // tcp or udp
	Also    Also             `yaml:"also"`
	Port    int              `yaml:"port"`    // the usual one
	Names   []string         `yaml:"names"`   // fields with the site that clients name in TLS, the first one that is set counts
	Edition int              `yaml:"edition"` // of the protocol itself, a new one needs new apps
	Links   int              `yaml:"links"`   // whether other nodes can come in through it, the highest is taken first
	Phones  int              `yaml:"phones"`  // how many keys a profile gets when every phone needs its own, and a file with it
	Apps    []string         `yaml:"apps"`
	Fields  map[string]Field `yaml:"fields"`
	Keys    struct {
		Entry   map[string]string `yaml:"entry"` // name: kind, see package keys
		Profile map[string]string `yaml:"profile"`
	} `yaml:"keys"`

	entry, profile, link, outbound *template.Template
}

// Also is a second network on the same port number, like HTTP/3 next to HTTPS. An entry works without it too, so it
// gives way when the port belongs to another entry there.
type Also struct {
	Network string `yaml:"network"`
	Field   string `yaml:"field"` // a flag that turns it off
}

// Field is a setting of an entry that a module asks for.
type Field struct {
	Type     string   `yaml:"type"` // text, site, number, flag or choice
	Options  []string `yaml:"options"`
	Default  string   `yaml:"default"`
	Hint     string   `yaml:"hint"`
	Advanced bool     `yaml:"advanced"`
	Optional bool     `yaml:"optional"`
	Checked  *bool    `yaml:"checked"` // a site is opened from the node before applying, unless this is false
}

const formatVersion = 1

// Set is the known modules by id.
type Set map[string]*Module

// Load reads every folder of a file system.
func Load(from fs.FS) (Set, error) {
	dirs, err := fs.ReadDir(from, ".")
	if err != nil {
		return nil, err
	}
	out := Set{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		m, err := read(from, d.Name())
		if err != nil {
			return nil, problem.New("module-broken", "module", d.Name(), "detail", err)
		}
		out[m.ID] = m
	}
	return out, nil
}

var functions = template.FuncMap{
	"json": func(v any) (string, error) {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		err := e.Encode(v)
		return strings.TrimSpace(b.String()), err
	},
	"number": number,
	"query":  url.QueryEscape,
	"path":   url.PathEscape,
}

// number takes a number from low to high out of a key of the kind hex, by the place of a byte in it.
func number(key string, place, low, high int) (int, error) {
	b, err := hex.DecodeString(key)
	if err != nil || place < 0 || place >= len(b) || high < low {
		return 0, errors.New("number needs a key of the kind hex, a place from 0 to 7 and two borders")
	}
	return low + int(b[place])%(high-low+1), nil
}

func read(from fs.FS, id string) (*Module, error) {
	data, err := fs.ReadFile(from, id+"/module.yaml")
	if err != nil {
		return nil, err
	}
	m := &Module{ID: id}
	if err := yaml.Load(data, m, yaml.WithKnownFields()); err != nil {
		return nil, err
	}
	switch {
	case m.Version != formatVersion:
		return nil, fmt.Errorf("format %d, this program knows %d", m.Version, formatVersion)
	case m.Runs != Xray && m.Runs != Gate:
		return nil, errors.New("runs has to be xray or gate, programs of other people are not supported yet")
	case m.Network != "tcp" && m.Network != "udp":
		return nil, errors.New("network has to be tcp or udp")
	case m.Also != Also{} && (m.Also.Network != "tcp" && m.Also.Network != "udp" || m.Also.Network == m.Network || m.Fields[m.Also.Field].Type != "flag"):
		return nil, errors.New("also has to name the other network and a field of the type flag")
	case m.Phones < 0 || m.Phones > keys.MaxPhone:
		return nil, fmt.Errorf("phones has to be from 1 to %d, or nothing", keys.MaxPhone)
	}
	for _, name := range m.Names {
		if kind := m.Fields[name].Type; m.Network != "tcp" || kind != "site" && kind != "domain" {
			return nil, errors.New("names has to list fields with a site, and the network has to be tcp")
		}
	}
	for name, f := range m.Fields {
		if slices.Contains(fleet.EntryFields, name) {
			return nil, fmt.Errorf("the field %s belongs to every entry", name)
		}
		if f.Default != "" && f.check(f.Default) != nil {
			return nil, fmt.Errorf("the default of %s does not fit", name)
		}
	}
	parts := map[string]**template.Template{"entry.json": &m.entry, "profile.json": &m.profile, "link.txt": &m.link}
	if m.Links > 0 && m.Runs == Xray { // the gate connects by the same link as an app
		parts["outbound.json"] = &m.outbound
	}
	for name, to := range parts {
		text, err := fs.ReadFile(from, id+"/"+name)
		if err != nil {
			return nil, err
		}
		if *to, err = template.New(name).Funcs(functions).Option("missingkey=error").Parse(string(text)); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// Plain returns a value the way a person would write it into the file.
func (f Field) Plain(value string) any {
	if f.Type == "flag" && (value == "true" || value == "false") {
		return value == "true"
	}
	return value
}

func (f Field) check(s string) error {
	ok := true
	if s == "" && f.Optional {
		return nil
	}
	switch f.Type {
	case "site", "domain":
		ok = fleet.IsHost(s) && net.ParseIP(s) == nil
	case "choice":
		ok = slices.Contains(f.Options, s)
	case "number":
		_, err := strconv.Atoi(s)
		ok = err == nil
	case "flag":
		ok = s == "true" || s == "false"
	case "text":
		ok = !strings.ContainsFunc(s, unicode.IsControl)
	default:
		return fmt.Errorf("unknown type %q", f.Type)
	}
	if !ok {
		return errors.New(f.Hint)
	}
	return nil
}

// Check compares the entries of a fleet with their protocols.
func (s Set) Check(f *fleet.Fleet) error {
	var out problem.List
	for _, n := range f.Nodes {
		ports := map[string][]*fleet.Entry{}
		for _, e := range n.Entries {
			m := s[e.Protocol]
			if m == nil {
				out = append(out, f.Problem(e.Line, "entry-protocol", "entry", e.Title(), "protocol", e.Protocol, "known", list(s)))
				continue
			}
			for name, v := range e.Fields {
				field, ok := m.Fields[name]
				if !ok {
					known := append(slices.Clone(fleet.EntryFields), slices.Collect(maps.Keys(m.Fields))...)
					slices.Sort(known)
					out = append(out, f.Problem(v.Line, "entry-field", "entry", e.Title(), "protocol", m.Title, "field", name, "known", strings.Join(known, ", ")))
				} else if field.check(v.Text) != nil {
					out = append(out, f.Problem(v.Line, "entry-field-wrong", "entry", e.Title(), "field", name, "hint", field.what()))
				}
			}
			for _, name := range slices.Sorted(maps.Keys(m.Fields)) {
				if _, ok := e.Fields[name]; !ok && m.Fields[name].Default == "" && !m.Fields[name].Optional {
					out = append(out, f.Problem(e.Line, "entry-field-missing", "entry", e.Title(), "protocol", m.Title, "field", name, "hint", m.Fields[name].what()))
				}
			}
			if len(e.Fine) > 0 && m.Runs != Xray {
				out = append(out, f.Problem(e.Line, "fine-not-xray", "entry", e.Title(), "protocol", m.Title))
			}
			if e.Off {
				continue
			}
			if v := e.Fields["domain"]; v.Text != "" && e.Port != 443 && m.Fields["domain"].Type == "domain" {
				out = append(out, f.Problem(v.Line, "entry-domain-port", "entry", e.Title()))
			}
			port := fmt.Sprint(e.Port, "/", m.Network)
			for _, other := range ports[port] {
				if !m.Shares(s[other.Protocol]) {
					out = append(out, f.Problem(e.Line, "entry-port-taken", "entry", e.Title(), "port", e.Port, "network", m.Network, "other", other.Title()))
				} else if name := s.Name(e); name == s.Name(other) {
					out = append(out, f.Problem(e.Line, "entry-name-taken", "entry", e.Title(), "port", e.Port, "name", name, "other", other.Title()))
				}
			}
			ports[port] = append(ports[port], e)
		}
	}
	for _, n := range f.Nodes {
		if from := f.Arrivals(n); len(from) > 0 && s.Linking(n) == nil {
			out = append(out, f.Problem(n.Line, "node-no-link", "node", n.Title(), "from", from[0].From.Title(), "protocols", s.linking()))
		}
	}
	return out.Err()
}

// Shares tells if entries of two protocols can stand on one port of TCP. The gate looks at the site that a client names
// in TLS and passes it on. It has only one entry of its own on a port.
func (m *Module) Shares(other *Module) bool {
	return len(m.Names) > 0 && len(other.Names) > 0 && (m.Runs != Gate || other.Runs != Gate)
}

// Name is the site that clients of an entry name in TLS, or nothing.
func (s Set) Name(e *fleet.Entry) string {
	m := s[e.Protocol]
	for _, name := range m.Names {
		text := m.Fields[name].Default
		if v, ok := e.Fields[name]; ok {
			text = v.Text
		}
		if text != "" {
			return strings.ToLower(text)
		}
	}
	return ""
}

// Rival returns the active entry of a node that keeps e from its second network, or nil.
func (s Set) Rival(n *fleet.Node, e *fleet.Entry) *fleet.Entry {
	for _, x := range n.Active() {
		if x != e && x.Port == e.Port && s[e.Protocol].Also.Network != "" && s[x.Protocol].Network == s[e.Protocol].Also.Network {
			return x
		}
	}
	return nil
}

// Linking returns the entry that other nodes come in through, or nil.
func (s Set) Linking(n *fleet.Node) *fleet.Entry {
	var best *fleet.Entry
	for _, e := range n.Active() {
		m := s[e.Protocol]
		if m == nil || m.Links == 0 {
			continue
		}
		if best == nil || e.Links && !best.Links || e.Links == best.Links && m.Links > s[best.Protocol].Links {
			best = e
		}
	}
	return best
}

func (s Set) linking() string {
	var out []string
	for _, id := range slices.Sorted(maps.Keys(s)) {
		if s[id].Links > 0 {
			out = append(out, s[id].Title)
		}
	}
	return strings.Join(out, ", ")
}

func (f Field) what() string {
	if len(f.Options) > 0 {
		return f.Hint + ", one of " + strings.Join(f.Options, ", ")
	}
	return f.Hint
}

func list(s Set) string { return strings.Join(slices.Sorted(maps.Keys(s)), ", ") }

// Entry is an entry of a node together with its protocol, keys and settings.
type Entry struct {
	*fleet.Entry
	Module *Module
	Fields map[string]string
	Also   bool // the second network of the protocol is on

	node *fleet.Node
	seed keys.Seed
	keys map[string]any
}

// Bind prepares an entry that has passed Check.
func (s Set) Bind(seed keys.Seed, n *fleet.Node, e *fleet.Entry) (*Entry, error) {
	m := s[e.Protocol]
	out := &Entry{Entry: e, Module: m, Fields: map[string]string{}, node: n, seed: seed}
	for name, f := range m.Fields {
		out.Fields[name] = f.Default
		if v, ok := e.Fields[name]; ok {
			out.Fields[name] = v.Text
		}
	}
	out.Also = m.Also.Network != "" && out.Fields[m.Also.Field] == "true" && s.Rival(n, e) == nil
	var err error
	out.keys, err = makeKeys(seed.Entry(n.ID, e.ID, e.Revision), m.Keys.Entry)
	return out, err
}

func makeKeys(from keys.Scope, wanted map[string]string) (map[string]any, error) {
	out := map[string]any{}
	for name, kind := range wanted {
		parts, err := from.Make(kind, name)
		if err != nil {
			return nil, err
		}
		if one, ok := parts[""]; ok {
			out[name] = one
		} else {
			out[name] = parts
		}
	}
	return out, nil
}

// Settings tells the fields in one line, without the one of the second network.
func (e *Entry) Settings() string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(e.Fields)) {
		if e.Fields[name] == "" && e.Module.Fields[name].Optional || name == e.Module.Also.Field {
			continue
		}
		out = append(out, name+"="+e.Fields[name])
	}
	return strings.Join(out, " ")
}

// Sites are the names that have to be opened from the node before applying.
func (e *Entry) Sites() []string {
	var out []string
	for name, f := range e.Module.Fields {
		if f.Type == "site" && (f.Checked == nil || *f.Checked) {
			out = append(out, e.Fields[name])
		}
	}
	return out
}

// Config returns what the template says about the entry itself.
func (e *Entry) Config() (map[string]any, error) {
	return e.json(e.Module.entry, map[string]any{"Fields": e.Fields, "Entry": e.keys, "Also": e.Also})
}

// Phones are the numbers of phones that have a key of their own. The only one is 0 when all of them share a key.
func (e *Entry) Phones() []int {
	if e.Module.Phones == 0 {
		return []int{0}
	}
	var out []int
	for i := range e.Module.Phones {
		out = append(out, i+1)
	}
	return out
}

// Users returns what the template says about a profile at the entry, for every phone with its own key.
func (e *Entry) Users(u fleet.Use) ([]map[string]any, error) {
	var out []map[string]any
	for _, phone := range e.Phones() {
		data, err := e.about(u, phone)
		if err != nil {
			return nil, err
		}
		user, err := e.json(e.Module.profile, data)
		if err != nil {
			return nil, err
		}
		out = append(out, user)
	}
	return out, nil
}

// about is what templates know about a profile.
func (e *Entry) about(u fleet.Use, phone int) (map[string]any, error) {
	own, err := makeKeys(e.seed.Profile(e.node.ID, e.ID, u.Profile.ID, u.Route.ID, u.Profile.Revision, phone), e.Module.Keys.Profile)
	if err != nil {
		return nil, err
	}
	out := e.with(own)
	if phone > 0 {
		address, err := keys.TunnelAddress(u.Profile.Number, u.Route.Number, phone, u.Profile.Revision)
		if err != nil {
			return nil, err
		}
		out["Address"] = address.String()
	}
	return out, nil
}

func (e *Entry) with(own map[string]any) map[string]any {
	return map[string]any{"Fields": e.Fields, "Entry": e.keys, "Also": e.Also, "Profile": own}
}

// Between returns both sides of a link between nodes: the account here and the outbound at the node that sends
// traffic. The way is what happens to the traffic from here on. An entry of the gate has a link instead of an outbound.
func (e *Entry) Between(from, way string) (account, outbound map[string]any, link string, err error) {
	own, err := makeKeys(e.seed.Link(e.node.ID, e.ID, from, way, e.Revision), e.Module.Keys.Profile)
	if err != nil {
		return nil, nil, "", err
	}
	data := e.with(own)
	if account, err = e.json(e.Module.profile, data); err != nil {
		return nil, nil, "", err
	}
	if e.Module.Runs == Gate {
		link, err = e.link(data, "")
		return account, nil, link, err
	}
	data["Address"], data["Port"] = e.node.Address, e.Port
	outbound, err = e.json(e.Module.outbound, data)
	return account, outbound, "", err
}

// checker stands for the panel, which comes in like a phone to see whether an entry works. No id has a dot in it.
const checker = "check."

// about the panel as a phone. Its tunnel address is the last one, no profile gets that far.
func (e *Entry) check() (map[string]any, error) {
	own, err := makeKeys(e.seed.Link(e.node.ID, e.ID, checker, "", e.Revision), e.Module.Keys.Profile)
	if err != nil {
		return nil, err
	}
	out := e.with(own)
	if e.Module.Phones > 0 {
		address, err := keys.TunnelAddress(fleet.MaxProfile, fleet.MaxRoute, 1, 1)
		if err != nil {
			return nil, err
		}
		out["Address"] = address.String()
	}
	return out, nil
}

// CheckUser is the panel among the profiles of an entry.
func (e *Entry) CheckUser() (map[string]any, error) {
	data, err := e.check()
	if err != nil {
		return nil, err
	}
	return e.json(e.Module.profile, data)
}

// CheckLink is what the panel comes in with.
func (e *Entry) CheckLink() (string, error) {
	data, err := e.check()
	if err != nil {
		return "", err
	}
	return e.link(data, "check")
}

func (e *Entry) json(t *template.Template, data any) (map[string]any, error) {
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, problem.New("module-broken", "module", e.Module.ID, "detail", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b.Bytes(), &out); err != nil {
		return nil, problem.New("module-broken", "module", e.Module.ID, "detail", t.Name()+": "+err.Error())
	}
	return out, nil
}

// Link returns what an app imports: a link, or the text of a file when every phone has its own. The phone is
// one of Phones.
func (e *Entry) Link(u fleet.Use, phone int, title string) (string, error) {
	data, err := e.about(u, phone)
	if err != nil {
		return "", err
	}
	return e.link(data, title)
}

func (e *Entry) link(data map[string]any, title string) (string, error) {
	host := e.node.Address
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	var b strings.Builder
	data["Host"], data["Port"], data["Title"] = host, e.Port, title
	if err := e.Module.link.Execute(&b, data); err != nil {
		return "", problem.New("module-broken", "module", e.Module.ID, "detail", err)
	}
	return strings.TrimSpace(b.String()), nil
}
