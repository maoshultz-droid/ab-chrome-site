//go:build gtk && cgo

package main

/*
#cgo pkg-config: gtk+-3.0 ayatana-appindicator3-0.1
#include "ui.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"github.com/maoshultz-droid/ab-chrome/internal/appupdate"
	"github.com/maoshultz-droid/ab-chrome/internal/browser"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
)

var testStep int
var finishUpdate func() error
var disposable bool

var (
	ru                     bool
	root, login            string
	settings               config.Settings
	loaded, quitting, busy bool
	state                  string
	counts                 *desktop.Counts
	canUpdate              bool
	cancel                 context.CancelFunc
	commands               chan desktop.Command
	callbacks              = make(chan func(), 16)
	lists                  = []string{"easylist", "easyprivacy", "ruadlist", "cookie", "annoyance"}
)

func tr(en, russian string) string {
	if ru {
		return russian
	}
	return en
}
func bit(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
func free(s *C.char)   { C.free(unsafe.Pointer(s)) }
func message(s string) { v := C.CString(s); defer free(v); C.message(v) }
func lines(i C.int) []string {
	raw := C.text_get(i)
	defer C.text_free(raw)
	out := []string{}
	for _, s := range strings.Split(C.GoString(raw), "\n") {
		if v := strings.TrimSpace(s); v != "" {
			out = append(out, v)
		}
	}
	return out
}
func checked(i C.int) bool { return C.check_get(i) != 0 }
func load() {
	s, err := config.Load(root, false)
	if err != nil {
		message(tr("Cannot read config.json", "Не удалось прочитать config.json"))
		return
	}
	loaded = true
	settings = s
	_, err = os.Stat(login)
	for i, b := range []bool{s.Enabled, s.Network, s.Cosmetic, s.Statistics, s.LogFile, err == nil} {
		C.check_set(C.int(i), bit(b))
	}
	for i, name := range lists {
		C.check_set(C.int(6+i), bit(slices.Contains(s.Subscriptions, name)))
	}
	C.check_set(11, bit(s.Updates))
	C.check_set(12, bit(!s.DisableAppUpdates))
	C.interval_set(C.int(s.IntervalHours))
	for i, values := range [][]string{s.Allowlist, s.CustomRules} {
		v := C.CString(strings.Join(values, "\n"))
		C.text_set(C.int(i), v)
		free(v)
	}
}
func save() error {
	if !loaded {
		return fmt.Errorf("config.json")
	}
	s := settings
	s.Enabled, s.Network, s.Cosmetic = checked(0), checked(1), checked(2)
	s.DisableAppUpdates = !checked(12)
	s.Statistics, s.LogFile, s.Updates = checked(3), checked(4), checked(11)
	s.IntervalHours = int(C.interval_get())
	s.Allowlist, s.CustomRules = lines(0), lines(1)
	s.Subscriptions = []string{}
	for i, name := range lists {
		if checked(C.int(i + 6)) {
			s.Subscriptions = append(s.Subscriptions, name)
		}
	}
	for _, name := range settings.Subscriptions {
		if !slices.Contains(lists, name) {
			s.Subscriptions = append(s.Subscriptions, name)
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = config.Save(root, data); err != nil {
		return err
	}
	settings = s
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err = setLogin(login, exe, checked(5)); err != nil {
		return fmt.Errorf("%s: %w", tr("Settings saved, login failed", "Настройки сохранены, ошибка автозапуска"), err)
	}
	return nil
}

func render() {
	label := map[string]string{
		"":         tr("Chrome stopped", "Chrome остановлен"),
		"starting": tr("Starting…", "Запуск…"),
		"stopping": tr("Stopping…", "Завершение…"),
		"active":   tr("Protected", "Защита активна"),
		"paused":   tr("Paused", "Пауза"),
		"off":      tr("Protection off", "Защита выключена"),
	}[state]
	if counts != nil && !counts.Disabled {
		label += fmt.Sprintf(tr(" · Blocked %d · Allowed %d", " · Заблокировано %d · Разрешено %d"), counts.Blocked, counts.Allowed)
	}
	if busy {
		label += tr(" · Updating…", " · Обновление…")
	}
	v := C.CString(label)
	defer free(v)
	running := bit(cancel != nil)
	if state == "stopping" {
		running = 2
	}
	latency := counts.LatencyText(ru)
	menu, details := C.CString(latency.Menu), C.CString(latency.Details)
	defer free(menu)
	defer free(details)
	C.status_line(v, menu, details, running, bit(state == "active")+2*bit(state == "paused"), bit(canUpdate && !busy))
}

// Only the GTK main thread mutates UI state.
func post(fn func()) { callbacks <- fn; C.wake_ui() }
func receive(e desktop.Event) {
	if state == "stopping" {
		return
	}
	switch e.State {
	case desktop.Updated, desktop.Failed:
		busy = false
		if e.State == desktop.Updated {
			message(tr("Lists checked", "Списки проверены"))
		} else {
			message(tr("Update failed", "Ошибка обновления"))
		}
	default:
		state, counts, canUpdate = string(e.State), e.Counts, e.CanUpdate
	}
	render()
	// Drive the real window and menu signals in a disposable Xvfb session.
	switch {
	case testStep == 1 && e.State == desktop.Active:
		testStep = 2
		C.test_click(C.PAUSE)
	case testStep == 2 && e.State == desktop.Paused:
		testStep = 3
		C.test_click(C.PAUSE)
	case testStep == 3 && e.State == desktop.Active:
		testStep = 4
		C.test_click(C.START)
	}
}

func start() {
	cfg, err := config.Load(root, false)
	if err != nil {
		message(err.Error())
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	cancel = stop
	commands = make(chan desktop.Command, 4)
	control := &desktop.Controller{Commands: commands, Emit: func(e desktop.Event) { post(func() { receive(e) }) }}
	state = "starting"
	message("")
	render()
	go func() {
		err := browser.Managed(ctx, cfg, control)
		post(func() {
			if err != nil && ctx.Err() == nil {
				message(tr("Chrome failed to start. Check the browser, profile and network.", "Ошибка запуска. Проверьте браузер, профиль и сеть."))
				fmt.Fprintln(os.Stderr, err)
			}
			stop()
			cancel, commands, counts = nil, nil, nil
			busy, canUpdate, state = false, false, ""
			render()
			if testStep != 0 {
				if testStep != 4 || err != nil {
					panic(fmt.Sprintf("session test failed at %d: %v", testStep, err))
				}
				C.finish()
			} else if quitting {
				C.finish()
			}
		})
	}()
}

//export action
func action(id C.int) {
	switch id {
	case C.INIT:
		load()
		if !disposable && finishUpdate == nil {
			finishUpdate = appupdate.Start(root, false, func(tag string) {
				post(func() { message(tr("Update on quit: ", "При выходе установится ") + tag) })
			})
		}
		render()
	case C.DRAIN:
		(<-callbacks)()
	case C.SAVE:
		if err := save(); err != nil {
			message(err.Error())
		} else {
			message(tr("Saved for the next Chrome session", "Сохранено для следующего запуска Chrome"))
		}
	case C.START, C.QUIT:
		if id == C.QUIT {
			quitting = true
		}
		if cancel == nil {
			if quitting {
				C.finish()
			} else {
				start()
			}
			return
		}
		state = "stopping"
		counts = nil
		busy = false
		canUpdate = false
		cancel()
		render()
	case C.PAUSE, C.UPDATE:
		cmd := desktop.Pause
		if id == C.UPDATE {
			cmd = desktop.Update
		} else if state == "paused" {
			cmd = desktop.Resume
		}
		select {
		case commands <- cmd:
			if cmd == desktop.Update {
				busy = true
				render()
			}
		default:
			message(tr("Try again", "Повторите попытку"))
		}
	case C.SMOKE:
		for i := 6; i < 11; i++ {
			C.check_set(C.int(i), 0)
		}
		rule := C.CString("||ads.example.org^")
		C.text_set(1, rule)
		free(rule)
		C.interval_set(37)
		example := C.CString("example.org")
		C.text_set(0, example)
		free(example)
		C.check_set(5, 1)
		if err := save(); err != nil {
			panic(err)
		}
		if _, err := os.Stat(login); err != nil {
			panic(err)
		}
		cfg, err := config.Load(root, false)
		if err != nil || cfg.IntervalHours != 37 || !slices.Equal(cfg.Allowlist, []string{"example.org"}) {
			panic("settings round trip failed")
		}
		C.check_set(5, 0)
		if err := save(); err != nil {
			panic(err)
		}
		if _, err := os.Stat(login); !os.IsNotExist(err) {
			panic("login entry still present")
		}
		testStep = 1
		C.test_click(C.START)
	}
}

func main() {
	runtime.LockOSThread()
	bg := flag.Bool("background", false, "start hidden at login")
	smoke := flag.Bool("ui-test", false, "exercise widgets with disposable settings")
	flag.Parse()
	disposable = *smoke
	if *smoke {
		tmp, err := os.MkdirTemp("", "abchrome-ui-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(tmp)
		for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
			if err := os.Setenv(key, filepath.Join(tmp, key)); err != nil {
				panic(err)
			}
		}
	}
	dirs, err := config.Locations()
	if err != nil {
		panic(err)
	}
	root = dirs.Root
	login = filepath.Join(filepath.Dir(root), "autostart", "abchrome.desktop")
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			ru = strings.HasPrefix(v, "ru")
			break
		}
	}
	if C.run_ui(bit(ru), bit(*bg), bit(*smoke)) != 0 {
		os.Exit(1)
	}
	if quitting && finishUpdate != nil && finishUpdate() != nil {
		fmt.Fprintln(os.Stderr, "AB Chrome update failed")
	}
}
