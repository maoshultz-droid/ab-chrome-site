package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "AB Chrome", "profile")
	lock, err := LockProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if second, err := LockProfile(path); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		if second != nil {
			second.Close()
		}
		t.Fatalf("duplicate launch: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := LockProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}

func TestRejectInheritedACL(t *testing.T) {
	path := t.TempDir()
	if f, err := LockProfile(path); err == nil {
		f.Close()
		t.Fatal("accepted inherited ACL")
	}
	if _, err := os.Stat(filepath.Join(path, ".abchrome.lock")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestFindWindowsChrome(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)", "LocalAppData"} {
		t.Setenv(key, "")
	}
	t.Setenv("PATH", root)
	if err := os.WriteFile(filepath.Join(root, "chrome.exe"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := FindChrome(); err == nil {
		t.Fatal("accepted PATH executable")
	}
	for _, key := range []string{"LocalAppData", "ProgramFiles(x86)", "ProgramW6432", "ProgramFiles"} {
		dir := filepath.Join(root, key)
		t.Setenv(key, dir)
		exe := filepath.Join(dir, "Google", "Chrome", "Application", "chrome.exe")
		if err := os.MkdirAll(filepath.Dir(exe), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := FindChrome(); err != nil || got != exe {
			t.Fatal(got, err)
		}
	}
}
