package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func linuxPaths(t *testing.T) Paths {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, "relative")
	}
	p, err := Locations()
	if err != nil {
		t.Fatal(err)
	}
	if p.Profile != filepath.Join(home, ".local/share/AB Chrome/profile") || p.Logs != filepath.Join(home, ".local/state/AB Chrome/logs") || p.Root != filepath.Join(home, ".config/AB Chrome") || p.Cache != filepath.Join(home, ".cache/AB Chrome/filters") {
		t.Fatal(p)
	}
	return p
}

func marker(t *testing.T, dir, value string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "marker"), []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}
func checkMarker(t *testing.T, dir, value string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "marker"))
	if err != nil || string(b) != value {
		t.Fatal(dir, string(b), err)
	}
}

func TestMigrate(t *testing.T) {
	p := linuxPaths(t)
	old := filepath.Join(p.Root, "profile")
	marker(t, old, "profile")
	marker(t, filepath.Join(p.Root, "logs"), "logs")
	marker(t, p.Root, "settings")
	lock, err := LockProfile(old)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Migrate(); err == nil {
		t.Fatal("moved busy profile")
	}
	lock.Close()
	for i := 0; i < 2; i++ {
		if err = p.Migrate(); err != nil {
			t.Fatal(err)
		}
	}
	checkMarker(t, p.Profile, "profile")
	checkMarker(t, p.Logs, "logs")
	checkMarker(t, p.Root, "settings")
}

func TestConflict(t *testing.T) {
	p := linuxPaths(t)
	old := filepath.Join(p.Root, "profile")
	marker(t, old, "old")
	marker(t, filepath.Join(p.Root, "logs"), "logs")
	marker(t, p.Logs, "new")
	if err := p.Migrate(); err == nil {
		t.Fatal("accepted log conflict")
	}
	checkMarker(t, old, "old")
	checkMarker(t, p.Logs, "new")
	marker(t, p.Profile, "new")
	if err := p.Migrate(); err == nil {
		t.Fatal("accepted profile conflict")
	}
	checkMarker(t, old, "old")
	checkMarker(t, p.Profile, "new")
}

func TestFindChromeLinux(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if _, err := FindChrome(); err == nil {
		t.Fatal("unexpected browser")
	}
	for _, name := range []string{"chromium-browser", "chromium", "google-chrome-stable", "google-chrome"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
		if got, err := FindChrome(); err != nil || got != path {
			t.Fatal(got, err)
		}
	}
}
