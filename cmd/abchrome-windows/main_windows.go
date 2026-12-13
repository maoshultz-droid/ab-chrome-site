package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/lxn/win"
	"github.com/maoshultz-droid/ab-chrome/internal/appupdate"
	"github.com/maoshultz-droid/ab-chrome/internal/browser"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
	"golang.org/x/sys/windows"
)

const (
	startID = 101 + iota
	pauseID
	updateID
	showID
	saveID
	quitID
	latencyID
	detailsID
)
const (
	trayMessage     = win.WM_APP + 1
	dispatchMessage = win.WM_APP + 2
	showMessage     = win.WM_APP + 3
)

type app struct {
	showingLatency            bool
	preferences               []win.HWND
	window                    win.HWND
	tray                      win.NOTIFYICONDATA
	registered                bool
	taskbar                   uint32
	ru                        bool
	root, loginKey            string
	settings                  config.Settings
	loaded                    bool
	controls                  map[int]win.HWND
	font                      win.HFONT
	callbacks                 chan func()
	commands                  chan desktop.Command
	stop                      context.CancelFunc
	state                     desktop.State
	counts                    *desktop.Counts
	canUpdate, busy, quitting bool
}

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func (a *app) tr(en, ru string) string {
	if a.ru {
		return ru
	}
	return en
}
func (a *app) show() {
	win.ShowWindow(a.window, win.SW_RESTORE)
	// The first ShowWindow may honor a launcher's hidden STARTUPINFO.
	if !win.IsWindowVisible(a.window) {
		win.ShowWindow(a.window, win.SW_SHOW)
	}
	win.SetForegroundWindow(a.window)
}
func (a *app) addTray() {
	a.registered = win.Shell_NotifyIcon(win.NIM_ADD, &a.tray)
	if !a.registered {
		a.show()
	}
}
func (a *app) menu() win.HMENU {
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return 0
	}
	for _, id := range []int{statusID, latencyID, startID, pauseID, updateID, showID, quitID} {
		label := a.tr("Settings…", "Настройки…")
		flags := uintptr(0)
		if id != showID {
			label = a.text(id)
			if id == latencyID && a.showingLatency {
				label = a.counts.LatencyText(a.ru).Menu
			}
			if id == statusID || !win.IsWindowEnabled(a.controls[id]) {
				flags = win.MF_GRAYED
			}
		}
		appendMenu.Call(uintptr(menu), flags, uintptr(id), uintptr(unsafe.Pointer(wide(label))))
	}
	return menu
}

func (a *app) popup() {
	menu := a.menu()
	if menu == 0 {
		a.show()
		return
	}
	defer win.DestroyMenu(menu)
	var pt win.POINT
	win.GetCursorPos(&pt)
	win.SetForegroundWindow(a.window)
	id := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON, pt.X, pt.Y, 0, a.window, nil)
	win.PostMessage(a.window, win.WM_NULL, 0, 0)
	if id != 0 {
		a.command(int(id))
	}
}

func (a *app) proc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case win.WM_COMMAND:
		if w>>16 == 0 {
			a.command(int(w & 0xffff))
		}
	case showMessage:
		a.show()
	case trayMessage:
		switch l {
		case win.WM_LBUTTONUP:
			a.show()
		case win.WM_RBUTTONUP:
			a.popup()
		}
	case dispatchMessage:
		select {
		case cb := <-a.callbacks:
			cb()
		default:
		}
	case win.WM_CLOSE:
		if a.registered {
			win.ShowWindow(h, win.SW_HIDE)
		} else {
			a.command(quitID)
		}
	case win.WM_DESTROY:
		if a.registered {
			win.Shell_NotifyIcon(win.NIM_DELETE, &a.tray)
		}
		win.PostQuitMessage(0)
	default:
		if msg == a.taskbar && msg != 0 && a.tray.HWnd != 0 {
			a.addTray()
			return 0
		}
		return win.DefWindowProc(h, msg, w, l)
	}
	return 0
}

