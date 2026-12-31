package panel

import (
	"context"
	"fmt"
	"reflect"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/gateconfig"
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

// Tend is one round of Watch.
func (p *Panel) Tend(ctx context.Context) { p.tend(ctx) }

// Daily is what Watch does once a day.
func (p *Panel) Daily(ctx context.Context) { p.daily(ctx) }

// Count writes down traffic as if a server had told it.
func (p *Panel) Count(server string, counters map[string]int64) error {
	return p.store.AddTraffic(p.Now(), server, counters)
}

// Marks are those of the present lists.
func (p *Panel) Marks() map[string]string { return p.marksNow(p.app()) }

// Took is what a look at a server finds out about apps.
func (p *Panel) Took(now map[string]map[string]gateconfig.Taken) { p.took(now) }

// UseTelegram sends the calls to another address until the returned function is called.
func UseTelegram(address string) func() {
	was := telegramAPI
	telegramAPI = address
	return func() { telegramAPI = was }
}

func (p *Panel) InWords(language string, values map[string]string) map[string]string {
	return p.inWords(language, values)
}
