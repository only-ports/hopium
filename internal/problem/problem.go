// Package problem holds errors that people see: a permanent code, the values that belong
// to it and, for a mistake in a file, the line.
package problem

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

//go:embed en.yaml
var english []byte

// texts by code. {name} stands for a value.
var texts = func() map[string]string {
	out := map[string]string{}
	if err := yaml.Unmarshal(english, &out); err != nil {
		panic(err)
	}
	return out
}()

// Texts returns all English texts by code.
func Texts() map[string]string { return maps.Clone(texts) }

// Error is one problem. The code never changes, the text may.
type Error struct {
	Code   string
	Values map[string]string
	File   string
	Line   int
}

// New returns a problem. The values are pairs of a name and what it stands for.
func New(code string, values ...any) *Error {
	e := &Error{Code: code, Values: map[string]string{}}
	for i := 0; i+1 < len(values); i += 2 {
		e.Values[values[i].(string)] = fmt.Sprint(values[i+1])
	}
	return e
}

// At adds the place in a file.
func (e *Error) At(file string, line int) *Error {
	e.File, e.Line = file, line
	return e
}

// Text explains the problem without its place and code.
func (e *Error) Text() string {
	var pairs []string
	for name, value := range e.Values {
		pairs = append(pairs, "{"+name+"}", value)
	}
	return strings.NewReplacer(pairs...).Replace(texts[e.Code])
}

func (e *Error) Error() string {
	place := ""
	switch {
	case e.File != "" && e.Line > 0:
		place = fmt.Sprintf("%s:%d: ", e.File, e.Line)
	case e.File != "":
		place = e.File + ": "
	}
	return place + e.Text() + " [" + e.Code + "]"
}

// Is lets errors.Is compare codes.
func (e *Error) Is(other error) bool {
	o, ok := other.(*Error)
	return ok && o.Code == e.Code
}

// Code returns the code of the first problem in err, or an empty text.
func Code(err error) string {
	var list List
	if errors.As(err, &list) && len(list) > 0 {
		return list[0].Code
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// List is several problems found at once.
type List []*Error

func (l List) Error() string {
	lines := make([]string, len(l))
	for i, e := range l {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}

// Err returns the problems in the order of their lines, or nil if there are none.
func (l List) Err() error {
	if len(l) == 0 {
		return nil
	}
	slices.SortStableFunc(l, func(a, b *Error) int { return a.Line - b.Line })
	return l
}