func (a *app) init(class string, bg bool) error {
	a.controls = make(map[int]win.HWND)
	a.callbacks = make(chan func(), 16)
	a.taskbar = win.RegisterWindowMessage(wide("TaskbarCreated"))
	// rsrc assigns ID 1 to the manifest and ID 2 to the icon group.
	icon := win.LoadIcon(win.GetModuleHandle(nil), win.MAKEINTRESOURCE(2))
	if icon == 0 {
		icon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_SHIELD))
	}
	wc := win.WNDCLASSEX{
		LpfnWndProc:   windows.NewCallback(a.proc),
		HInstance:     win.GetModuleHandle(nil),
		HIcon:         icon,
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		HbrBackground: win.COLOR_BTNFACE + 1,
		LpszClassName: wide(class),
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if win.RegisterClassEx(&wc) == 0 {
		return fmt.Errorf("RegisterClassEx: %w", windows.GetLastError())
	}
	const style = win.WS_CAPTION | win.WS_SYSMENU | win.WS_MINIMIZEBOX
	rect := win.RECT{Right: 620, Bottom: 526}
	win.AdjustWindowRect(&rect, style, false)
	a.window = win.CreateWindowEx(0, wc.LpszClassName, wide("AB Chrome"), style, win.CW_USEDEFAULT, win.CW_USEDEFAULT, rect.Right-rect.Left, rect.Bottom-rect.Top, 0, 0, wc.HInstance, nil)
	if a.window == 0 {
		return fmt.Errorf("CreateWindowEx: %w", windows.GetLastError())
	}
	a.build()
	a.load()
	a.tray = win.NOTIFYICONDATA{
		HWnd: a.window, UID: 1,
		UFlags:           win.NIF_ICON | win.NIF_MESSAGE | win.NIF_TIP,
		UCallbackMessage: trayMessage,
		HIcon:            wc.HIcon,
	}
	a.tray.CbSize = uint32(unsafe.Sizeof(a.tray))
	a.render()
	a.addTray()
	if !bg {
		a.show()
	}
	return nil
}

func (a *app) loop() error {
	defer win.DeleteObject(win.HGDIOBJ(a.font))
	var msg win.MSG
	for {
		switch win.GetMessage(&msg, 0, 0, 0) {
		case -1:
			return windows.GetLastError()
		case 0:
			return nil
		}
		if !win.IsDialogMessage(a.window, &msg) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
	}
}

func main() {
	runtime.LockOSThread()
	bg := flag.Bool("background", false, "start in the notification area")
	flag.Parse()
	class := "ABChrome.Settings"
	if platform.Portable() {
		class += ".Portable"
	}
	if h := win.FindWindow(wide(class), nil); h != 0 {
		if !*bg {
			win.PostMessage(h, showMessage, 0, 0)
		}
		return
	}
	dirs, err := config.Locations()
	if err == nil {
		a := &app{ru: win.GetThreadUILanguage()&0x3ff == 0x19, root: dirs.Root, loginKey: runKey}
		if err = a.init(class, *bg); err == nil {
			finish := appupdate.Start(a.root, platform.Portable(), func(tag string) {
				a.post(func() {
					a.notice(a.tr("Update on quit: ", "При выходе установится ") + tag)
					a.set(quitID, a.tr("Update & quit", "Обновить и выйти"))
				})
			})
			err = a.loop()
			if err == nil && a.quitting && finish() != nil {
				win.MessageBox(0, wide(a.tr("Update failed. Will retry on next launch.", "Ошибка обновления. Повторим при следующем запуске.")), wide("AB Chrome"), win.MB_ICONERROR)
			}
		}
	}
	if err != nil {
		win.MessageBox(0, wide(err.Error()), wide("AB Chrome"), win.MB_ICONERROR)
		os.Exit(1)
	}
}

