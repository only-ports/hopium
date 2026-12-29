package web

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/only-ports/hopium/internal/problem"
)

var update = flag.Bool("update", false, "write the English texts of problems for the pages")

func read(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := os.ReadFile("src/texts/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var tree map[string]any
	if err := json.Unmarshal(data, &tree); err != nil {
		t.Fatal(name, err)
	}
	flat := map[string]string{}
	var walk func(prefix string, tree map[string]any)
	walk = func(prefix string, tree map[string]any) {
		for k, v := range tree {
			if inner, ok := v.(map[string]any); ok {
				walk(prefix+k+".", inner)
			} else {
				flat[prefix+k] = v.(string)
			}
		}
	}
	walk("", tree)
	return flat
}

var form = regexp.MustCompile(`_(zero|one|two|few|many|other)$`)

// base is the key without the form of a count.
func base(key string) string { return form.ReplaceAllString(key, "") }

func values(text string) []string {
	list := regexp.MustCompile(`\{\{\w+\}\}`).FindAllString(text, -1)
	slices.Sort(list)
	return slices.Compact(list)
}

// The pages say the same about a problem as the terminal, unless en.json has a text of its own for it.
func TestProblems(t *testing.T) {
	texts := map[string]string{}
	for code, text := range problem.Texts() {
		texts[code] = regexp.MustCompile(`\{(\w+)\}`).ReplaceAllString(text, "{{$1}}")
	}
	data, err := json.MarshalIndent(texts, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(data)) + "\n"
	const path = "src/texts/problems.json"
	if *update {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Error("the texts of problems are old, make them anew: go test ./web -update")
	}
	for key, text := range read(t, "en.json") {
		code, ok := strings.CutPrefix(key, "problems.")
		if !ok || code == "panel-away" {
			continue
		}
		if texts[code] == "" {
			t.Errorf("there is no problem %s", code)
		}
		for _, v := range values(text) {
			if !strings.Contains(texts[code], v) {
				t.Errorf("%s: the problem has no %s", code, v)
			}
		}
	}
	// A page can not send somebody to a terminal of another machine.
	own := read(t, "en.json")
	for code, text := range texts {
		if own["problems."+code] == "" && regexp.MustCompile(`"hopium |--\w|chmod`).MatchString(text) && !slices.Contains([]string{"listen-taken", "secret-open"}, code) {
			t.Errorf("%s names a command of the terminal, it needs a text for the pages", code)
		}
	}
}

// Every language has the same texts with the same values, and nothing that a stranger could slip in.
func TestLanguages(t *testing.T) {
	en := read(t, "en.json")
	want := map[string][]string{}
	for code, text := range read(t, "problems.json") {
		want["problems."+code] = values(text)
	}
	for key, text := range en {
		want[base(key)] = values(text)
	}
	files, err := filepath.Glob("src/texts/??.json")
	if err != nil || len(files) < 2 {
		t.Fatal(files, err)
	}
	for _, path := range files {
		name := filepath.Base(path)
		texts := read(t, name)
		has := map[string]bool{}
		for key, text := range texts {
			has[base(key)] = true
			allowed, ok := want[base(key)]
			if !ok {
				t.Errorf("%s: %s is not used", name, key)
				continue
			}
			for _, v := range values(text) {
				if !slices.Contains(allowed, v) {
					t.Errorf("%s: %s has %s, English does not", name, key, v)
				}
			}
			if strings.Contains(text, "://") || regexp.MustCompile(`</?\w`).MatchString(text) || regexp.MustCompile(`[\x{200b}-\x{200f}\x{202a}-\x{202e}\x{2060}-\x{2069}\x{feff}]`).MatchString(text) {
				t.Errorf("%s: %s has a link, a tag or characters nobody sees", name, key)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(want)) {
			if !has[key] && (name != "en.json" || !strings.HasPrefix(key, "problems.")) {
				t.Errorf("%s: no %s", name, key)
			}
		}
	}
}

// A text for everything that the panel writes into the journal.
func TestJournal(t *testing.T) {
	en := read(t, "en.json")
	written := map[string]bool{}
	for _, dir := range []string{"../internal/panel", "../cmd/hopium"} {
		files, err := filepath.Glob(dir + "/*.go")
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range regexp.MustCompile(`(?m)^.*(\.note\(|\.Note\(|\.event\(|\.once\(|\.send\(|p\.access\(|code := |code = map).*$`).FindAllString(string(data), -1) {
				for _, m := range regexp.MustCompile(`"([a-z]+(?:-[a-z]+)+|login|restored)"`).FindAllStringSubmatch(line, -1) {
					written[m[1]] = true
				}
			}
		}
	}
	if len(written) < 25 {
		t.Error("too few events were found", written)
	}
	for code := range written {
		if en["journal.events."+code] == "" {
			t.Errorf("no text for %s", code)
		}
	}
	for key := range en {
		if code, ok := strings.CutPrefix(key, "journal.events."); ok && !written[code] {
			t.Errorf("nothing writes %s", code)
		}
	}
}
