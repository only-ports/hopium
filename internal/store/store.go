// Package store is the database of the panel: its owner, logins, jobs and the journal. What the fleet needs is
// in hopium.yaml and in the secrets, so without this file everybody keeps their access.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	_ "modernc.org/sqlite" // the driver

	"github.com/only-ports/hopium/internal/problem"
)

// Store is an open database.
type Store struct{ db *sql.DB }

// Every change of the structure is one step, they are never edited afterwards. The number of the last one is
// kept as user_version.
var steps = []string{`
CREATE TABLE owner (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	password TEXT NOT NULL,
	secret BLOB NOT NULL,
	confirmed INTEGER NOT NULL DEFAULT 0,
	last_step INTEGER NOT NULL DEFAULT 0,
	language TEXT NOT NULL DEFAULT ''
);
CREATE TABLE sessions (
	id INTEGER PRIMARY KEY,
	token BLOB NOT NULL UNIQUE,
	is_whole INTEGER NOT NULL,
	device TEXT NOT NULL,
	created INTEGER NOT NULL,
	seen INTEGER NOT NULL
);
CREATE TABLE spare_codes (hash BLOB PRIMARY KEY);
CREATE TABLE journal (
	id INTEGER PRIMARY KEY,
	at INTEGER NOT NULL,
	code TEXT NOT NULL,
	details TEXT NOT NULL
);
CREATE TABLE jobs (
	server TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	state TEXT NOT NULL,
	problems TEXT NOT NULL,
	started INTEGER NOT NULL,
	ended INTEGER NOT NULL
);
CREATE TABLE used_profiles (id TEXT PRIMARY KEY, at INTEGER NOT NULL);
`, `
CREATE TABLE traffic (
	hour INTEGER NOT NULL,
	server TEXT NOT NULL,
	name TEXT NOT NULL,
	bytes INTEGER NOT NULL,
	PRIMARY KEY (hour, server, name)
) WITHOUT ROWID;
CREATE TABLE counters (
	server TEXT NOT NULL,
	name TEXT NOT NULL,
	value INTEGER NOT NULL,
	PRIMARY KEY (server, name)
) WITHOUT ROWID;
CREATE TABLE totals (profile TEXT PRIMARY KEY, bytes INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE health (server TEXT PRIMARY KEY, is_down INTEGER NOT NULL, since INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE told (what TEXT PRIMARY KEY, at INTEGER NOT NULL) WITHOUT ROWID;
CREATE TABLE options (name TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;
`, `
CREATE TABLE api_keys (
	id INTEGER PRIMARY KEY,
	hash BLOB NOT NULL UNIQUE,
	name TEXT NOT NULL,
	level TEXT NOT NULL,
	profiles TEXT NOT NULL,
	until INTEGER NOT NULL,
	created INTEGER NOT NULL,
	seen INTEGER NOT NULL
);
`}

// Open opens the database or makes a new one.
func Open(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // with the right mode from the start
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	return s.change(func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version > len(steps) {
			return problem.New("database-newer", "version", version, "known", len(steps))
		}
		for _, step := range steps[version:] {
			if _, err := tx.Exec(step); err != nil {
				return err
			}
		}
		_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(steps)))
		return err
	})
}

