//go:build !linux

package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

// distribution is set by the linker only for the Windows portable binaries.
var distribution string

func Portable() bool { return runtime.GOOS == "windows" && distribution == "portable" }

func Locations() (Paths, error) {
	if runtime.GOOS == "windows" {
		if Portable() {
			exe, err := os.Executable()
			if err != nil {
				return Paths{}, err
			}
			root := filepath.Join(filepath.Dir(exe), "Data")
			return Paths{root, filepath.Join(root, "cache", "filters"), filepath.Join(root, "logs"), filepath.Join(root, "profile")}, nil
		}
		local, err := os.UserCacheDir() // %LocalAppData%
		if err != nil {
			return Paths{}, err
		}
		root := filepath.Join(local, "AB Chrome")
		return Paths{root, filepath.Join(root, "cache", "filters"), filepath.Join(root, "logs"), filepath.Join(root, "profile")}, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, err
	}
	logs := filepath.Join(root, "AB Chrome", "logs")
	if runtime.GOOS == "darwin" {
		logs = filepath.Join(filepath.Dir(root), "Logs", "AB Chrome")
	}
	return Paths{filepath.Join(root, "AB Chrome"), filepath.Join(cache, "AB Chrome", "filters"), logs, filepath.Join(root, "AB Chrome", "profile")}, nil
}

func (Paths) Migrate() error { return nil }
