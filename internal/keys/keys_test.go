package keys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/only-ports/hopium/internal/problem"
)

var testSeed = Seed{1, 2, 3, 4, 5, 6, 7, 8}

// The file holds what is already handed out to people. It may only grow.
func TestKeysStay(t *testing.T) {
	const path = "testdata/keys.json"
	got := map[string]map[string]string{}
	add := func(what string, s Scope, kinds ...string) {
		for _, kind := range kinds {
			k, err := s.Make(kind, "name")
			if err != nil {
				t.Fatal(err)
			}
			got[what+" "+kind] = k
		}
	}
	add("entry", testSeed.Entry("warsaw-4f2k", "vless-8c1m", 1), X25519, Hex, P256)
	add("entry revision 2", testSeed.Entry("warsaw-4f2k", "vless-8c1m", 2), Hex)
	add("profile", testSeed.Profile("warsaw-4f2k", "vless-8c1m", "anna-7k3f", "home-2x5j", 1, 0), UUID, Secret)
	add("profile revision 2", testSeed.Profile("warsaw-4f2k", "vless-8c1m", "anna-7k3f", "home-2x5j", 2, 0), UUID)
	add("profile another route", testSeed.Profile("warsaw-4f2k", "vless-8c1m", "anna-7k3f", "far-8w1z", 1, 0), UUID)
	add("profile phone 2", testSeed.Profile("warsaw-4f2k", "vless-8c1m", "anna-7k3f", "home-2x5j", 1, 2), WireGuard)
	add("link", testSeed.Link("warsaw-4f2k", "vless-8c1m", "paris-9k3w", "=", 1), UUID)
	got["page"] = map[string]string{"": testSeed.Page("anna-7k3f", 1)}
	got["account"] = map[string]string{"": testSeed.Account("warsaw-4f2k", "anna-7k3f", "home-2x5j", 1)}
	for name, n := range map[string][4]int{"address": {1, 1, 0, 1}, "address phone 2": {1, 1, 2, 1}, "address revision 2": {1, 1, 0, 2}, "address last": {16383, 63, 6, 1}} {
		a, err := TunnelAddress(n[0], n[1], n[2], n[3])
		if err != nil {
			t.Fatal(err)
		}
		got[name] = map[string]string{"": a.String()}
	}
	if os.Getenv("WRITE_KEYS") != "" {
		data, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]string
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("keys have changed, everybody would need a new link\n got %v\nwant %v", got, want)
	}
	seen := map[string]string{}
	for what, parts := range got {
		for _, v := range parts {
			if seen[v] != "" {
				t.Errorf("%s and %s are the same", what, seen[v])
			}
			seen[v] = what
		}
	}
	entry := testSeed.Entry("n", "e", 1)
	if a, b := entry.bytes(Hex, "x"), entry.bytes(X25519, "x"); a[0] == b[0] && a[1] == b[1] {
		t.Error("a public value gives away a part of a secret one")
	}
}

func TestTunnelAddressLimits(t *testing.T) {
	for _, n := range [][3]int{{0, 1, 0}, {16384, 1, 0}, {1, 0, 0}, {1, 64, 0}, {1, 1, 7}} {
		if a, err := TunnelAddress(n[0], n[1], n[2], 1); err == nil {
			t.Errorf("%v got %s", n, a)
		}
	}
}

func TestSeedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed")
	if _, err := ReadSeed(path); problem.Code(err) != "secret-missing" {
		t.Error(err)
	}
	made, err := NewSeed(path)
	if err != nil {
		t.Fatal(err)
	}
	if read, err := ReadSeed(path); err != nil || read != made {
		t.Error(read, err)
	}
	if _, err := NewSeed(path); err == nil {
		t.Error("a seed was overwritten")
	}
	_ = os.Chmod(path, 0o644)
	if _, err := ReadSeed(path); problem.Code(err) != "secret-open" {
		t.Error(err)
	}
	_ = os.WriteFile(path, []byte("zz"), 0o600)
	_ = os.Chmod(path, 0o600)
	if _, err := ReadSeed(path); problem.Code(err) != "secret-damaged" {
		t.Error(err)
	}
}