func (s *Store) change(f func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// Owner is the only account of the panel.
type Owner struct {
	Password  string // a hash of it
	Secret    []byte // of the app with codes
	Confirmed bool   // a code of the app has fitted once, since then codes are needed
	Language  string
}

// Owner returns the owner or nil while there is none. Nothing else decides whether the panel can be taken.
func (s *Store) Owner() (*Owner, error) {
	var o Owner
	err := s.db.QueryRow("SELECT password, secret, confirmed, language FROM owner").Scan(&o.Password, &o.Secret, &o.Confirmed, &o.Language)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &o, err
}

// AddOwner makes the owner. It returns false when somebody was faster.
func (s *Store) AddOwner(o Owner) (bool, error) {
	r, err := s.db.Exec("INSERT OR IGNORE INTO owner (id, password, secret, language) VALUES (1, ?, ?, ?)", o.Password, o.Secret, o.Language)
	return changed(r, err)
}

func changed(r sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// UseStep takes the time step of a code from the app, so that the code does not work again.
func (s *Store) UseStep(step int64) (bool, error) {
	return changed(s.db.Exec("UPDATE owner SET last_step = ?, confirmed = 1 WHERE last_step < ?", step, step))
}

// SetPassword replaces the password and ends every login but one.
func (s *Store) SetPassword(hash string, keep int64) error {
	return s.change(func(tx *sql.Tx) error {
		_, err1 := tx.Exec("UPDATE owner SET password = ?", hash)
		_, err2 := tx.Exec("DELETE FROM sessions WHERE id <> ?", keep)
		return errors.Join(err1, err2)
	})
}

// DropCodes turns codes off. The secret is for the next app: the old one must not work again.
func (s *Store) DropCodes(next []byte) error {
	return s.change(func(tx *sql.Tx) error {
		_, err1 := tx.Exec("UPDATE owner SET secret = ?, confirmed = 0, last_step = 0", next)
		_, err2 := tx.Exec("DELETE FROM spare_codes")
		return errors.Join(err1, err2)
	})
}

const optionLanguage = "language"

// Language returns the language of the owner. Behind a proxy that checks the login there may be no owner.
func (s *Store) Language() (language string, err error) {
	o, err := s.Owner()
	if err != nil {
		return "", err
	}
	if o != nil && o.Language != "" {
		return o.Language, nil
	}
	err = s.Option(optionLanguage, &language)
	return language, err
}

// SetLanguage writes down the language of the owner.
func (s *Store) SetLanguage(language string) error {
	_, err := s.db.Exec("UPDATE owner SET language = ?", language)
	return errors.Join(err, s.SetOption(optionLanguage, language))
}

// SetSpareCodes replaces the spare codes with new ones, given as hashes.
func (s *Store) SetSpareCodes(hashes [][]byte) error {
	return s.change(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM spare_codes"); err != nil {
			return err
		}
		for _, h := range hashes {
			if _, err := tx.Exec("INSERT INTO spare_codes (hash) VALUES (?)", h); err != nil {
				return err
			}
		}
		return nil
	})
}

// UseSpareCode takes a spare code away. It returns false when there is no such code.
func (s *Store) UseSpareCode(hash []byte) (bool, error) {
	return changed(s.db.Exec("DELETE FROM spare_codes WHERE hash = ?", hash))
}

// SpareCodes returns how many are left.
func (s *Store) SpareCodes() (n int, err error) {
	err = s.db.QueryRow("SELECT count(*) FROM spare_codes").Scan(&n)
	return n, err
}

// Session is a login.
type Session struct {
	ID      int64
	Device  string
	Created time.Time
	Seen    time.Time
}

// AddSession remembers a login by the hash of its token.
func (s *Store) AddSession(token []byte, x Session) error {
	_, err := s.db.Exec("INSERT INTO sessions (token, is_whole, device, created, seen) VALUES (?, ?, ?, ?, ?)",
		token, true, x.Device, x.Created.Unix(), x.Created.Unix())
	return err
}

