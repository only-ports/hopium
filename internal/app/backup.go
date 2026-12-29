package app

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"filippo.io/age"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/problem"
)

// A backup is a tar.gz that age has encrypted with a password, so it can be opened without Hopium too:
// age -d FILE | tar -xz.

const maxBackup = 1 << 30 // unpacked

// skipped is what a new machine makes for itself.
var skipped = []string{secretsDir + "/.lock", secretsDir + "/first_code"}

// Backup writes everything into one encrypted file. Extra files come along under the given names.
func (a *App) Backup(to io.Writer, password string, extra map[string]string) error {
	if err := a.load(); err != nil {
		return err
	}
	_, f, err := a.edit()
	if err != nil {
		return err
	}
	parts := []string{fileName, secretsDir, appliedDir, versionsDir, listsDir, spentName}
	for _, x := range f.Filters {
		if x.File != "" && !slices.Contains(parts, x.File) {
			parts = append(parts, filepath.ToSlash(x.File))
		}
	}
	lock, err := age.NewScryptRecipient(password)
	if err != nil {
		return err
	}
	safe, err := age.Encrypt(to, lock)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(safe)
	t := tar.NewWriter(z)
	add := func(name, from string) error {
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), ModTime: a.Now(), Format: tar.FormatPAX}); err != nil {
			return err
		}
		_, err = t.Write(data)
		return err
	}
	folder := os.DirFS(a.Dir)
	for _, part := range parts {
		err := fs.WalkDir(folder, part, func(name string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() || slices.Contains(skipped, name) || strings.HasPrefix(path.Base(name), ".new-") {
				return err
			}
			return add(name, filepath.Join(a.Dir, name))
		})
		if err != nil {
			return err
		}
	}
	for name, from := range extra {
		if err := add(name, from); err != nil {
			return err
		}
	}
	return errors.Join(t.Close(), z.Close(), safe.Close())
}

// Restore puts a backup into the folder. What was there moves into a folder of its own, whose name is returned. Nothing
// happens when the backup is damaged or the password is wrong.
func (a *App) Restore(from io.Reader, password string) (was string, err error) {
	key, err := age.NewScryptIdentity(password)
	if err != nil {
		return "", err
	}
	key.SetMaxWorkFactor(20)
	open, err := age.Decrypt(from, key)
	if err != nil {
		var no *age.NoIdentityMatchError
		if errors.As(err, &no) {
			return "", problem.New("backup-password")
		}
		return "", problem.New("backup-damaged", "detail", err)
	}
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return "", err
	}
	fresh, err := os.MkdirTemp(a.Dir, ".restored-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(fresh)
	if err := unpack(open, fresh); err != nil {
		return "", problem.New("backup-damaged", "detail", err)
	}
	data, err := os.ReadFile(filepath.Join(fresh, fileName))
	if err != nil {
		return "", problem.New("backup-damaged", "detail", fileName)
	}
	if _, err := fleet.Parse(fileName, data); err != nil {
		return "", err
	}
	if _, err := keys.ReadSeed(filepath.Join(fresh, secretsDir, seedName)); err != nil {
		return "", problem.New("backup-damaged", "detail", seedName)
	}
	parts, err := os.ReadDir(fresh)
	if err != nil {
		return "", err
	}
	was = "before-restore-" + a.Now().UTC().Format(versionTime)
	moved := false
	for _, p := range parts {
		here := filepath.Join(a.Dir, p.Name())
		if _, err := os.Lstat(here); err == nil {
			if !moved {
				if err := os.Mkdir(filepath.Join(a.Dir, was), 0o700); err != nil {
					return "", err
				}
				moved = true
			}
			if err := os.Rename(here, filepath.Join(a.Dir, was, p.Name())); err != nil {
				return was, err
			}
		}
		if err := os.Rename(filepath.Join(fresh, p.Name()), here); err != nil {
			return was, err
		}
	}
	if !moved {
		was = ""
	}
	return was, nil
}

func unpack(from io.Reader, to string) error {
	z, err := gzip.NewReader(from)
	if err != nil {
		return err
	}
	left := int64(maxBackup)
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			_, err := io.Copy(io.Discard, io.LimitReader(z, 1<<20)) // the end carries the checksum
			return err
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || !filepath.IsLocal(h.Name) || h.Size > left {
			return fmt.Errorf("%s does not belong there", h.Name)
		}
		left -= h.Size
		name := filepath.Join(to, filepath.FromSlash(h.Name))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		data, err := io.ReadAll(t)
		if err != nil {
			return err
		}
		if err := os.WriteFile(name, data, 0o600); err != nil {
			return err
		}
	}
}
