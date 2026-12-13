package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const (
	statusID = 200 + iota
	noticeID
	intervalID
	domainsID
	rulesID
	checkID
)

var (
	user32     = windows.NewLazySystemDLL("user32.dll")
	appendMenu = user32.NewProc("AppendMenuW")
	setText    = user32.NewProc("SetWindowTextW")
	getText    = user32.NewProc("GetWindowTextW")
	length     = user32.NewProc("GetWindowTextLengthW")
	lists      = []string{"easylist", "easyprivacy", "ruadlist", "cookie", "annoyance"}
)

func (a *app) set(id int, s string) {
	setText.Call(uintptr(a.controls[id]), uintptr(unsafe.Pointer(wide(s))))
}
func (a *app) text(id int) string {
	h := uintptr(a.controls[id])
	n, _, _ := length.Call(h)
	buf := make([]uint16, n+1)
	getText.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}
func (a *app) notice(s string) { a.set(noticeID, s) }

func (a *app) build() {
	tr := a.tr
	lf := win.LOGFONT{LfHeight: -15, LfWeight: 400}
	copy(lf.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
	a.font = win.CreateFontIndirect(&lf)
	buildingPreferences := false
	control := func(id int, kind, label string, style uint32, x, y, w, h int32) {
		child := win.CreateWindowEx(0, wide(kind), wide(label), win.WS_CHILD|win.WS_VISIBLE|style, x, y, w, h, a.window, win.HMENU(id), win.GetModuleHandle(nil), nil)
		if child == 0 {
			panic(windows.GetLastError())
		}
		win.SendMessage(child, win.WM_SETFONT, uintptr(a.font), 1)
		if buildingPreferences {
			a.preferences = append(a.preferences, child)
		}
		if id != 0 {
			a.controls[id] = child
		}
	}
	label := func(text string, x, y int32) { control(0, "STATIC", text, win.SS_NOPREFIX, x, y, 285, 22) }
	button := func(id int, text string, x, y, w int32) { control(id, "BUTTON", text, win.WS_TABSTOP, x, y, w, 32) }
	control(statusID, "STATIC", "", win.SS_CENTER, 16, 14, 588, 24)
	button(startID, "", 16, 44, 208)
	button(pauseID, "", 234, 44, 158)
	button(updateID, "", 402, 44, 202)
	buildingPreferences = true
	control(0, "BUTTON", tr("Protection", "Защита"), win.BS_GROUPBOX, 16, 89, 288, 205)
	control(0, "BUTTON", tr("Filter lists", "Списки фильтров"), win.BS_GROUPBOX, 316, 89, 288, 205)
	labels := []string{tr("Enable protection", "Включить защиту"), tr("Network filtering", "Сетевая фильтрация"), tr("Element hiding", "Скрывать элементы"), tr("Session statistics", "Статистика сеанса"), tr("Log without URLs", "Журнал без адресов страниц"), tr("Start AB Chrome at sign-in", "Запускать AB Chrome при входе"), "EasyList", "EasyPrivacy", "RU AdList", "EasyList Cookie", "Fanboy’s Annoyance", tr("Update lists automatically", "Автообновление списков")}
	for i, text := range labels {
		x, y := int32(30+300*(i/6)), int32(112+25*(i%6))
		control(checkID+i, "BUTTON", text, win.BS_AUTOCHECKBOX|win.WS_TABSTOP, x, y, 263, 23)
	}
	control(checkID+12, "BUTTON", tr("Update AB Chrome on quit", "Обновлять AB Chrome при выходе"), win.BS_AUTOCHECKBOX|win.WS_TABSTOP, 30, 262, 270, 23)
	label(tr("Update interval (h)", "Интервал (ч)"), 330, 265)
	control(intervalID, "EDIT", "", win.ES_NUMBER|win.WS_TABSTOP|win.WS_BORDER, 515, 263, 70, 23)
	label(tr("Exceptions · one domain per line", "Исключения · по домену на строку"), 16, 309)
	label(tr("Custom rules · one per line", "Свои правила · по одному на строку"), 316, 309)
	for i, id := range []int{domainsID, rulesID} {
		control(id, "EDIT", "", win.WS_TABSTOP|win.WS_BORDER|win.WS_VSCROLL|win.ES_MULTILINE|win.ES_AUTOVSCROLL|win.ES_WANTRETURN, 16+int32(i)*300, 334, 288, 105)
		win.SendMessage(a.controls[id], win.EM_SETLIMITTEXT, 0, 0)
	}
	buildingPreferences = false
	control(noticeID, "STATIC", "", win.SS_NOPREFIX, 16, 449, 588, 22)
	control(detailsID, "STATIC", "", win.SS_NOPREFIX, 30, 96, 558, 340)
	win.ShowWindow(a.controls[detailsID], win.SW_HIDE)
	button(latencyID, "", 150, 479, 237)
	button(quitID, tr("Quit", "Выход"), 16, 479, 124)
	button(saveID, tr("Save settings", "Сохранить настройки"), 397, 479, 207)
}
func (a *app) check(i int, on bool) {
	var v uintptr
	if on {
		v = 1
	}
	win.SendMessage(a.controls[checkID+i], win.BM_SETCHECK, v, 0)
}
func (a *app) checked(i int) bool {
	return win.SendMessage(a.controls[checkID+i], win.BM_GETCHECK, 0, 0) == 1
}
func (a *app) login() bool {
	if platform.Portable() {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, a.loginKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("AB Chrome")
	return err == nil
}
func (a *app) setLogin(enabled bool) error {
	if platform.Portable() {
		return nil
	}
	if !enabled && !a.login() {
		return nil
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, a.loginKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		return k.DeleteValue("AB Chrome")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("AB Chrome", `"`+exe+`" -background`)
}
func (a *app) load() {
	s, err := config.Load(a.root, false)
	if err != nil {
		a.notice(a.tr("Cannot read config.json", "Не удалось прочитать config.json"))
		win.EnableWindow(a.controls[saveID], false)
		return
	}
	if platform.Portable() {
		win.EnableWindow(a.controls[checkID+5], false)
		a.set(checkID+5, a.tr("Portable · no sign-in startup", "Portable · без автозапуска"))
	}
	a.loaded = true
	a.settings = s
	for i, on := range []bool{s.Enabled, s.Network, s.Cosmetic, s.Statistics, s.LogFile, a.login()} {
		a.check(i, on)
	}
	for i, key := range lists {
		a.check(6+i, slices.Contains(s.Subscriptions, key))
	}
	a.check(11, s.Updates)
	a.check(12, !s.DisableAppUpdates)
	a.set(intervalID, strconv.Itoa(s.IntervalHours))
	a.set(domainsID, strings.Join(s.Allowlist, "\r\n"))
	a.set(rulesID, strings.Join(s.CustomRules, "\r\n"))
}
func lines(s string) []string {
	out := []string{}
	for _, line := range strings.Split(s, "\n") {
		if v := strings.TrimSpace(line); v != "" {
			out = append(out, v)
		}
	}
	return out
}
func (a *app) store() error {
	if !a.loaded {
		return errors.New("config.json")
	}
	s := a.settings
	s.Enabled, s.Network, s.Cosmetic = a.checked(0), a.checked(1), a.checked(2)
	s.DisableAppUpdates = !a.checked(12)
	s.Statistics, s.LogFile, s.Updates = a.checked(3), a.checked(4), a.checked(11)
	n, err := strconv.Atoi(a.text(intervalID))
	if err != nil || n < 1 || n > 8760 {
		return errors.New(a.tr("Use 1–8760 hours", "Укажите от 1 до 8760 часов"))
	}
	s.IntervalHours = n
	s.Allowlist, s.CustomRules = lines(a.text(domainsID)), lines(a.text(rulesID))
	s.Subscriptions = []string{}
	for i, key := range lists {
		if a.checked(6 + i) {
			s.Subscriptions = append(s.Subscriptions, key)
		}
	}
	for _, key := range a.settings.Subscriptions {
		if !slices.Contains(lists, key) {
			s.Subscriptions = append(s.Subscriptions, key)
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = config.Save(a.root, data); err != nil {
		return err
	}
	a.settings = s
	if err = a.setLogin(a.checked(5)); err != nil {
		return fmt.Errorf("%s: %w", a.tr("Saved, sign-in failed", "Сохранено, ошибка автозапуска"), err)
	}
	return nil
}
func (a *app) save() {
	if err := a.store(); err != nil {
		a.notice(err.Error())
		return
	}
	a.notice(a.tr("Saved for next Chrome session", "Сохранено для следующего запуска Chrome"))
}
