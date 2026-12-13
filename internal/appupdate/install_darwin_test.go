package appupdate

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	abchrome "github.com/maoshultz-droid/ab-chrome"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBundleUpgrade(t *testing.T) {
	path := os.Getenv("AB_TEST_PACKAGE")
	if path == "" {
		t.Skip("requires built bundle")
	}
	dir := t.TempDir()
	app := filepath.Join(dir, "AB Chrome.app")
	if err := exec.Command("/usr/bin/ditto", "-x", "-k", os.Getenv("AB_PREVIOUS"), dir).Run(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c := candidate{Path: filepath.Join(dir, "update.zip"), Tag: "v0.0.0"}
	if err = os.WriteFile(c.Path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if replaceBundle(app, c) == nil {
		t.Fatal("incorrect version accepted")
	}
	tag := "v" + abchrome.Version()
	name := filename(tag, "darwin", false)
	manifest := fmt.Sprintf("%x  %s\n", sha256.Sum256(b), name)
	meta := func(n, v string) asset {
		return asset{n, fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(v))), int64(len(v))}
	}
	api, _ := json.Marshal([]release{{Tag: tag, Assets: []asset{meta(name, string(b)), meta("SHA256SUMS", manifest)}}})
	base := "https://github.com/" + repo + "/releases/download/" + tag + "/"
	mock(t, map[string]string{index: string(api), base + name: string(b), base + "SHA256SUMS": manifest})
	next, err := download(t.Context(), dir, "v0.9.3", "darwin", false)
	if err != nil || next == nil || next.verify() != nil {
		t.Fatal("could not stage upgrade", err)
	}
	c = *next
	if err = replaceBundle(app, c); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	if err = exec.Command(filepath.Join(app, "Contents/MacOS/ABChrome"), "--self-test").Run(); err != nil {
		t.Fatal(err)
	}
}
