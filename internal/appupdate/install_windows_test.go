package appupdate

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPortableUpgrade(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "Data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(data, "config.json")
	cli := filepath.Join(dir, "abchrome.exe")
	gui := filepath.Join(dir, "abchrome-windows.exe")
	for _, file := range []string{marker, cli} {
		if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "candidate.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, key := range []string{"abchrome.exe", "abchrome-windows.exe", "Data/config.json"} {
		w, err := z.Create(key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("MZnew")); err != nil {
			t.Fatal(err)
		}
	}
	if z.Close() != nil || f.Close() != nil {
		t.Fatal("write zip")
	}
	if replacePortable(dir, path) == nil {
		t.Fatal("missing original")
	}
	if b, _ := os.ReadFile(cli); string(b) != "original" {
		t.Fatal("rollback failed")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(gui, image, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gui, "-test.run=^TestRunningPortable$")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	for _, exe := range []string{cli, gui} {
		if b, _ := os.ReadFile(exe); string(b) != "MZnew" {
			t.Fatal("not updated")
		}
	}
	if b, _ := os.ReadFile(marker); string(b) != "original" {
		t.Fatal("overwrote user data")
	}
}

// Run only inside the disposable copy created by TestPortableUpgrade.
func TestRunningPortable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil || filepath.Base(exe) != "abchrome-windows.exe" {
		t.Skip("requires disposable GUI copy")
	}
	dir := filepath.Dir(exe)
	if err = replacePortable(dir, filepath.Join(dir, "candidate.zip")); err != nil {
		t.Fatal(err)
	}
}
