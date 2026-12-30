package panel

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/store"
)

const (
	backupsDir  = "backups"
	backupTime  = "20060102T150405Z"
	keepBackups = 14
	restorePath = "POST /setup/restore"
)

func (p *Panel) backupPassword() (string, error) {
	data, err := keys.ReadSecret(filepath.Join(p.Dir, "secrets", "backup_password"))
	if problem.Code(err) == "secret-missing" {
		return "", nil
	}
	return strings.TrimSuffix(string(data), "\n"), err
}

// backups returns the files, the newest first.
func (p *Panel) backups() []api.Backup {
	files, _ := os.ReadDir(filepath.Join(p.Dir, backupsDir))
	var out []api.Backup
	for _, f := range files {
		middle, _ := strings.CutPrefix(f.Name(), "hopium-")
		at, err := time.Parse(backupTime, strings.TrimSuffix(middle, ".tar.gz.age"))
		info, err2 := f.Info()
		if err == nil && err2 == nil {
			out = append(out, api.Backup{Name: f.Name(), At: at.Unix(), Size: info.Size()})
		}
	}
	slices.SortFunc(out, func(a, b api.Backup) int { return int(b.At - a.At) })
	return out
}

// backup makes a file when there is a password for it, and forgets the oldest ones.
func (p *Panel) backup() (string, error) {
	password, err := p.backupPassword()
	if err != nil || password == "" {
		return "", err
	}
	folder := filepath.Join(p.Dir, backupsDir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	copied := filepath.Join(folder, ".copy.db")
	_ = os.Remove(copied)
	if err := p.store.Copy(copied); err != nil {
		return "", err
	}
	defer os.Remove(copied)
	var b bytes.Buffer
	if err := p.app().Backup(&b, password, map[string]string{Database: copied}); err != nil {
		return "", err
	}
	name := "hopium-" + p.Now().UTC().Format(backupTime) + ".tar.gz.age"
	if err := fleet.WriteFile(filepath.Join(folder, name), b.Bytes(), 0o600); err != nil {
		return "", err
	}
	list := p.backups()
	for _, old := range list[min(len(list), keepBackups):] {
		_ = os.Remove(filepath.Join(folder, old.Name))
	}
	return name, nil
}

func (p *Panel) setBackupPassword(r *request, in api.BackupPassword) (api.None, error) {
	if err := p.again(r, in.Code); err != nil {
		return api.None{}, err
	}
	if !login.LongEnough(in.Password) {
		return api.None{}, refuse(http.StatusUnprocessableEntity, "password-short", "least", login.LeastPassword)
	}
	if err := fleet.WriteFile(filepath.Join(p.Dir, "secrets", "backup_password"), []byte(in.Password+"\n"), 0o600); err != nil {
		return api.None{}, err
	}
	p.note("backup-password")
	_, err := p.backup()
	return api.None{}, err
}

func (p *Panel) backupNow(*request, api.None) (api.None, error) {
	name, err := p.backup()
	if err == nil && name == "" {
		err = problem.New("backup-no-password")
	}
	return api.None{}, err
}

func (p *Panel) takeBackup(r *request, in api.TakeBackup) (api.File, error) {
	if err := p.again(r, in.Code); err != nil {
		return api.File{}, err
	}
	if !slices.ContainsFunc(p.backups(), func(b api.Backup) bool { return b.Name == in.Name }) {
		return api.File{}, refuse(http.StatusNotFound, "not-found")
	}
	data, err := os.ReadFile(filepath.Join(p.Dir, backupsDir, in.Name))
	if err == nil {
		p.note("backup-taken")
	}
	return api.File{Name: in.Name, Data: data}, err
}

// restore puts a backup in the place of an empty panel. The owner of that panel logs in as before.
func (p *Panel) restore(_ *request, in api.Restore) (api.None, error) {
	p.whole.Lock()
	defer p.whole.Unlock()
	code, err := p.FirstCode()
	switch {
	case err != nil:
		return api.None{}, err
	case code == "":
		return api.None{}, refuse(http.StatusConflict, "owner-exists")
	}
	if err := p.try("first-code-wrong", func() (bool, error) { return login.SameCode(code, in.Code), nil }); err != nil {
		return api.None{}, err
	}
	if err := p.store.Close(); err != nil {
		return api.None{}, err
	}
	_, failed := p.app().Restore(bytes.NewReader(in.Data), in.Password)
	fresh, err := store.Open(filepath.Join(p.Dir, Database))
	if err != nil {
		return api.None{}, errors.Join(failed, err)
	}
	p.store = fresh
	if failed != nil {
		return api.None{}, failed
	}
	if o, err := fresh.Owner(); err != nil || o == nil {
		return api.None{}, err
	}
	if err := os.Remove(filepath.Join(p.Dir, "secrets", firstCode)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return api.None{}, err
	}
	p.note("restored")
	return api.None{}, p.recallJobs()
}
