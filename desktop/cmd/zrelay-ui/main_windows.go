// zRelay for Windows. All HWND and tray operations run on the message thread.
package main

import (
	"io"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	kernel = windows.NewLazySystemDLL("kernel32.dll")
	notify = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	ui     window
)

//go:uintptrescapes
func user(name string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(name).Call(args...)
	return r
}

func wide(text string) *uint16 {
	s, _ := windows.UTF16PtrFromString(text)
	return s
}

func setText(hwnd uintptr, text string) {
	user("SetWindowTextW", hwnd, uintptr(unsafe.Pointer(wide(text))))
}

func getText(hwnd uintptr) string {
	var s [256]uint16
	user("GetWindowTextW", hwnd, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)))
	return windows.UTF16ToString(s[:])
}

func show(hwnd uintptr, visible bool) {
	if visible {
		user("ShowWindow", hwnd, 5)
	} else {
		user("ShowWindow", hwnd, 0)
	}
}

func enable(hwnd uintptr, enabled bool) {
	if enabled {
		user("EnableWindow", hwnd, 1)
	} else {
		user("EnableWindow", hwnd, 0)
	}
}

const (
	wmTray    = 0x8001
	wmEngine  = 0x8002
	idPrimary = 100
	idAction  = 101
	idHide    = 102
)

type windowClass struct {
	style                         uint32
	proc                          uintptr
	classExtra, windowExtra       int32
	instance, icon, cursor, brush uintptr
	menu, name                    *uint16
}

type message struct {
	hwnd    uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

type trayIcon struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}

type window struct {
	locale
	hwnd, instance, icon, dpi                         uintptr
	title, detail, code, phone, action, hide, primary uintptr
	taskbarCreated                                    uintptr
	tray, stopping, closing, testing                  bool
	events                                            chan status
	stdin                                             io.WriteCloser
	current                                           status
}

// Draw the app's white z and two endpoints at notification icon size.
func makeIcon(instance uintptr) uintptr {
	var mask [32]uint32
	var rgba [32 * 32]uint32
	for i := range rgba {
		x, y := i%32, i/32
		rgba[i] = 0xff101010
		dot := func(cx, cy int) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= 7 }
		if x >= 7 && x <= 24 && y >= 7 && y <= 24 && (y <= 9 || y >= 22 || (x+y >= 29 && x+y <= 33)) || dot(8, 8) || dot(23, 23) {
			rgba[i] = 0xffffffff
		}
	}
	return user("CreateIcon", instance, 32, 32, 1, 32, uintptr(unsafe.Pointer(&mask)), uintptr(unsafe.Pointer(&rgba)))
}

func (w *window) trayUpdate(action uintptr, title string) {
	if w.testing {
		return
	}
	data := trayIcon{hwnd: w.hwnd, id: 1, flags: 7, callback: wmTray, icon: w.icon}
	data.size = uint32(unsafe.Sizeof(data))
	tip, _ := windows.UTF16FromString("zRelay · " + title)
	copy(data.tip[:], tip)
	ok, _, _ := notify.Call(action, uintptr(unsafe.Pointer(&data)))
	w.tray = ok != 0 && action != 2
	enable(w.hide, w.tray)
}

func (w *window) px(n uintptr) uintptr { return (n*w.dpi + 48) / 96 }

