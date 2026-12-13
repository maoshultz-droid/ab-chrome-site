package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lxn/win"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
	"golang.org/x/sys/windows/registry"
)

func testWindow(t *testing.T, ru bool) *app {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	tmp := t.TempDir()
	t.Setenv("LocalAppData", tmp)
	dirs, err := config.Locations()
	if err != nil {
		t.Fatal(err)
	}
	class := fmt.Sprintf("ABChrome.Test.%d.%t.%d", os.Getpid(), ru, time.Now().UnixNano())
	a := &app{ru: ru, root: dirs.Root, loginKey: `Software\` + class}
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, a.loginKey) })
	if err := a.init(class, false); err != nil {
		t.Fatal(err)
	}
	t.Log("notification area available:", a.registered)
	return a
}
func TestWindow(t *testing.T) {
	for _, ru := range []bool{false, true} {
		t.Run(fmt.Sprint(ru), func(t *testing.T) {
			a := testWindow(t, ru)
			if !win.IsWindowVisible(a.window) || a.text(startID) != a.tr("Start Chrome", "Запустить Chrome") {
				t.Fatalf("window visible=%t, start=%q", win.IsWindowVisible(a.window), a.text(startID))
			}
			menu := a.menu()
			if menu == 0 || win.GetMenuItemCount(menu) != 7 || win.GetMenuItemID(menu, 2) != startID {
				t.Fatal("invalid notification menu")
			}
			win.DestroyMenu(menu)
			if a.registered {
				win.SendMessage(a.window, win.WM_CLOSE, 0, 0)
				if win.IsWindowVisible(a.window) {
					t.Fatal("window not hidden")
				}
				win.SendMessage(a.window, trayMessage, 0, win.WM_LBUTTONUP)
				if !win.IsWindowVisible(a.window) {
					t.Fatal("tray activation failed")
				}
			}
			a.set(intervalID, "0")
			if a.store() == nil {
				t.Fatal("invalid interval accepted")
			}
			a.set(intervalID, "37")
			a.set(domainsID, "example.org\r\nexample.net")
			a.set(rulesID, "||ads.example.org^")
			a.check(5, true)
			a.check(12, false)
			win.SendMessage(a.controls[saveID], win.BM_CLICK, 0, 0)
			cfg, err := config.Load(a.root, false)
			if err != nil || !cfg.DisableAppUpdates || cfg.IntervalHours != 37 || len(cfg.Allowlist) != 2 || len(cfg.CustomRules) != 1 || !a.login() {
				t.Fatal(cfg, err, a.text(noticeID))
			}
			k, err := registry.OpenKey(registry.CURRENT_USER, a.loginKey, registry.QUERY_VALUE)
			if err != nil {
				t.Fatal(err)
			}
			cmd, _, err := k.GetStringValue("AB Chrome")
			k.Close()
			exe, _ := os.Executable()
			if err != nil || cmd != `"`+exe+`" -background` {
				t.Fatal(cmd, err)
			}
			a.check(5, false)
			if err := a.store(); err != nil || a.login() {
				t.Fatal("login removal", err)
			}
			a.receive(desktop.Event{State: desktop.Active, Counts: &desktop.Counts{Blocked: 42, Allowed: 123, Latency: &desktop.Latency{Allowed: desktop.LatencySummary{Samples: 123}}}, CanUpdate: true})
			if !strings.Contains(a.text(statusID), "42") || !win.IsWindowEnabled(a.controls[updateID]) {
				t.Fatal(a.text(statusID))
			}
			a.command(latencyID)
			if !strings.Contains(a.text(detailsID), "p95") {
				t.Fatal(a.text(detailsID))
			}
			a.command(latencyID)
			a.command(quitID)
			if err := a.loop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
