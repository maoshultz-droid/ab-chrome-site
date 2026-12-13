package platform

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestLocations(t *testing.T) {
	home := t.TempDir()
	join := func(s string) string { return filepath.Join(home, s) }
	t.Setenv("HOME", home)
	var want Paths
	switch runtime.GOOS {
	case "darwin":
		want = Paths{join("Library/Application Support/AB Chrome"), join("Library/Caches/AB Chrome/filters"), join("Library/Logs/AB Chrome"), join("Library/Application Support/AB Chrome/profile")}
	case "linux":
		t.Setenv("XDG_CONFIG_HOME", join("config"))
		t.Setenv("XDG_CACHE_HOME", join("cache"))
		t.Setenv("XDG_DATA_HOME", join("data"))
		t.Setenv("XDG_STATE_HOME", join("state"))
		want = Paths{join("config/AB Chrome"), join("cache/AB Chrome/filters"), join("state/AB Chrome/logs"), join("data/AB Chrome/profile")}
	case "windows":
		t.Setenv("LocalAppData", home)
		want = Paths{join("AB Chrome"), join("AB Chrome/cache/filters"), join("AB Chrome/logs"), join("AB Chrome/profile")}
	}
	if got, err := Locations(); err != nil || got != want {
		t.Fatalf("Locations: %+v, %v; want %+v", got, err, want)
	}
}
