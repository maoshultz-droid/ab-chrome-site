//go:build darwin || linux

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "profile")
	f, err := LockProfile(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = LockProfile(p); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("second lock: %v", err)
	}
	f.Close()
	f, err = LockProfile(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	link := p + "-link"
	if err = os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if _, err = LockProfile(link); err == nil {
		t.Fatal("accepted symlink")
	}
}
