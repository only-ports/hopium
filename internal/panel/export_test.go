package panel

import (
	"fmt"
	"reflect"

	"github.com/only-ports/hopium/internal/api"
)

// Mismatch compares the calls that the pages know with the ones that are served.
func (p *Panel) Mismatch() (out []string) {
	for _, c := range api.Calls {
		switch got, ok := p.calls[c.Path]; {
		case !ok:
			out = append(out, c.Path+" is not served")
		case got.in != reflect.TypeOf(c.In) || got.out != reflect.TypeOf(c.Out):
			out = append(out, fmt.Sprintf("%s has %v -> %v, not %T -> %T", c.Path, got.in, got.out, c.In, c.Out))
		}
	}
	if len(p.calls) != len(api.Calls) {
		out = append(out, "a call is not in api.Calls")
	}
	return out
}
