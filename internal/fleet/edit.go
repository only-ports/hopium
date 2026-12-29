package fleet

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v4"
	"golang.org/x/text/unicode/norm"

	"github.com/only-ports/hopium/internal/problem"
)

// Editor changes hopium.yaml and keeps its comments. Blank lines and quotes may change.
type Editor struct {
	path string
	root *yaml.Node
	doc  yaml.Node
	was  []byte
}

// Edit opens a file for changes.
func Edit(path string) (*Editor, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, problem.New("file-missing", "path", path)
	}
	if err != nil {
		return nil, err
	}
	return EditBytes(path, data)
}

// EditBytes is Edit for what was read already.
func EditBytes(path string, data []byte) (*Editor, error) {
	if _, err := Parse(filepath.Base(path), data); err != nil {
		return nil, err // a file with mistakes is for a human
	}
	e := &Editor{path: path, was: data}
	if err := yaml.Unmarshal(data, &e.doc); err != nil {
		return nil, err
	}
	e.root = e.doc.Content[0]
	return e, nil
}

// Set writes a value at a path of keys and makes what is missing on the way.
func (e *Editor) Set(value any, path ...string) {
	var v yaml.Node
	if err := v.Encode(value); err != nil {
		panic(err) // only plain values come here
	}
	if t, ok := value.(time.Time); ok {
		v = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: t.Format(time.DateOnly)}
	}
	if v.Kind == yaml.SequenceNode {
		v.Style = yaml.FlowStyle
	}
	e.set(&v, path...)
}

// SetPlaces writes the places of a route. A place with one node is written without brackets.
func (e *Editor) SetPlaces(places [][]string, path ...string) {
	list := []any{}
	for _, p := range places {
		if len(p) == 1 {
			list = append(list, p[0])
		} else {
			list = append(list, p)
		}
	}
	e.Set(list, path...)
}

// SetRules writes rules, each on a line of its own.
func (e *Editor) SetRules(rules []*Rule, path ...string) {
	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, x := range rules {
		if x.Set != "" {
			list.Content = append(list.Content, word(x.Set))
			continue
		}
		one := target(x.Target)
		one.Content = append([]*yaml.Node{word("filter"), word(x.Filter)}, one.Content...)
		list.Content = append(list.Content, one)
	}
	if len(list.Content) == 0 {
		e.Delete(path...)
		return
	}
	e.set(list, path...)
}

// SetTarget writes what happens to the rest of the traffic.
func (e *Editor) SetTarget(t Target, path ...string) {
	if t == (Target{}) || t.Leave == Last {
		e.Delete(path...)
		return
	}
	e.set(target(t), path...)
}

func target(t Target) *yaml.Node {
	out := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	switch {
	case t.Block:
		out.Content = []*yaml.Node{word("block"), {Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}}
	case t.Exit != "":
		out.Content = []*yaml.Node{word("exit"), word(t.Exit)}
	default:
		out.Content = []*yaml.Node{word("leave"), word(cmp.Or(t.Leave, Last))}
	}
	return out
}

func word(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

func (e *Editor) set(value *yaml.Node, path ...string) {
	n := e.root
	for _, key := range path[:len(path)-1] {
		next := child(n, key)
		if next == nil || empty(next) {
			fresh := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			put(n, key, fresh)
			next = fresh
		}
		n = next
	}
	put(n, path[len(path)-1], value)
}

// Delete removes the value at a path, if it is there.
func (e *Editor) Delete(path ...string) {
	n := e.root
	for _, key := range path[:len(path)-1] {
		if n = child(n, key); n == nil {
			return
		}
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == path[len(path)-1] {
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
			return
		}
	}
}

func child(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func put(n *yaml.Node, key string, value *yaml.Node) {
	n.Style = 0 // an empty {} may not stay on one line
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			old := n.Content[i+1]
			value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
			n.Content[i+1] = value
			return
		}
	}
	n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

// Bytes returns the file as it would be written.
func (e *Editor) Bytes() ([]byte, error) {
	return yaml.Dump(&e.doc, yaml.WithIndent(2))
}

// Result checks the changes without writing them.
func (e *Editor) Result() (*Fleet, []byte, error) {
	data, err := e.Bytes()
	if err != nil {
		return nil, nil, err
	}
	f, err := Parse(filepath.Base(e.path), data)
	var list problem.List
	if errors.As(err, &list) {
		for _, one := range list {
			one.At("", 0) // nobody sees the lines of a file that is not written
		}
	}
	return f, data, err
}

// Save checks the result and replaces the file at once.
func (e *Editor) Save() (*Fleet, error) {
	f, data, err := e.Result()
	if err != nil {
		return nil, err
	}
	now, err := os.ReadFile(e.path)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(now, e.was) {
		return nil, problem.New("file-changed", "path", filepath.Base(e.path))
	}
	if err := WriteFile(e.path, data, 0o644); err != nil {
		return nil, err
	}
	e.was = data
	return f, nil
}

// WriteFile replaces a file at once, so that a crash can not leave half of it.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	t, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(data)
	err = errors.Join(err, t.Chmod(mode), t.Sync(), t.Close())
	if err != nil {
		return err
	}
	return os.Rename(t.Name(), path)
}

