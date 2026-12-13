package appupdate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func install(c candidate, _ bool) error {
	helper, err := os.Executable()
	if err != nil {
		return err
	}
	app := filepath.Clean(filepath.Join(filepath.Dir(helper), "../.."))
	if filepath.Base(app) != "AB Chrome.app" || helper != filepath.Join(app, "Contents/Helpers/abchrome") {
		return errors.New("unexpected bundle")
	}
	return replaceBundle(app, c)
}

func replaceBundle(app string, c candidate) error {
	dir, err := os.MkdirTemp(filepath.Dir(app), ".ab-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err = exec.Command("/usr/bin/ditto", "-x", "-k", c.Path, dir).Run(); err != nil {
		return err
	}
	next := filepath.Join(dir, "AB Chrome.app")
	if err = exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", next).Run(); err != nil {
		return err
	}
	for field, want := range map[string]string{"CFBundleIdentifier": "io.github.maoshultz-droid.abchrome", "CFBundleShortVersionString": c.Tag[1:]} {
		value, err := exec.Command("/usr/bin/plutil", "-extract", field, "raw", filepath.Join(next, "Contents/Info.plist")).Output()
		if err != nil || strings.TrimSpace(string(value)) != want {
			return errors.New("unexpected bundle metadata")
		}
	}
	if err = unix.RenamexNp(next, app, unix.RENAME_SWAP); err != nil {
		return err
	}
	return os.Remove(c.Path)
}
