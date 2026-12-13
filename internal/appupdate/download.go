// Package appupdate retrieves desktop packages from the public AB Chrome release channel.
package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

const repo = "maoshultz-droid/ab-chrome-site"
const index = "https://api.github.com/repos/" + repo + "/releases?per_page=30"
const maxPackage = 128 << 20

var tagPattern = regexp.MustCompile(`^v0\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type asset struct {
	Name, Digest string
	Size         int64
}
type release struct {
	Tag    string `json:"tag_name"`
	Draft  bool
	Assets []asset
}
type candidate struct {
	Tag, Path, Digest string
	Size              int64
}

func filename(tag, system string, portable bool) string {
	switch system {
	case "darwin":
		return "AB-Chrome-" + tag + "-macOS-arm64.zip"
	case "windows":
		if portable {
			return "AB-Chrome-" + tag + "-Windows-x64-Portable.zip"
		}
		return "AB-Chrome-" + tag + "-Windows-x64-Setup.exe"
	case "linux":
		return "abchrome_" + tag[1:] + "_amd64.deb"
	}
	return ""
}

func latest(releases []release, current string) release {
	var best release
	for _, r := range releases {
		if !r.Draft && tagPattern.MatchString(r.Tag) && semver.Compare(r.Tag, current) > 0 && semver.Compare(r.Tag, best.Tag) > 0 {
			best = r
		}
	}
	return best
}

var client = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 4 || u.Scheme != "https" || u.User != nil || u.Host != "release-assets.githubusercontent.com" {
		return errors.New("unexpected release redirect")
	}
	return nil
}}

func fetch(ctx context.Context, url string, dst io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > limit {
		return fmt.Errorf("unexpected GitHub response %d", res.StatusCode)
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, limit+1))
	if err == nil && n > limit {
		return errors.New("response too large")
	}
	return err
}

func (r release) get(ctx context.Context, name string, w io.Writer, limit int64) (asset, error) {
	var a asset
	for _, v := range r.Assets {
		if v.Name != name {
			continue
		}
		if a.Name != "" {
			return asset{}, errors.New("duplicate asset")
		}
		a = v
	}
	if a.Size < 1 || a.Size > limit || !digestPattern.MatchString(a.Digest) {
		return asset{}, errors.New("missing or invalid release asset")
	}
	h := sha256.New()
	err := fetch(ctx, "https://github.com/"+repo+"/releases/download/"+r.Tag+"/"+name, io.MultiWriter(h, w), a.Size)
	if err != nil {
		return asset{}, err
	}
	if fmt.Sprintf("sha256:%x", h.Sum(nil)) != a.Digest {
		return asset{}, errors.New("GitHub digest mismatch")
	}
	return a, nil
}

func download(ctx context.Context, dir, current, system string, portable bool) (*candidate, error) {
	var data strings.Builder
	if err := fetch(ctx, index, &data, 4<<20); err != nil {
		return nil, err
	}
	var releases []release
	if err := json.Unmarshal([]byte(data.String()), &releases); err != nil {
		return nil, err
	}
	r := latest(releases, current)
	if r.Tag == "" {
		return nil, nil
	}
	name := filename(r.Tag, system, portable)
	var sums strings.Builder
	if _, err := r.get(ctx, "SHA256SUMS", &sums, 64<<10); err != nil {
		return nil, err
	}
	var want string
	for _, line := range strings.Split(sums.String(), "\n") {
		hash, file, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "  ")
		if ok && file == name {
			if want != "" {
				return nil, errors.New("duplicate checksum")
			}
			want = "sha256:" + hash
		}
	}
	if !digestPattern.MatchString(want) {
		return nil, errors.New("missing package checksum")
	}
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	a, err := r.get(ctx, name, f, maxPackage)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if a.Digest != want {
		return nil, errors.New("manifest mismatch")
	}
	c := &candidate{r.Tag, filepath.Join(dir, name), want, a.Size}
	if err = os.Rename(f.Name(), c.Path); err != nil {
		return nil, err
	}
	return c, nil
}

// Recheck against the in-memory digest immediately before installation.
func (c candidate) verify() error {
	f, err := os.Open(c.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, c.Size+1))
	if err != nil || n != c.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != c.Digest {
		return errors.New("package changed")
	}
	return nil
}