func (w *window) font(size, weight uintptr) uintptr {
	font, _, _ := gdi32.NewProc("CreateFontW").Call(-w.px(size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	return font
}

func (w *window) control(class, label string, style, id, x, y, width, height, font uintptr) uintptr {
	handle := user("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(label))),
		0x50000000|style, w.px(x), w.px(y), w.px(width), w.px(height), w.hwnd, id, w.instance, 0)
	user("SendMessageW", handle, 0x30, font, 1) // WM_SETFONT
	return handle
}

func (w *window) create() bool {
	w.events = make(chan status, 32)
	w.instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	w.icon = makeIcon(w.instance)
	w.taskbarCreated = user("RegisterWindowMessageW", uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	class := windowClass{proc: windows.NewCallback(windowProc), instance: w.instance, icon: w.icon, cursor: user("LoadCursorW", 0, 32512),
		brush: 6, name: wide("zRelayConnectWindow")}
	if user("RegisterClassW", uintptr(unsafe.Pointer(&class))) == 0 {
		return false
	}
	w.dpi = user("GetDpiForSystem")
	// Fixed client size. Windows scales the system-aware process on other monitors.
	const style = 0x00ca0000 // caption, system menu and minimize
	rect := [4]int32{0, 0, int32(w.px(416)), int32(w.px(270))}
	user("AdjustWindowRect", uintptr(unsafe.Pointer(&rect)), style, 0)
	width, height := uintptr(rect[2]-rect[0]), uintptr(rect[3]-rect[1])
	x := (user("GetSystemMetrics", 0) - width) / 2
	y := (user("GetSystemMetrics", 1) - height) / 2
	w.hwnd = user("CreateWindowExW", 0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(wide("zRelay"))),
		style, x, y, width, height, 0, 0, w.instance, 0)
	if w.hwnd == 0 {
		return false
	}
	normal, bold := w.font(15, 400), w.font(15, 600)
	const tab = 0x10000
	const plain = 0x80 // SS_NOPREFIX
	w.title = w.control("STATIC", "", plain, 0, 24, 20, 368, 40, w.font(27, 600))
	w.detail = w.control("STATIC", "", plain, 0, 24, 68, 368, 76, normal)
	w.phone = w.control("STATIC", "", plain, 0, 24, 151, 368, 32, bold)
	w.code = w.control("EDIT", "", tab|0x800000|0x80|0x20, 0, 24, 145, 241, 35, w.font(21, 400))
	user("SendMessageW", w.code, 0xc5, 32, 0) // EM_SETLIMITTEXT
	w.action = w.control("BUTTON", "", tab, idAction, 277, 145, 115, 35, bold)
	w.hide = w.control("BUTTON", w.text("Hide to tray", "트레이로 숨기기"), tab, idHide, 24, 206, 171, 40, normal)
	w.primary = w.control("BUTTON", "", tab|1, idPrimary, 207, 206, 185, 40, bold)
	if w.code == 0 || w.title == 0 || w.phone == 0 || w.detail == 0 || w.action == 0 || w.hide == 0 || w.primary == 0 {
		return false
	}
	w.render(status{})
	return true
}

func (w *window) render(s status) {
	w.current = s
	title, detail := w.describe(s)
	setText(w.title, title)
	setText(w.detail, detail)
	phone := ""
	switch s.state {
	case "approval":
		phone = s.detail
	case "connecting", "browser", "tunnel":
		phone = w.text("Phone   ", "휴대전화   ") + s.detail
	}
	pair := s.state == "pairing" || s.state == "invalid"
	show(w.phone, phone != "")
	setText(w.phone, phone)
	show(w.code, pair)
	if pair {
		setText(w.action, w.text("Pair", "등록"))
		user("SetFocus", w.code)
	} else {
		setText(w.code, "")
		setText(w.action, w.text("Retry", "다시 시도"))
	}
	show(w.action, pair || s.state == "error")
	if w.stdin == nil {
		setText(w.primary, w.text("Connect", "연결"))
	} else {
		setText(w.primary, w.text("Disconnect", "연결 해제"))
	}
	enable(w.primary, !w.stopping)
	if w.tray {
		w.trayUpdate(1, title)
	} else {
		w.trayUpdate(0, title)
	}
	if !w.tray && !w.testing && user("IsWindowVisible", w.hwnd) == 0 {
		show(w.hwnd, true)
	}
}

func (w *window) report(s status) {
	w.events <- s
	user("PostMessageW", w.hwnd, wmEngine, 0, 0)
}

func (w *window) reveal() {
	user("ShowWindow", w.hwnd, 9) // SW_RESTORE
	user("SetForegroundWindow", w.hwnd)
}

func (w *window) receive(s status) {
	if s.state == "exited" || s.state == "failed" {
		w.stdin = nil
		w.stopping = false
		if s.state == "exited" && w.closing && w.current.state != "fatal" {
			user("DestroyWindow", w.hwnd)
			return
		}
		w.closing = false
		// Preserve errors from the engine, including cleanup failures.
		if w.current.state == "fatal" {
			s = w.current
		}
		if !w.testing && (s.state == "failed" || s.state == "fatal") {
			w.reveal()
		}
	} else if w.stopping && s.state != "fatal" {
		return
	}
	w.render(s)
}

func (w *window) stop() {
	if w.stdin == nil || w.stopping {
		return
	}
	w.stopping = true
	w.render(status{state: "stopping"})
	io.WriteString(w.stdin, "q\n")
	w.stdin.Close()
}

func (w *window) command(id uintptr) {
	if w.stopping {
		return
	}
	switch id {
	case idPrimary:
		if w.stdin != nil {
			w.stop()
			return
		}
		in, err := connect(string(w.locale), w.report)
		if err != nil {
			w.render(status{state: "missing"})
			return
		}
		w.stdin = in
		w.render(status{state: "searching"})
	case idAction:
		if w.stdin == nil {
			return
		}
		var line string
		switch w.current.state {
		case "pairing", "invalid":
			line = pairingCode(getText(w.code))
			setText(w.code, "")
			if line == "" {
				w.render(status{state: "invalid"})
				return
			}
		case "error":
			line = "r"
		default:
			return
		}
		io.WriteString(w.stdin, line+"\n")
		w.render(status{state: "searching"})
		user("SetFocus", w.primary)
	case idHide:
		if w.tray {
			show(w.hwnd, false)
		}
	}
}

func windowProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x111: // WM_COMMAND
		if wp>>16 == 0 {
			ui.command(wp)
		}
		return 0
	case 0x10: // WM_CLOSE
		if ui.stdin != nil {
			ui.closing = true
			ui.stop()
		} else {
			user("DestroyWindow", hwnd)
		}
		return 0
	case 0x2: // WM_DESTROY
		if ui.tray {
			ui.trayUpdate(2, "")
		}
		user("PostQuitMessage", 0)
		return 0
	case 0x112: // WM_SYSCOMMAND
		if wp&0xfff0 == 0xf020 && ui.tray {
			ui.command(idHide)
			return 0
		}
	case 0x138: // WM_CTLCOLORSTATIC
		gdi32.NewProc("SetBkColor").Call(wp, user("GetSysColor", 5))
		gdi32.NewProc("SetTextColor").Call(wp, user("GetSysColor", 8))
		return user("GetSysColorBrush", 5)
	case wmTray:
		if lp == 0x202 || lp == 0x205 || lp == 0x401 { // left, right or keyboard activation
			ui.reveal()
		}
		return 0
	case wmEngine:
		select {
		case s := <-ui.events:
			ui.receive(s)
		default:
		}
		return 0
	default:
		if ui.taskbarCreated != 0 && msg == ui.taskbarCreated && !ui.testing {
			title, _ := ui.describe(ui.current)
			ui.trayUpdate(0, title)
			if !ui.tray {
				ui.reveal()
			}
			return 0
		}
	}
	return user("DefWindowProcW", hwnd, msg, wp, lp)
}