// Session finds a login that was used after a moment, or returns nil.
func (s *Store) Session(token []byte, after time.Time) (*Session, error) {
	list, err := s.sessions("WHERE is_whole AND token = ? AND seen > ?", token, after.Unix())
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// Sessions returns the logins that were used after a moment, the last one first.
func (s *Store) Sessions(after time.Time) ([]Session, error) {
	return s.sessions("WHERE is_whole AND seen > ? ORDER BY seen DESC, id DESC", after.Unix())
}

func (s *Store) sessions(where string, args ...any) ([]Session, error) {
	return list(s, func(r *sql.Rows) (x Session, err error) {
		var created, seen int64
		err = r.Scan(&x.ID, &x.Device, &created, &seen)
		x.Created, x.Seen = time.Unix(created, 0), time.Unix(seen, 0)
		return x, err
	}, "SELECT id, device, created, seen FROM sessions "+where, args...)
}

func list[T any](s *Store, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		x, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SeenSession writes down that a login is still in use.
func (s *Store) SeenSession(id int64, now time.Time) error {
	_, err := s.db.Exec("UPDATE sessions SET seen = ? WHERE id = ?", now.Unix(), id)
	return err
}

// EndSession logs one login out.
func (s *Store) EndSession(id int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}

// EndOtherSessions logs everybody out except one login. Zero leaves nobody.
func (s *Store) EndOtherSessions(id int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE id <> ?", id)
	return err
}

// Event is a line of the journal: a code and what it is about, the text is made when it is shown.
type Event struct {
	ID     int64
	At     time.Time
	Code   string
	Values map[string]string
}

const keepEvents = 366 * 24 * time.Hour

// Note writes an event into the journal and forgets what is older than a year.
func (s *Store) Note(now time.Time, code string, values map[string]string) error {
	text, err := json.Marshal(values)
	if err != nil {
		return err
	}
	_, err1 := s.db.Exec("INSERT INTO journal (at, code, details) VALUES (?, ?, ?)", now.Unix(), code, string(text))
	_, err2 := s.db.Exec("DELETE FROM journal WHERE at < ?", now.Add(-keepEvents).Unix())
	return errors.Join(err1, err2)
}

// Journal returns events before an id, the last one first. Zero is from the end.
func (s *Store) Journal(before int64, limit int) ([]Event, error) {
	if before == 0 {
		before = 1 << 62
	}
	return list(s, func(r *sql.Rows) (x Event, err error) {
		var at int64
		var text string
		if err := r.Scan(&x.ID, &at, &x.Code, &text); err != nil {
			return x, err
		}
		x.At = time.Unix(at, 0)
		return x, json.Unmarshal([]byte(text), &x.Values)
	}, "SELECT id, at, code, details FROM journal WHERE id < ? ORDER BY id DESC LIMIT ?", before, limit)
}

// Job is the last long work on a server.
type Job struct {
	Server   string
	Kind     string // apply or remove
	State    string // running, done or failed
	Problems json.RawMessage
	Started  time.Time
	Ended    time.Time
}

// SetJob writes a job in place of the one before it.
func (s *Store) SetJob(j Job) error {
	if j.Problems == nil {
		j.Problems = json.RawMessage("[]")
	}
	_, err := s.db.Exec("INSERT OR REPLACE INTO jobs (server, kind, state, problems, started, ended) VALUES (?, ?, ?, ?, ?, ?)",
		j.Server, j.Kind, j.State, string(j.Problems), j.Started.Unix(), j.Ended.Unix())
	return err
}

// DeleteJob forgets the job of a server.
func (s *Store) DeleteJob(server string) error {
	_, err := s.db.Exec("DELETE FROM jobs WHERE server = ?", server)
	return err
}

// Jobs returns the last job of every server.
func (s *Store) Jobs() ([]Job, error) {
	return list(s, func(r *sql.Rows) (j Job, err error) {
		var problems string
		var started, ended int64
		err = r.Scan(&j.Server, &j.Kind, &j.State, &problems, &started, &ended)
		j.Problems, j.Started, j.Ended = json.RawMessage(problems), time.Unix(started, 0), time.Unix(ended, 0)
		return j, err
	}, "SELECT server, kind, state, problems, started, ended FROM jobs")
}

// UsedProfile writes down that somebody has connected with a profile.
func (s *Store) UsedProfile(id string, now time.Time) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO used_profiles (id, at) VALUES (?, ?)", id, now.Unix())
	return err
}

// UsedProfiles returns the ids of profiles somebody has connected with.
func (s *Store) UsedProfiles() (map[string]bool, error) {
	ids, err := list(s, func(r *sql.Rows) (id string, err error) { return id, r.Scan(&id) }, "SELECT id FROM used_profiles")
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
