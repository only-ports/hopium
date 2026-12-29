package fleet

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const long = `version: 1
nodes:
  warsaw: {address: 203.0.113.1}
  spare: {address: 203.0.113.2}
  paris:
    address: 203.0.113.3
    exits:
      office: {type: socks, address: 127.0.0.1:1080}
  oslo: {address: 203.0.113.4}
filters:
  video: {sites: [example.net]}
  work: {addresses: [198.51.100.0/24]}
  bad: {sites: [example.org]}
rule_sets:
  usual:
    rules:
      - {filter: bad, block: true}
      - {filter: video, leave: first}
routes:
  far:
    places: [[warsaw, spare], [paris, oslo]]
    rules:
      - usual
      - {filter: work, exit: office}
  back:
    places: [oslo, warsaw]
`

func TestWays(t *testing.T) {
	f := parse(t, long)
	far := f.Route("far")
	warsaw := f.Node("warsaw")
	var got []string
	for _, x := range f.Rules(far) {
		got = append(got, x.Filter+" "+f.Way(far, warsaw, x.Target).Key())
	}
	got = append(got, f.Way(far, warsaw, far.Rest).Key(), f.Way(far, warsaw, Target{Leave: "spare"}).Key(), f.Way(far, warsaw, Target{Leave: "warsaw"}).Key())
	if want := []string{"bad block", "video =", "work paris=office", "paris+oslo=", "spare=", "="}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	arrivals := func(f *Fleet, id string) (out []string) {
		for _, a := range f.Arrivals(f.Node(id)) {
			out = append(out, a.From.ID+" "+a.Way.Key())
		}
		slices.Sort(out)
		return out
	}
	for id, want := range map[string][]string{
		"warsaw": {"oslo ="}, "spare": nil, "oslo": {"spare =", "warsaw ="},
		"paris": {"spare =", "spare =office", "warsaw =", "warsaw =office"},
	} {
		if got := arrivals(f, id); !slices.Equal(got, want) {
			t.Errorf("%s: %q", id, got)
		}
	}
	if order := f.Order(); slices.Index(order, f.Node("paris")) > slices.Index(order, warsaw) || len(order) != 4 {
		t.Error("who receives traffic is changed first")
	}

	// A place of switched off nodes ends the way, a spare takes over.
	off := func(text string) *Fleet { return parse(t, strings.Replace(long, text, "off: true, "+text, 1)) }
	f = off("address: 203.0.113.4")
	if w := f.Way(f.Route("far"), f.Node("warsaw"), Target{}); w.Key() != "paris=" {
		t.Error(w)
	}
	if w := f.Way(f.Route("back"), f.Node("oslo"), Target{Leave: "warsaw"}); w.Key() != "warsaw=" {
		t.Error(w)
	}
	f = off("address: 203.0.113.1")
	if w := f.Way(f.Route("back"), f.Node("oslo"), Target{}); !w.Block {
		t.Error("traffic leaves earlier when the next node is off:", w)
	}
}

func TestWayMistakes(t *testing.T) {
	for _, c := range []struct{ old, new, code string }{
		{"[paris, oslo]]", "[paris, warsaw]]", "route-node-twice"},
		{"block: true}", "block: true, leave: first}", "rule-action"},
		{"filter: bad, block", "filter: worse, block", "filter-unknown"},
		{"filter: bad, ", "", "rule-filter"},
		{"leave: first", "leave: nowhere", "route-node"},
		{"exit: office", "exit: home", "exit-unknown"},
		{"[[warsaw, spare], [paris, oslo]]", "[warsaw, oslo]", "rule-place"},
		{"- usual", "- unusual", "rule-set-unknown"},
		{"[example.net]", "[example net]", "filter-site"},
		{"[example.net]", "['regexp:(']", "filter-site"},
		{"198.51.100.0/24", "198.51.100.0/99", "filter-address"},
		{"video: {", "video: {file: ../secrets/seed, ", "filter-file"},
		{"video: {", "video: {url: 'file:///etc/passwd', ", "filter-url"},
		{"type: socks", "type: ftp", "exit-type"},
		{"127.0.0.1:1080", "127.0.0.1", "exit-address-proxy"},
		{"type: socks", "type: address", "exit-address-own"},
		{"  oslo: {address: 203.0.113.4}", "  oslo:\n    address: 203.0.113.4\n    exits: {office: {type: http, address: 'a.example:1'}}", "exit-twice"},
		{"  spare: {", "  first: {", "node-word"},
	} {
		if !strings.Contains(long, c.old) {
			t.Fatal(c.old)
		}
		_, err := Parse("hopium.yaml", []byte(strings.Replace(long, c.old, c.new, 1)))
		if err == nil || !strings.Contains(err.Error(), "["+c.code+"]") {
			t.Errorf("%q: want %s, got %v", c.new, c.code, err)
		}
	}
}

func TestTrafficLimit(t *testing.T) {
	for text, want := range map[string]Traffic{"100 GB": {100e9, false}, "1.5TB a month": {1500e9, false}, "300 MB in all": {300e6, true}} {
		if got, ok := ParseTraffic(text); !ok || got != want {
			t.Error(text, got, ok)
		}
	}
	for _, text := range []string{"", "100", "0 GB", "-1 GB", "100 GB a week"} {
		if _, ok := ParseTraffic(text); ok {
			t.Error(text)
		}
	}
}

func TestList(t *testing.T) {
	sites, addresses, strange := ParseList([]byte("# ads\n0.0.0.0 ads.example.org\n||track.example.org^\n*.example.net\nexample.net\nfull:a.example\n198.51.100.0/24 # them\n<html lang=en>\n"))
	if !slices.Equal(sites, []string{"ads.example.org", "track.example.org", "example.net", "full:a.example"}) || !slices.Equal(addresses, []string{"198.51.100.0/24"}) || strange != 1 {
		t.Error(sites, addresses, strange)
	}
	text := strings.Replace(long, "video: {", "video: {file: v.txt, ", 1)
	full, err := Fill([]byte(text), func(x *Filter) ([]byte, error) { return []byte("example.net\nexample.com\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	again, err := Fill(full, func(x *Filter) ([]byte, error) { return []byte("example.net\nexample.com\n"), nil })
	if err != nil || string(again) != string(full) {
		t.Error("twice is not the same:", err)
	}
	if got := parse(t, string(full)).Filter("video").Sites; !slices.Equal(got, []string{"example.net", "example.com"}) {
		t.Error(got)
	}
}

func TestEditRoutes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hopium.yaml")
	if err := os.WriteFile(path, []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	e.SetPlaces([][]string{{"oslo"}, {"warsaw", "paris"}}, "routes", "back", "places")
	e.SetRules([]*Rule{{Set: "usual"}, {Filter: "work", Target: Target{Leave: "paris"}}}, "routes", "back", "rules")
	e.SetTarget(Target{Exit: "office"}, "routes", "back", "rest")
	e.SetRules(nil, "routes", "far", "rules")
	f, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	r := f.Route("back")
	if r.Places[1][1] != "paris" || r.Rules[0].Set != "usual" || r.Rules[1].Target.Leave != "paris" || r.Rest.Exit != "office" || len(f.Route("far").Rules) != 0 {
		t.Errorf("%+v", r)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"places: [oslo, [warsaw, paris]]", "- {filter: work, leave: paris}", "rest: {exit: office}"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
}
