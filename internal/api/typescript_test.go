package api

import (
	"flag"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "write the file of the pages")

// The pages are compiled with these types, so a change here that they do not know breaks the build.
func TestTypeScript(t *testing.T) {
	const path = "../../web/src/api.ts"
	want := TypeScript()
	if *update {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Error("web/src/api.ts is old, make it anew: go test ./internal/api -update")
	}
}
