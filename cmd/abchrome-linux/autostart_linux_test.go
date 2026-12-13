//go:build gtk && cgo

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogin(t *testing.T) {
	file := filepath.Join(t.TempDir(), "autostart", "abchrome.desktop")
	if err := setLogin(file, "/tmp/AB Chrome/100% ready", true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), "Exec=\"/tmp/AB Chrome/100%% ready\" --background\n") {
		t.Fatal(string(b), err)
	}
	if setLogin(file, "/tmp/bad\nExec=oops", true) == nil {
		t.Fatal("accepted newline")
	}
	for i := 0; i < 2; i++ {
		if err := setLogin(file, "", false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
