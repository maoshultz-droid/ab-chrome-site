//go:build integration

package browser

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
	"golang.org/x/sys/windows"
)

// Keep a separate synchronization handle so PID reuse cannot mask a leak.
func TestWindowsProcessLifetime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "AB Chrome", "profile")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	var process windows.Handle
	err := run(ctx, path, true, func(c context.Context, version string) error {
		t.Log(version)
		pid := chromedp.FromContext(c).Browser.Process().Pid
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			return err
		}
		process = h
		t.Cleanup(func() { windows.CloseHandle(h) })
		if lock, err := platform.LockProfile(path); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			if lock != nil {
				lock.Close()
			}
			return fmt.Errorf("profile was not locked during session: %v", err)
		}
		cancel()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := windows.WaitForSingleObject(process, 0); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Fatalf("Chrome process still running: %d, %v", result, err)
	}
	lock, err := platform.LockProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
}