// Dispatch callbacks on the same thread that owns the window.
func (a *app) post(fn func()) {
	a.callbacks <- fn
	win.PostMessage(a.window, dispatchMessage, 0, 0)
}
func (a *app) launch() {
	cfg, err := config.Load(a.root, false)
	if err != nil {
		a.notice(err.Error())
		a.show()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stop = cancel
	a.commands = make(chan desktop.Command, 4)
	ctl := &desktop.Controller{Commands: a.commands, Emit: func(e desktop.Event) { a.post(func() { a.receive(e) }) }}
	a.state = "starting"
	a.notice("")
	a.render()
	go func() {
		err := browser.Managed(ctx, cfg, ctl)
		a.post(func() {
			failed := err != nil && ctx.Err() == nil
			cancel()
			a.stop, a.commands, a.counts = nil, nil, nil
			a.state, a.busy, a.canUpdate = "", false, false
			if a.quitting {
				win.DestroyWindow(a.window)
				return
			}
			a.render()
			if failed {
				a.notice(a.tr("Chrome failed. Check installation, profile and network.", "Ошибка запуска. Проверьте Chrome, профиль и сеть."))
				a.show()
			}
		})
	}()
}
func (a *app) command(id int) {
	switch id {
	case latencyID:
		a.showingLatency = !a.showingLatency
		for _, h := range a.preferences {
			if a.showingLatency {
				win.ShowWindow(h, win.SW_HIDE)
			} else {
				win.ShowWindow(h, win.SW_SHOW)
			}
		}
		if a.showingLatency {
			win.ShowWindow(a.controls[detailsID], win.SW_SHOW)
		} else {
			win.ShowWindow(a.controls[detailsID], win.SW_HIDE)
		}
		a.render()
		a.show()
	case showID:
		a.show()
	case saveID:
		a.save()
	case startID, quitID:
		if id == quitID {
			a.quitting = true
		}
		if a.stop == nil {
			if a.quitting {
				win.DestroyWindow(a.window)
			} else {
				a.launch()
			}
			return
		}
		a.state = "stopping"
		a.counts = nil
		a.canUpdate = false
		a.busy = false
		a.stop()
		a.render()
	case pauseID, updateID:
		if !win.IsWindowEnabled(a.controls[id]) {
			return
		}
		cmd := desktop.Pause
		if id == updateID {
			cmd = desktop.Update
		} else if a.state == desktop.Paused {
			cmd = desktop.Resume
		}
		select {
		case a.commands <- cmd:
			if cmd == desktop.Update {
				a.busy = true
				a.render()
			}
		default:
			a.notice(a.tr("Try again", "Повторите попытку"))
		}
	}
}
func (a *app) receive(e desktop.Event) {
	if a.state == "stopping" {
		return
	}
	switch e.State {
	case desktop.Updated:
		a.busy = false
		a.notice(a.tr("Lists checked", "Списки проверены"))
	case desktop.Failed:
		a.busy = false
		a.notice(a.tr("Update failed", "Ошибка обновления"))
	default:
		a.state, a.counts, a.canUpdate = e.State, e.Counts, e.CanUpdate
	}
	a.render()
}
func (a *app) render() {
	tr := a.tr
	status := map[desktop.State]string{
		"":             tr("Chrome stopped", "Chrome остановлен"),
		"starting":     tr("Starting…", "Запуск…"),
		"stopping":     tr("Stopping…", "Завершение…"),
		desktop.Active: tr("Protected", "Защита активна"),
		desktop.Paused: tr("Paused", "Пауза"),
		desktop.Off:    tr("Protection off", "Защита выключена"),
	}[a.state]
	if a.counts != nil && !a.counts.Disabled {
		status += fmt.Sprintf(tr("   ·   Blocked %d   ·   Allowed %d", "   ·   Заблокировано %d   ·   Разрешено %d"), a.counts.Blocked, a.counts.Allowed)
	}
	a.set(statusID, status)
	metrics := a.counts.LatencyText(a.ru)
	a.set(detailsID, metrics.Details)
	if a.showingLatency {
		a.set(latencyID, tr("Back to settings", "К настройкам"))
	} else {
		a.set(latencyID, metrics.Menu+"…")
	}

	tip, _ := windows.UTF16FromString("AB Chrome · " + status)
	copy(a.tray.SzTip[:], tip)
	if a.registered {
		win.Shell_NotifyIcon(win.NIM_MODIFY, &a.tray)
	}
	start, pause, update := tr("Start Chrome", "Запустить Chrome"), tr("Pause", "Пауза"), tr("Update lists", "Обновить списки")
	if a.stop != nil {
		start = tr("Stop Chrome", "Остановить Chrome")
	}
	if a.state == desktop.Paused {
		pause = tr("Resume", "Продолжить")
	}
	if a.busy {
		update = tr("Updating…", "Обновление…")
	}
	a.set(startID, start)
	a.set(pauseID, pause)
	a.set(updateID, update)
	win.EnableWindow(a.controls[startID], a.state != "stopping")
	win.EnableWindow(a.controls[pauseID], a.state == desktop.Active || a.state == desktop.Paused)
	win.EnableWindow(a.controls[updateID], a.canUpdate && !a.busy)
}
