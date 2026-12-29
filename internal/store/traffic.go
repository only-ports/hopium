package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	hour        = 3600
	keepTraffic = 400 * 24 * time.Hour
)

// AddTraffic takes the counters of a server, which grow from the start of its Xray, and writes down what is new. A counter
// that has become smaller began anew.
func (s *Store) AddTraffic(now time.Time, server string, counters map[string]int64) error {
	return s.change(func(tx *sql.Tx) error {
		was := map[string]int64{}
		rows, err := tx.Query("SELECT name, value FROM counters WHERE server = ?", server)
		if err != nil {
			return err
		}
		for rows.Next() {
			var name string
			var value int64
			if err := rows.Scan(&name, &value); err != nil {
				return errors.Join(err, rows.Close())
			}
			was[name] = value
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM counters WHERE server = ?", server); err != nil {
			return err
		}
		at := now.Unix() / hour * hour
		for name, value := range counters {
			fresh := value
			if value >= was[name] {
				fresh -= was[name]
			}
			_, err := tx.Exec("INSERT INTO counters (server, name, value) VALUES (?, ?, ?)", server, name, value)
			if err != nil {
				return err
			}
			if fresh == 0 {
				continue
			}
			if _, err := tx.Exec("INSERT INTO traffic (hour, server, name, bytes) VALUES (?, ?, ?, ?) ON CONFLICT DO UPDATE SET bytes = bytes + excluded.bytes", at, server, name, fresh); err != nil {
				return err
			}
			if profile, _, ok := strings.Cut(name, "|"); ok {
				if _, err := tx.Exec("INSERT INTO totals (profile, bytes) VALUES (?, ?) ON CONFLICT DO UPDATE SET bytes = bytes + excluded.bytes", profile, fresh); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec("DELETE FROM traffic WHERE hour < ?", now.Add(-keepTraffic).Unix())
		return err
	})
}

// Traffic is what went through a server in a piece of time. The name is "profile|route", or "link:" and the server it came from.
type Traffic struct {
	At     int64
	Server string
	Name   string
	Bytes  int64
}

// Traffic returns what went through since a moment, in pieces of so many seconds.
func (s *Store) Traffic(from time.Time, piece int64) ([]Traffic, error) {
	return list(s, func(r *sql.Rows) (x Traffic, err error) { return x, r.Scan(&x.At, &x.Server, &x.Name, &x.Bytes) },
		"SELECT hour / ?1 * ?1 AS at, server, name, sum(bytes) FROM traffic WHERE hour >= ?2 GROUP BY at, server, name ORDER BY at", piece, from.Unix())
}

// UsedSince returns the bytes of every profile since a moment.
func (s *Store) UsedSince(from time.Time) (map[string]int64, error) {
	rows, err := s.Traffic(from, 1<<40)
	out := map[string]int64{}
	for _, x := range rows {
		if profile, _, ok := strings.Cut(x.Name, "|"); ok {
			out[profile] += x.Bytes
		}
	}
	return out, err
}

// Totals returns the bytes of every profile for all time.
func (s *Store) Totals() (map[string]int64, error) {
	type row struct {
		profile string
		bytes   int64
	}
	rows, err := list(s, func(r *sql.Rows) (x row, err error) { return x, r.Scan(&x.profile, &x.bytes) }, "SELECT profile, bytes FROM totals")
	out := map[string]int64{}
	for _, x := range rows {
		out[x.profile] = x.bytes
	}
	return out, err
}

// Health tells whether a server is known to be down and since when.
func (s *Store) Health(server string) (isDown bool, since time.Time, err error) {
	var at int64
	err = s.db.QueryRow("SELECT is_down, since FROM health WHERE server = ?", server).Scan(&isDown, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, time.Time{}, nil
	}
	return isDown, time.Unix(at, 0), err
}

// SetHealth writes down how a server is. It returns true when that is news.
func (s *Store) SetHealth(server string, isDown bool, now time.Time) (bool, error) {
	was, since, err := s.Health(server)
	if err != nil || was == isDown && !since.IsZero() {
		return false, err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO health (server, is_down, since) VALUES (?, ?, ?)", server, isDown, now.Unix())
	return isDown || !since.IsZero(), err
}

// Tell returns true once for everything, so that nobody hears the same twice. It forgets after a year.
func (s *Store) Tell(what string, now time.Time) (bool, error) {
	if _, err := s.db.Exec("DELETE FROM told WHERE at < ?", now.Add(-keepEvents).Unix()); err != nil {
		return false, err
	}
	return changed(s.db.Exec("INSERT OR IGNORE INTO told (what, at) VALUES (?, ?)", what, now.Unix()))
}

// Unsay lets Tell return true for this once more.
func (s *Store) Unsay(what string) error {
	_, err := s.db.Exec("DELETE FROM told WHERE what = ?", what)
	return err
}

// Option reads a setting of the panel. It stays as it was when there is none.
func (s *Store) Option(name string, to any) error {
	var text string
	err := s.db.QueryRow("SELECT value FROM options WHERE name = ?", name).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), to)
}

// SetOption keeps a setting of the panel. Secrets do not belong here.
func (s *Store) SetOption(name string, value any) error {
	text, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO options (name, value) VALUES (?, ?)", name, string(text))
	return err
}

// Copy writes the whole database into a new file.
func (s *Store) Copy(path string) error {
	_, err := s.db.Exec("VACUUM INTO ?", path)
	return err
}
