// Package platform isolates OS-specific filesystem and browser conventions.
package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Paths struct{ Root, Cache, Logs, Profile string }

func FindChrome() (string, error) {
	var names []string
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		const app = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		names = []string{app, filepath.Join(home, app)}
	case "windows":
		for _, key := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)", "LocalAppData"} {
			if dir := os.Getenv(key); filepath.IsAbs(dir) {
				names = append(names, filepath.Join(dir, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
		for _, path := range names {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path, nil
			}
		}
		return "", errors.New("Google Chrome not found in Program Files or LocalAppData")
	case "linux":
		names = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"}
	default:
		return "", errors.New("managed Chrome is not supported on " + runtime.GOOS)
	}
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("Chrome or Chromium not found")
}
