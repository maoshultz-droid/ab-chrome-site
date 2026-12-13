package appupdate

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

func install(c candidate, _ bool) error {
	exe, err := os.Executable()
	if err != nil || exe != "/usr/bin/abchrome-linux" {
		return errors.New("not a DEB installation")
	}
	for field, want := range map[string]string{"Package": "abchrome", "Version": c.Tag[1:], "Architecture": "amd64"} {
		value, err := exec.Command("/usr/bin/dpkg-deb", "-f", c.Path, field).Output()
		if err != nil || strings.TrimSpace(string(value)) != want {
			return errors.New("unexpected DEB metadata")
		}
	}
	// Polkit handles desktop authorization. APT resolves dependencies and
	// must not remove installed software or downgrade packages.
	if err := exec.Command("/usr/bin/pkexec", "/usr/bin/apt-get", "--assume-yes", "--no-remove", "install", c.Path).Run(); err != nil {
		return err
	}
	return os.Remove(c.Path)
}
