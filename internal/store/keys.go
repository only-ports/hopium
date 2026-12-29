package store

import (
	"database/sql"
	"time"
)

// Key lets a program use the API. Only its hash is kept.
type Key struct {
	ID      int64
	Name    string
	Level   string // look, access or all
	Group   string // the only group it is for, or empty
	Until   time.Time
	Created time.Time
	Seen    time.Time
}

// AddKey remembers a key by its hash.
func (s *Store) AddKey(hash []byte, k Key) error {
	_, err := s.db.Exec("INSERT INTO api_keys (hash, name, level, profiles, until, created, seen) VALUES (?, ?, ?, ?, ?, ?, 0)",
		hash, k.Name, k.Level, k.Group, zero(k.Until), k.Created.Unix())
	return err
}

func zero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func moment(unix int64) time.Time {
	if unix == 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0)
}

func (s *Store) keys(where string, args ...any) ([]Key, error) {
	return list(s, func(r *sql.Rows) (k Key, err error) {
		var until, created, seen int64
		err = r.Scan(&k.ID, &k.Name, &k.Level, &k.Group, &until, &created, &seen)
		k.Until, k.Created, k.Seen = moment(until), moment(created), moment(seen)
		return k, err
	}, "SELECT id, name, level, profiles, until, created, seen FROM api_keys "+where, args...)
}

// Keys returns all keys, the last one first.
func (s *Store) Keys() ([]Key, error) { return s.keys("ORDER BY id DESC") }

// Key finds a key that has not ended, or returns nil. It writes down that the key is in use, not more often than once in
// a few minutes.
func (s *Store) Key(hash []byte, now time.Time) (*Key, error) {
	found, err := s.keys("WHERE hash = ? AND (until = 0 OR until > ?)", hash, now.Unix())
	if err != nil || len(found) == 0 {
		return nil, err
	}
	k := &found[0]
	if now.Sub(k.Seen) > 5*time.Minute {
		_, err = s.db.Exec("UPDATE api_keys SET seen = ? WHERE id = ?", now.Unix(), k.ID)
	}
	return k, err
}

// DeleteKey takes a key away.
func (s *Store) DeleteKey(id int64) error {
	_, err := s.db.Exec("DELETE FROM api_keys WHERE id = ?", id)
	return err
}
