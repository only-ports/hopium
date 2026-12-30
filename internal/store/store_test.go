package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/problem"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a folder?", "panel.db") // a name that means something in a URL
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func must[T any](t *testing.T) func(x T, err error) T {
	return func(x T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
}

func TestOnlyOneOwner(t *testing.T) {
	s, path := open(t)
	if o := must[*Owner](t)(s.Owner()); o != nil {
		t.Fatal("a new panel has an owner")
	}
	if !must[bool](t)(s.AddOwner(Owner{Password: "first", Secret: []byte("s"), Language: "en"})) {
		t.Fatal("the first one was refused")
	}
	if must[bool](t)(s.AddOwner(Owner{Password: "second", Secret: []byte("x")})) {
		t.Error("a second owner")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Error("others can read the database:", info.Mode(), err)
	}
	s.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if o := must[*Owner](t)(again.Owner()); o == nil || o.Password != "first" || o.Confirmed || o.Language != "en" {
		t.Errorf("%+v", o)
	}
}

func TestCodesWorkOnce(t *testing.T) {
	s, _ := open(t)
	must[bool](t)(s.AddOwner(Owner{Password: "p", Secret: []byte("s")}))
	for i, want := range []bool{true, false, true, false} {
		if got := must[bool](t)(s.UseStep([]int64{100, 100, 101, 99}[i])); got != want {
			t.Errorf("use %d: %v", i, got)
		}
	}
	if err := s.SetSpareCodes([][]byte{{1}, {2}}); err != nil {
		t.Fatal(err)
	}
	if !must[bool](t)(s.UseSpareCode([]byte{1})) || must[bool](t)(s.UseSpareCode([]byte{1})) || must[int](t)(s.SpareCodes()) != 1 {
		t.Error("spare codes")
	}
	if o := must[*Owner](t)(s.Owner()); !o.Confirmed {
		t.Error("a code has fitted, but codes are off")
	}
	if err := s.DropCodes([]byte("next")); err != nil {
		t.Fatal(err)
	}
	if o := must[*Owner](t)(s.Owner()); o.Confirmed || string(o.Secret) != "next" || must[int](t)(s.SpareCodes()) != 0 || !must[bool](t)(s.UseStep(5)) {
		t.Errorf("%+v", o)
	}
}

func TestLanguage(t *testing.T) {
	s, _ := open(t)
	if got := must[string](t)(s.Language()); got != "" {
		t.Error(got)
	}
	if err := s.SetLanguage("ru"); err != nil || must[string](t)(s.Language()) != "ru" {
		t.Error("nobody has an own login, but the language has to stay:", err)
	}
	must[bool](t)(s.AddOwner(Owner{Password: "p", Secret: []byte("s"), Language: "en"}))
	if got := must[string](t)(s.Language()); got != "en" {
		t.Error(got)
	}
}

func TestSessions(t *testing.T) {
	s, _ := open(t)
	now := time.Unix(1_800_000_000, 0)
	must[bool](t)(s.AddOwner(Owner{Password: "p", Secret: []byte("s")}))
	for i := range 3 {
		if err := s.AddSession([]byte{byte(i)}, Session{Device: "Firefox", Created: now}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec("UPDATE sessions SET is_whole = 0 WHERE token = ?", []byte{2}); err != nil { // from an older version
		t.Fatal(err)
	}
	if must[*Session](t)(s.Session([]byte{2}, now.Add(-time.Hour))) != nil {
		t.Error("half a login works")
	}
	first := must[*Session](t)(s.Session([]byte{0}, now.Add(-time.Hour)))
	if first == nil || !first.Created.Equal(now) {
		t.Fatalf("%+v", first)
	}
	if must[*Session](t)(s.Session([]byte{0}, now)) != nil {
		t.Error("an old login still works")
	}
	if list := must[[]Session](t)(s.Sessions(now.Add(-time.Hour))); len(list) != 2 {
		t.Error("half a login is not one:", list)
	}
	if err := s.SetPassword("new", first.ID); err != nil {
		t.Fatal(err)
	}
	if must[*Session](t)(s.Session([]byte{1}, now.Add(-time.Hour))) != nil || must[*Session](t)(s.Session([]byte{0}, now.Add(-time.Hour))) == nil {
		t.Error("a new password logs out all others and only them")
	}
}

func TestJournal(t *testing.T) {
	s, _ := open(t)
	now := time.Unix(1_800_000_000, 0)
	for i, at := range []time.Time{now.Add(-2 * keepEvents), now, now} {
		if err := s.Note(at, "login", map[string]string{"n": string(rune('0' + i))}); err != nil {
			t.Fatal(err)
		}
	}
	list := must[[]Event](t)(s.Journal(0, 10))
	if len(list) != 2 || list[0].Values["n"] != "2" {
		t.Errorf("%+v", list)
	}
	if next := must[[]Event](t)(s.Journal(list[0].ID, 10)); len(next) != 1 || next[0].Values["n"] != "1" {
		t.Errorf("%+v", next)
	}
}

func TestJobs(t *testing.T) {
	s, _ := open(t)
	for _, state := range []string{"running", "failed"} {
		if err := s.SetJob(Job{Server: "warsaw", Kind: "apply", State: state, Started: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if list := must[[]Job](t)(s.Jobs()); len(list) != 1 || list[0].State != "failed" {
		t.Errorf("%+v", list)
	}
}

// An older panel must not touch the data of a newer one.
func TestNewer(t *testing.T) {
	s, path := open(t)
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); problem.Code(err) != "database-newer" {
		t.Error(err)
	}
}