// Carry takes profiles and groups as they are in one description into another one. A profile brings its group along when
// that is new there. Everything else stays: changes of nodes and routes wait until they are applied. A route the other
// description does not know yet is left out.
func Carry(to, from []byte, profiles, groups []string) ([]byte, error) {
	target, err := EditBytes("applied", to)
	if err != nil {
		return nil, err
	}
	source, err := EditBytes("wanted", from)
	if err != nil {
		return nil, err
	}
	for _, id := range groups {
		target.Delete("groups", id)
		if g := source.node("groups", id); g != nil {
			target.set(target.known(g), "groups", id)
		}
	}
	for _, id := range profiles {
		target.Delete("profiles", id)
		target.Delete("removed", id)
		if gone := source.node("removed", id); gone != nil {
			target.set(gone, "removed", id)
		}
		p := source.node("profiles", id)
		if p == nil {
			continue
		}
		target.set(target.known(p), "profiles", id)
		if group := child(p, "group"); group != nil && target.node("groups", group.Value) == nil {
			target.set(target.known(source.node("groups", group.Value)), "groups", group.Value)
		}
	}
	_, data, err := target.Result()
	return data, err
}

// known returns a profile or a group without the routes that are not here.
func (e *Editor) known(n *yaml.Node) *yaml.Node {
	list := child(n, "routes")
	if list == nil {
		return n
	}
	out, routes := *n, *list
	out.Content, routes.Content = slices.Clone(n.Content), nil
	for _, r := range list.Content {
		if e.node("routes", r.Value) != nil {
			routes.Content = append(routes.Content, r)
		}
	}
	out.Content[slices.Index(n.Content, list)] = &routes
	return &out
}

func (e *Editor) node(path ...string) *yaml.Node {
	n := e.root
	for _, key := range path {
		if n = child(n, key); n == nil {
			return nil
		}
	}
	return n
}

// NewID makes an id from a name: a readable part and a random ending. The kind stands in
// for a name without Latin letters.
func NewID(name, kind string) string {
	var b strings.Builder
	for _, c := range norm.NFD.String(strings.ToLower(name)) {
		switch {
		case c < unicode.MaxASCII && (unicode.IsLetter(c) || unicode.IsDigit(c)):
			b.WriteRune(c)
		case unicode.Is(unicode.Mn, c): // an accent
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	word := b.String()
	word = strings.Trim(word[:min(len(word), maxID-10)], "-")
	if strings.Trim(word, "-0123456789") == "" {
		word = kind
	}
	return word + "-" + ending()
}

func ending() string {
	const letters = "abcdefghjkmnpqrstvwxyz23456789" // without those that look alike
	var b [4]byte
	_, _ = rand.Read(b[:])
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b[:])
}

// Number gives permanent numbers to routes and profiles that have none. They only grow:
// a number is not used again. It returns whether something was written.
func (e *Editor) Number(f *Fleet) bool {
	route, profile := 0, 0
	for _, r := range f.Routes {
		route = max(route, r.Number)
	}
	for _, p := range f.Profiles {
		profile = max(profile, p.Number)
	}
	for _, x := range f.Removed {
		profile = max(profile, x.Number)
	}
	wrote := false
	for _, r := range f.Routes {
		if r.Number == 0 {
			route++
			e.Set(route, "routes", r.ID, "number")
			wrote = true
		}
	}
	for _, p := range f.Profiles {
		if p.Number == 0 {
			profile++
			e.Set(profile, "profiles", p.ID, "number")
			wrote = true
		}
	}
	return wrote
}

// Forget removes a profile and leaves a record, so that its id and number are not used again.
func (e *Editor) Forget(p *Profile, now time.Time) {
	e.Delete("profiles", p.ID)
	e.Record(p, now)
}

// Record writes that a profile was removed.
func (e *Editor) Record(p *Profile, now time.Time) {
	e.Set(p.Revision, "removed", p.ID, "revision")
	if p.Number > 0 {
		e.Set(p.Number, "removed", p.ID, "number")
	}
	e.Set(now, "removed", p.ID, "date")
}

// Quote returns a text the way it may stand in the file.
func Quote(s string) string {
	if out, err := yaml.Dump(s); err == nil && !strings.Contains(strings.TrimSpace(string(out)), "\n") {
		return strings.TrimSpace(string(out))
	}
	return strconv.Quote(s)
}
