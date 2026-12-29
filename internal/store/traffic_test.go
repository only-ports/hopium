package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTraffic(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Date(2027, 1, 31, 23, 10, 0, 0, time.UTC)
	add := func(minutes int, server string, counters map[string]int64) {
		t.Helper()
		if err := s.AddTraffic(start.Add(time.Duration(minutes)*time.Minute), server, counters); err != nil {
			t.Fatal(err)
		}
	}
	add(0, "one", map[string]int64{"anna|home": 100, "link:two": 5})
	add(5, "one", map[string]int64{"anna|home": 130, "link:two": 5})
	add(60, "one", map[string]int64{"anna|home": 20}) // it was started again
	add(65, "one", map[string]int64{"anna|home": 20, "bob|home": 1})
	add(65, "two", map[string]int64{"anna|far": 1000})

	february := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	used, err := s.UsedSince(february)
	if err != nil || used["anna"] != 1020 || used["bob"] != 1 {
		t.Error(used, err)
	}
	if totals, err := s.Totals(); err != nil || totals["anna"] != 1150 {
		t.Error(totals, err)
	}
	rows, err := s.Traffic(start.Add(-time.Hour), 3600)
	if err != nil || len(rows) != 5 || rows[0].At != start.Truncate(time.Hour).Unix() {
		t.Error(rows, err)
	}
	if rows, _ := s.Traffic(start.Add(-time.Hour), 86400); len(rows) != 5 || rows[0].Bytes != 130 {
		t.Error(rows)
	}
}

func TestNews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	for i, x := range []struct{ isDown, isNews bool }{{false, false}, {false, false}, {true, true}, {true, false}, {false, true}} {
		if news, err := s.SetHealth("one", x.isDown, now); err != nil || news != x.isNews {
			t.Error(i, news, err)
		}
	}
	if news, _ := s.SetHealth("two", true, now); !news {
		t.Error("a server that is down from the start")
	}
	first, _ := s.Tell("x", now)
	again, _ := s.Tell("x", now)
	if err := s.Unsay("x"); err != nil || !first || again {
		t.Error(first, again, err)
	}
	type option struct{ A int }
	var got option
	if err := s.SetOption("o", option{7}); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "copy.db")
	if err := s.Copy(copied); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(copied); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Option("o", &got); err != nil || got.A != 7 {
		t.Error(got, err)
	}
}
