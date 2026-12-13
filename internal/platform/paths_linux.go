package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func Locations() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	if !filepath.IsAbs(home) {
		return Paths{}, errors.New("HOME must be absolute")
	}
	base := func(key, fallback string) string {
		dir := os.Getenv(key)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(home, fallback)
		}
		return filepath.Join(dir, "AB Chrome")
	}
	return Paths{
		Root:    base("XDG_CONFIG_HOME", ".config"),
		Cache:   filepath.Join(base("XDG_CACHE_HOME", ".cache"), "filters"),
		Profile: filepath.Join(base("XDG_DATA_HOME", ".local/share"), "profile"),
		Logs:    filepath.Join(base("XDG_STATE_HOME", ".local/state"), "logs"),
	}, nil
}

// Migrate only at browser launch. Never merge profiles or copy live databases.
// Preflight both moves, then use no-replace renames. A retry skips completed moves.
func (p Paths) Migrate() error {
	type move struct{ from, to string }
	var moves []move
	for _, m := range []move{{filepath.Join(p.Root, "profile"), p.Profile}, {filepath.Join(p.Root, "logs"), p.Logs}} {
		if m.from == m.to {
			continue
		}
		src, err := os.Lstat(m.from)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !src.IsDir() {
			return fmt.Errorf("expected directory at %s", m.from)
		}
		dst, err := os.Lstat(m.to)
		if err == nil {
			if os.SameFile(src, dst) {
				continue
			}
			return fmt.Errorf("migration conflict: both %s and %s exist", m.from, m.to)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if m.to == p.Profile {
			lock, err := LockProfile(m.from)
			if err != nil {
				return fmt.Errorf("close AB Chrome before migrating %s: %w", m.from, err)
			}
			defer lock.Close()
		}
		moves = append(moves, m)
	}
	for _, m := range moves {
		if err := os.MkdirAll(filepath.Dir(m.to), 0700); err != nil {
			return err
		}
		if err := unix.Renameat2(unix.AT_FDCWD, m.from, unix.AT_FDCWD, m.to, unix.RENAME_NOREPLACE); err != nil {
			return fmt.Errorf("cannot migrate %s to %s: %w", m.from, m.to, err)
		}
	}
	return nil
}
