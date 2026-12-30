package problem

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every code used in the program has a text, and every text is used.
func TestTexts(t *testing.T) {
	quoted := regexp.MustCompile(`"([a-z][a-z0-9]*(?:-[a-z0-9]+)+)"`)
	call := regexp.MustCompile(`(?:problem\.New|\.bad|\.at|\.Problem|refuse)\((?:[^"()]*, ?)?"([a-z0-9-]+)"`)
	seen := map[string]bool{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		for _, m := range call.FindAllStringSubmatch(string(data), -1) {
			if texts[m[1]] == "" {
				t.Errorf("%s: no text for %s", path, m[1])
			}
		}
		for _, m := range quoted.FindAllStringSubmatch(string(data), -1) {
			seen[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for code := range texts {
		if !seen[code] {
			t.Errorf("the text of %s is not used", code)
		}
	}
}

func TestError(t *testing.T) {
	e := New("id-wrong", "id", "Anna").At("hopium.yaml", 12)
	if want := `hopium.yaml:12: "Anna" can not be an id. Use small Latin letters, digits and hyphens, at most 40. [id-wrong]`; e.Error() != want {
		t.Error(e)
	}
	if Code(List{e}.Err()) != "id-wrong" || Code(e) != "id-wrong" || Code(os.ErrExist) != "" || List(nil).Err() != nil {
		t.Error("codes")
	}
}