func (w *window) loop() {
	show(w.hwnd, true)
	user("SetFocus", w.primary)
	for {
		var m message
		if int32(user("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) <= 0 {
			return
		}
		if m.id == 0x100 && m.w == 13 { // Enter
			if m.l&(1<<30) == 0 {
				switch m.hwnd {
				case w.code, w.action:
					w.command(idAction)
				case w.hide:
					w.command(idHide)
				default:
					w.command(idPrimary)
				}
			}
			continue
		}
		if user("IsDialogMessageW", w.hwnd, uintptr(unsafe.Pointer(&m))) == 0 {
			user("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			user("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
}

// Exercise actual native controls on a hidden window without starting a tunnel.
func (w *window) selfTest() bool {
	w.render(status{state: "pairing"})
	setText(w.code, "0123-4567-89ab")
	if pairingCode(getText(w.code)) != "0123456789AB" || w.icon == 0 {
		return false
	}
	w.render(status{"tunnel", "192.168.49.1"})
	return getText(w.title) == w.text("All apps connected", "모든 앱 연결됨") && getText(w.code) == "" &&
		getText(w.phone) == w.text("Phone   ", "휴대전화   ")+"192.168.49.1"
}

func main() {
	runtime.LockOSThread()
	user("SetProcessDPIAware")
	ui.testing = len(os.Args) == 2 && os.Args[1] == "--self-test"
	ui.locale = "en"
	if id, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call(); id&0x3ff == 0x12 {
		ui.locale = "ko"
	}
	if !ui.create() {
		if !ui.testing {
			text := ui.text("Could not open the zRelay window.", "zRelay 창을 열 수 없습니다.")
			user("MessageBoxW", 0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("zRelay"))), 0x10)
		}
		os.Exit(1)
	}
	if ui.testing {
		if !ui.selfTest() {
			os.Exit(2)
		}
		user("DestroyWindow", ui.hwnd)
		return
	}
	ui.loop()
}
