package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndReset(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir, false)
	if err != nil || !s.Enabled || s.LogFile || len(s.Subscriptions) != 3 {
		t.Fatal(s, err)
	}
	path := filepath.Join(dir, "config.json")
	profile := filepath.Join(dir, "profile")
	if err = os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	data := `{"network":false,"allowlist":["Example.ORG.","пример.рф"],"custom_rules":["##.ad"]}`
	if err = os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	s, err = Load(dir, false)
	if err != nil || s.Network || !s.Cosmetic || !s.Allows("https://m.example.org:443/path") || !s.Allows("https://xn--e1afmkfd.xn--p1ai") || s.Allows("https://notexample.org") || s.Allows("https://example.org.evil.net") {
		t.Fatal(s, err)
	}
	s, err = Load(dir, true)
	if err != nil || !s.Network || len(s.CustomRules) > 0 {
		t.Fatal(s, err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "config-backup-*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	old, err := os.ReadFile(files[0])
	if err != nil || string(old) != data {
		t.Fatal("backup mismatch")
	}
	if _, err = os.Stat(profile); err != nil {
		t.Fatal(err)
	}
}

func TestInvalid(t *testing.T) {
	dir := t.TempDir()
	for _, data := range []string{`{"allowlist":["https://example.org"]}`, `{"interval_hours":0}`, `{"unknown":true}`, `{}{}`, `null`, `{"enabled":null}`} {
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir, false); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestSave(t *testing.T) {
	root := filepath.Join(t.TempDir(), "settings")
	if err := Save(root, []byte(`{"allowlist":["Example.Org."],"statistics":false}`)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "config.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = Save(root, []byte(`{"interval_hours":0}`)); err == nil {
		t.Fatal("invalid settings accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatal("invalid write changed settings", err)
	}
	s, err := Load(root, false)
	if err != nil || s.Statistics || len(s.Allowlist) != 1 || s.Allowlist[0] != "example.org" {
		t.Fatal(s, err)
	}
	if err = Save(root, []byte(`{"statistics":true}`)); err != nil {
		t.Fatal(err)
	}
	s, err = Load(root, false)
	if err != nil || !s.Statistics {
		t.Fatal(s, err)
	}
}
