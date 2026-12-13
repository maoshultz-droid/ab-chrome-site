package appupdate

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestVersions(t *testing.T) {
	rs := []release{{Tag: "v0.9.99"}, {Tag: "v0.10.0"}, {Tag: "v0.11.0", Draft: true}, {Tag: "v0.12.0/../x"}, {Tag: "v1.0.0"}, {Tag: "v0.12.0-rc1"}}
	if latest(rs, "v0.9.5").Tag != "v0.10.0" || latest(rs, "v0.10.0").Tag != "" {
		t.Fatal("invalid update selection")
	}
	for _, url := range []string{"http://release-assets.githubusercontent.com/path", "https://github.com.evil.example/path", "https://attacker.example/file"} {
		req, _ := http.NewRequest("GET", url, nil)
		if client.CheckRedirect(req, nil) == nil {
			t.Fatal(url)
		}
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mock(t *testing.T, data map[string]string) {
	old := client
	t.Cleanup(func() { client = old })
	client = &http.Client{Transport: fakeTransport(func(req *http.Request) (*http.Response, error) {
		s, ok := data[req.URL.String()]
		if !ok {
			return nil, fmt.Errorf("unexpected request %s", req.URL)
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(s)), Body: io.NopCloser(strings.NewReader(s))}, nil
	})}
}

func TestDownload(t *testing.T) {
	const name = "AB-Chrome-v0.10.0-Windows-x64-Portable.zip"
	const base = "https://github.com/" + repo + "/releases/download/v0.10.0/"
	for _, tc := range []string{"valid", "modified", "wrong manifest", "duplicate", "oversize", "missing digest"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			body := "fixture"
			manifest := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(body)), name)
			if tc == "duplicate" {
				manifest += manifest
			}
			if tc == "wrong manifest" {
				manifest = strings.Repeat("a", 64) + "  " + name + "\n"
			}
			assetOf := func(key, value string) asset {
				return asset{key, fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(value))), int64(len(value))}
			}
			a := assetOf(name, body)
			if tc == "oversize" {
				a.Size = maxPackage + 1
			}
			if tc == "missing digest" {
				a.Digest = ""
			}
			if tc == "modified" {
				body = "changed"
			}
			rs, _ := json.Marshal([]release{{Tag: "v0.10.0", Assets: []asset{a, assetOf("SHA256SUMS", manifest)}}})
			mock(t, map[string]string{index: string(rs), base + name: body, base + "SHA256SUMS": manifest})
			c, err := download(t.Context(), dir, "v0.9.5", "windows", true)
			if tc != "valid" {
				files, _ := os.ReadDir(dir)
				if err == nil || len(files) != 0 {
					t.Fatal("accepted damaged package", err, files)
				}
				return
			}
			if err != nil || c.verify() != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(c.Path, []byte("altered"), 0600); err != nil || c.verify() == nil {
				t.Fatal("replacement after download")
			}
		})
	}
}

func TestPreferencesAndThrottle(t *testing.T) {
	root := t.TempDir()
	if !enabled(root) {
		t.Fatal("default off")
	}
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"disable_app_updates":true}`), 0600); err != nil || enabled(root) {
		t.Fatal("opt out")
	}
	data := map[string]string{index: "[]"}
	mock(t, data)
	for i := 0; i < 2; i++ {
		if c, err := check(t.Context(), root, false); err != nil || c != nil {
			t.Fatal(err)
		}
		delete(data, index)
	}
}

// Opt in explicitly. Only download into a disposable directory, never install on the host.
func TestPublicDownload(t *testing.T) {
	if os.Getenv("AB_TEST_DOWNLOAD") != "1" {
		t.Skip("requires GitHub")
	}
	for _, p := range []struct {
		system   string
		portable bool
	}{{"darwin", false}, {"windows", true}, {"windows", false}, {"linux", false}} {
		if runtime.GOOS != "linux" && p.system != runtime.GOOS {
			continue
		}
		c, err := download(t.Context(), t.TempDir(), "v0.9.4", p.system, p.portable)
		if err != nil || c == nil || c.verify() != nil {
			t.Fatal(p, err)
		}
		t.Log(filepath.Base(c.Path))
	}
}

func TestApplyOnlyOnQuit(t *testing.T) {
	const tag = "v0.9999.1"
	const base = "https://github.com/" + repo + "/releases/download/" + tag + "/"
	name := filename(tag, runtime.GOOS, false)
	body := "update"
	manifest := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(body)), name)
	metadata := func(name, b string) asset {
		return asset{name, fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(b))), int64(len(b))}
	}
	rs, _ := json.Marshal([]release{{Tag: tag, Assets: []asset{metadata(name, body), metadata("SHA256SUMS", manifest)}}})
	mock(t, map[string]string{index: string(rs), base + name: body, base + "SHA256SUMS": manifest})
	for _, action := range []string{"normal", "disable", "tamper"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			ready := make(chan string, 1)
			calls := 0
			finish := start(root, false, func(v string) { ready <- v }, func(c candidate, _ bool) error { calls++; return nil })
			select {
			case v := <-ready:
				if v != tag || calls != 0 {
					t.Fatal(v, calls)
				}
			case <-time.After(5 * time.Second):
				finish()
				t.Fatal("download timed out")
			}
			if action == "disable" {
				if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"disable_app_updates":true}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if action == "tamper" {
				if err := os.WriteFile(filepath.Join(root, "updates", name), []byte("tamper"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := finish()
			if (err != nil) != (action == "tamper") || (calls == 1) != (action == "normal") {
				t.Fatal(err, calls)
			}
		})
	}
}
