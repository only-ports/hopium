package api

import (
	"fmt"
	"reflect"
	"strings"
)

// TypeScript returns the types of the pages: every struct above and the calls with what they take and give.
func TypeScript() string {
	w := writer{seen: map[string]bool{}}
	w.write(reflect.TypeFor[Failure]())
	calls := "\n/** What every call takes and gives. */\nexport interface Calls {\n"
	for _, c := range Calls {
		calls += fmt.Sprintf("  %q: { in: %s; out: %s };\n", c.Path, w.name(reflect.TypeOf(c.In)), w.name(reflect.TypeOf(c.Out)))
	}
	return "// Made from internal/api by \"go test ./internal/api -update\". Do not edit.\n" + w.out.String() + calls + "}\n"
}

type writer struct {
	out  strings.Builder
	seen map[string]bool
}

// name returns how TypeScript calls a type and writes its structs down on the way.
func (w *writer) name(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int64:
		return "number"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return "string" // base64
		}
		return w.name(t.Elem()) + "[]"
	case reflect.Map:
		return "Record<string, " + w.name(t.Elem()) + ">"
	case reflect.Pointer:
		return w.name(t.Elem()) + " | null"
	case reflect.Struct:
		if t == reflect.TypeFor[None]() {
			return "null"
		}
		w.write(t)
		return t.Name()
	}
	panic("no TypeScript for " + t.String())
}

func (w *writer) write(t reflect.Type) {
	if w.seen[t.Name()] {
		return
	}
	w.seen[t.Name()] = true
	text := "\nexport interface " + t.Name() + " {\n"
	for f := range t.Fields() {
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		kind := f.Tag.Get("ts")
		if kind == "" {
			kind = w.name(f.Type)
		}
		// A pointer in what a page sends means that the field may be left out.
		if options == "omitempty" || strings.HasSuffix(t.Name(), "Edit") {
			name, kind = name+"?", strings.TrimSuffix(kind, " | null")
		}
		text += "  " + name + ": " + kind + ";\n"
	}
	w.out.WriteString(text + "}\n")
}
