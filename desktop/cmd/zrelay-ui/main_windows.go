// zRelay for Windows. All HWND and tray operations run on the message thread.
package main

import (
	"io"
	"os"
	"reflect"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	className   = "zRelayConnectWindow"
	windowStyle = 0x02ca0000 // caption, system menu, minimize, clip children

	wmTray   = 0x8001
	wmEngine = 0x8002
	wmReveal = 0x8003 // from a second start of the app

	idLabel  = 50 // and one for each further label
	idEntry  = 90
	idButton = 100 // and one for each further slot
	timerID  = 1
)

var (
	ui         window
	registered bool
)

type window struct {
	l        locale
	s        session
	now      func() time.Time
	hwnd     uintptr
	instance uintptr
	testing  bool // no tray, no system look, no activation

	look   look
	dpi    int
	scale  float64
	pen    *pen
	brush  [inkCount]uintptr
	icons  [2]uintptr
	view   view
	scene  scene
	canvas canvas

	labels  [labelCount]uintptr
	entry   uintptr
	buttons [3]uintptr
	placed  map[uintptr]label // what each control shows
	oldProc uintptr           // of the buttons
	hot     uintptr           // the button under the pointer
	focus   uintptr           // kept while another window is active
	sizing  bool

	leaving time.Time // the session of Windows ends, and waits until then

	tray           tray
	taskbarCreated uintptr
	events         chan status
	stdin          io.WriteCloser
}

func (w *window) control(class string, style, id uintptr) uintptr {
	return user("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide(class))), 0, 0x40000000|style, 0, 0, 0, 0, w.hwnd, id, w.instance, 0)
}

func (w *window) create() bool {
	w.events = make(chan status, 32)
	if w.now == nil {
		w.now = time.Now
	}
	w.s.phase = phaseIdle
	w.instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	w.taskbarCreated = user("RegisterWindowMessageW", uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	if !registered {
		class := windowClass{proc: windows.NewCallback(windowProc), instance: w.instance, cursor: user("LoadCursorW", 0, 32512), name: wide(className)}
		if registered = user("RegisterClassW", uintptr(unsafe.Pointer(&class))) != 0; !registered {
			return false
		}
	}
	w.hwnd = user("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide(className))), uintptr(unsafe.Pointer(wide("zRelay"))),
		windowStyle, 0, 0, sceneWidth, sceneHeight, 0, 0, w.instance, 0)
	if w.hwnd == 0 {
		return false
	}
	// The controls come in reading order. The label right before the entry
	// gives it its name for a screen reader.
	w.placed = map[uintptr]label{}
	const plainText, ownerDrawn, tab = 0x80, 0xd, 0x10000
	hook := windows.NewCallback(buttonProc)
	for i := range w.labels {
		style := uintptr(plainText)
		switch {
		case i == labelEntry:
			style = 0
		case i >= labelReply:
			style = ownerDrawn
		}
		w.labels[i] = w.control("STATIC", style, uintptr(idLabel+i))
		if i == labelEntry {
			w.entry = w.control("EDIT", tab|0x80|0x8, idEntry) // scroll, upper case
			user("SendMessageW", w.entry, 0xc5, 32, 0)         // EM_SETLIMITTEXT
		}
	}
	for i := range w.buttons {
		w.buttons[i] = w.control("BUTTON", tab|0xb, uintptr(idButton+i)) // owner-drawn
		w.oldProc = user("SetWindowLongPtrW", w.buttons[i], ^uintptr(3), hook)
	}
	for _, h := range append(append(w.labels[:], w.buttons[:]...), w.entry) {
		if h == 0 {
			return false
		}
	}
	dpi := int(user("GetDpiForWindow", w.hwnd))
	w.restyle(systemLook(dpi), dpi)
	area := w.workArea()
	user("SetWindowPos", w.hwnd, 0, uintptr(area.x+(area.w-w.scene.w)/2), uintptr(area.y+(area.h-w.scene.h)/3), 0, 0, 0x15)
	return true
}

func (w *window) workArea() rect {
	info := monitorInfo{}
	info.size = uint32(unsafe.Sizeof(info))
	if user("GetMonitorInfoW", user("MonitorFromWindow", w.hwnd, 2), uintptr(unsafe.Pointer(&info))) == 0 {
		return rect{0, 0, 1024, 720}
	}
	return rect{int(info.work[0]), int(info.work[1]), int(info.work[2] - info.work[0]), int(info.work[3] - info.work[1])}
}

// frame returns the size of the window around a client area.
func (w *window) frame(width, height int) (int, int) {
	r := [4]int32{0, 0, int32(width), int32(height)}
	user("AdjustWindowRectExForDpi", uintptr(unsafe.Pointer(&r)), windowStyle, 0, 0, uintptr(w.dpi))
	return int(r[2] - r[0]), int(r[3] - r[1])
}

// restyle applies the colors, fonts and scale of the system.
func (w *window) restyle(l look, dpi int) {
	w.look, w.dpi = l, dpi
	w.scale = float64(dpi) / 96 * l.text
	if !w.testing {
		// Very large text on a small screen must not push the buttons off it.
		area := w.workArea()
		width, height := w.frame(0, 0)
		w.scale = min(w.scale, float64(area.w-width)/sceneWidth, float64(area.h-height)/(sceneHeight+20))
	}
	old := w.pen
	w.pen = newPen(l, w.scale)
	for i := range w.brush {
		gdi("DeleteObject", w.brush[i])
		w.brush[i] = 0
	}
	for i, metric := range [2]uintptr{49, 11} { // small and large icon
		size := int(user("GetSystemMetricsForDpi", metric, uintptr(dpi)))
		previous := w.icons[i]
		w.icons[i] = appIcon(size).icon()
		user("SendMessageW", w.hwnd, 0x80, uintptr(i), w.icons[i]) // WM_SETICON
		user("DestroyIcon", previous)
	}
	dark := int32(0)
	if l.dark {
		dark = 1
	}
	dwm.NewProc("DwmSetWindowAttribute").Call(w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	w.view, w.scene = view{}, scene{}
	for h := range w.placed {
		w.placed[h] = label{font: -1}
	}
	w.refresh()
	if old != nil {
		old.close() // A hidden control gets a new font before it shows.
	}
}

// refresh shows the session as it is now. It touches only what changed.
func (w *window) refresh() {
	v := w.s.view(w.l, w.now())
	s := arrange(w.l, v, w.pen, w.scale)
	old, before := w.view, w.scene
	if reflect.DeepEqual(v, old) && reflect.DeepEqual(s, before) {
		return
	}
	focused := user("GetFocus")
	w.view, w.scene = v, s
	// The response time changes all the time. The drawing around it does not.
	// It comes first, because some controls show a part of it at once.
	if s.w != before.w || s.h != before.h || s.footer != before.footer || s.field != before.field || !reflect.DeepEqual(s.shapes, before.shapes) {
		w.repaint()
	}
	w.resize()
	for i, h := range w.labels {
		w.place(h, s.labels[i])
	}
	w.place(w.entry, label{rect: s.entry, font: fontEntry})
	if !w.s.keepsCode() && getText(w.entry) != "" {
		setText(w.entry, "")
	}
	var used [3]bool
	for i, b := range v.buttons {
		used[b.slot()] = true
		w.place(w.buttons[b.slot()], label{rect: s.buttons[i], font: fontText, text: b.label})
	}
	for i, h := range w.buttons {
		if !used[i] {
			w.place(h, label{})
		}
	}
	if v.entry != "" && old.entry == "" || focused != 0 && focused != w.hwnd && !w.has(focused) {
		w.focusMain()
	}
	if v.title != old.title {
		user("NotifyWinEvent", 0x8019, w.labels[labelTitle], ^uintptr(3), 0) // a live region changed, client area
	}
	w.trayUpdate()
}

// has is true for a control that the current state shows, also while the whole
// window is hidden.
func (w *window) has(h uintptr) bool { return w.placed[h].w > 0 }

// focusMain gives the keyboard to the entry or the main action. It never
// moves to Cancel, where the next key would stop everything.
func (w *window) focusMain() {
	w.focus = w.hwnd
	if w.view.entry != "" {
		w.focus = w.entry
	} else if w.has(w.buttons[0]) {
		w.focus = w.buttons[0]
	}
	user("SetFocus", w.focus)
}

// place changes a control if it has to look different. One without a size is
// hidden, and nothing can read there what is no longer on screen. The entry
// keeps what a person typed.
func (w *window) place(h uintptr, l label) {
	old := w.placed[h]
	if l == old {
		return
	}
	w.placed[h] = l
	if l.w == 0 {
		if h == w.hot {
			w.hot = 0 // The pointer does not leave a hidden button.
		}
		show(h, false)
		if h != w.entry {
			setText(h, "")
		}
		return
	}
	if h != w.entry && l.text != old.text {
		setText(h, l.text)
	}
	if l.font != old.font || old.w == 0 {
		user("SendMessageW", h, 0x30, w.pen.fonts[l.font], 0) // WM_SETFONT
	}
	if l.rect != old.rect {
		user("SetWindowPos", h, 0, uintptr(l.x), uintptr(l.y), uintptr(l.w), uintptr(l.h), 0x54) // keep order, no activation, show
	}
	user("InvalidateRect", h, 0, 1)
}

func (w *window) slotOf(h uintptr) int {
	for i, b := range w.buttons {
		if h == b && h != 0 {
			return i
		}
	}
	return -1
}

func (w *window) resize() {
	if w.sizing || w.scene.w == 0 || user("IsIconic", w.hwnd) != 0 {
		return
	}
	w.sizing = true
	defer func() { w.sizing = false }()
	place := func() (r [4]int32) {
		user("GetWindowRect", w.hwnd, uintptr(unsafe.Pointer(&r)))
		return r
	}
	before := place()
	width, height := w.frame(w.scene.w, w.scene.h)
	// The second pass corrects a frame that differs from the calculated one.
	for range 2 {
		var client [4]int32
		user("GetClientRect", w.hwnd, uintptr(unsafe.Pointer(&client)))
		if int(client[2]) == w.scene.w && int(client[3]) == w.scene.h {
			break
		}
		user("SetWindowPos", w.hwnd, 0, 0, 0, uintptr(width), uintptr(height), 0x16)
		user("GetClientRect", w.hwnd, uintptr(unsafe.Pointer(&client)))
		width += w.scene.w - int(client[2])
		height += w.scene.h - int(client[3])
	}
	at := place()
	if top := raised(int(at[1]), int(before[3]-before[1]), int(at[3]-at[1]), w.workArea()); top != int(at[1]) {
		user("SetWindowPos", w.hwnd, 0, uintptr(at[0]), uintptr(top), 0, 0, 0x15)
	}
}

func (w *window) repaint() {
	w.canvas = w.scene.paint(w.look.palette, user("GetFocus") == w.entry, w.scale)
	user("InvalidateRect", w.hwnd, 0, 0)
	for _, h := range w.labels[labelReply:] {
		user("InvalidateRect", h, 0, 0) // They show a part of the drawing.
	}
}

func (w *window) paper(i ink) uintptr {
	if w.brush[i] == 0 {
		w.brush[i] = gdi("CreateSolidBrush", uintptr(swap(w.look.palette[i])))
	}
	return w.brush[i]
}

// color prepares a control's own drawing and returns the brush behind it.
func (w *window) color(dc, control uintptr) uintptr {
	text, paper := inkText, paperField
	for i, h := range w.labels {
		if h == control {
			text, paper = w.scene.labels[i].ink, paperPage
		}
	}
	gdi("SetTextColor", dc, uintptr(swap(w.look.palette[text])))
	gdi("SetBkColor", dc, uintptr(swap(w.look.palette[paper])))
	return w.paper(paper)
}

// drawLabel puts what a person sees of a label on the drawing behind it. The
// control itself has the words for a screen reader.
func (w *window) drawLabel(d drawItem, l label) {
	w.canvas.cut(l.rect).show(d.dc, 0, 0)
	w.write(d, l.seen, l.font, w.look.palette[l.ink], uintptr(l.align|0x828)) // one line at the bottom, no access key
}

func (w *window) write(d drawItem, text string, f font, color uint32, format uintptr) {
	gdi("SetBkMode", d.dc, 1)
	gdi("SetTextColor", d.dc, uintptr(swap(color)))
	old := gdi("SelectObject", d.dc, w.pen.fonts[f])
	user("DrawTextW", d.dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&d.area)), format)
	gdi("SelectObject", d.dc, old)
}

func (w *window) drawButton(d drawItem) {
	const pressed, focused, noKeys, noFocus = 0x1, 0x10, 0x100, 0x200
	c := newCanvas(int(d.area[2]-d.area[0]), int(d.area[3]-d.area[1]))
	text := c.button(w.look.palette, buttonLook{
		primary: d.id == idButton,
		hot:     d.hwnd == w.hot,
		pressed: d.state&pressed != 0,
		focused: d.state&focused != 0 && d.state&noFocus == 0,
	}, w.scale)
	c.show(d.dc, int(d.area[0]), int(d.area[1]))
	format := uintptr(0x25) // one line, centered both ways
	if d.state&noKeys != 0 {
		format |= 0x100000 // Hide the underline until Alt is pressed.
	}
	w.write(d, getText(d.hwnd), fontText, text, format)
}

// buttonProc only adds the state under the pointer to a standard button.
func buttonProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x200: // WM_MOUSEMOVE
		if ui.hot != hwnd {
			ui.hot = hwnd
			track := trackMouse{flags: 2, hwnd: hwnd}
			track.size = uint32(unsafe.Sizeof(track))
			user("TrackMouseEvent", uintptr(unsafe.Pointer(&track)))
			user("InvalidateRect", hwnd, 0, 0)
		}
	case 0x2a3: // WM_MOUSELEAVE
		ui.hot = 0
		user("InvalidateRect", hwnd, 0, 0)
	}
	return user("CallWindowProcW", ui.oldProc, hwnd, msg, wp, lp)
}

func (w *window) report(s status) {
	w.events <- s
	user("PostMessageW", w.hwnd, wmEngine, 0, 0)
}

func (w *window) receive(s status) {
	switch s.state {
	case phaseMissing, phaseFailed, phaseExited:
		w.stdin = nil
		user("KillTimer", w.hwnd, timerID)
		if w.s.end(s.state, w.now()) {
			user("DestroyWindow", w.hwnd)
			return
		}
	default:
		w.s.event(s, w.now())
	}
	w.refresh()
	if s.state == phaseInvalid || s.state == phasePairing {
		w.selectCode()
	}
}

func (w *window) selectCode() {
	user("SetFocus", w.entry)
	user("SendMessageW", w.entry, 0xb1, 0, ^uintptr(0)) // EM_SETSEL
}

// start runs one engine at a time. Another one would only find the first.
func (w *window) start(clear bool) {
	if w.stdin != nil {
		return
	}
	w.leaving = time.Time{}
	in, err := connect(string(w.l), clear, w.report)
	w.s.begin(w.now())
	if err != nil {
		w.s.end(phaseMissing, w.now())
	} else {
		w.stdin = in
		user("SetTimer", w.hwnd, timerID, 1000, 0)
	}
	w.refresh()
}

func (w *window) send(line string) {
	// A failed write means that the engine is gone. Its exit is reported.
	io.WriteString(w.stdin, line+"\n")
}

func (w *window) stop() {
	if w.stdin == nil || w.s.ending() {
		return
	}
	w.send("q")
	w.stdin.Close()
	w.s.stop(w.now())
	w.refresh()
}

func (w *window) quit() {
	if w.stdin == nil || w.s.overdue(w.now()) {
		user("DestroyWindow", w.hwnd) // An engine that still runs restores the settings by itself.
		return
	}
	w.s.quitting = true
	w.stop()
	w.refresh()
}

// endPatience is how long the end of a session waits for the engine, which
// gives a tunnel up after the same time. If it takes more than a few seconds,
// Windows shows the reason and lets the person decide. Tests wait less.
var endPatience = 20 * time.Second

// leave ends the connection before the session of Windows ends. The engine and
// its helper belong to that session too, so Windows has to wait here until they
// have restored the network settings.
func (w *window) leave() {
	if w.stdin == nil {
		return
	}
	if w.leaving.IsZero() {
		w.leaving = time.Now().Add(endPatience)
	}
	w.stop()
	if !visible(w.hwnd) {
		user("ShowWindow", w.hwnd, 8) // without activation. Windows waits longer for an app that shows a window.
	}
	reason := w.l.text("Restoring your network settings.", "네트워크 설정을 되돌리고 있습니다.")
	user("ShutdownBlockReasonCreate", w.hwnd, uintptr(unsafe.Pointer(wide(reason))))
	user("RedrawWindow", w.hwnd, 0, 0, 0x181) // now, with all controls
	// Only the engine gets through, and what Windows sends. A stopped shutdown
	// takes the limit away.
	for w.stdin != nil && time.Now().Before(w.leaving) {
		var m message
		if user("PeekMessageW", uintptr(unsafe.Pointer(&m)), w.hwnd, wmEngine, wmEngine, 1) != 0 {
			user("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
			continue
		}
		user("MsgWaitForMultipleObjects", 0, 0, 0, 50, 0x48) // posted and sent messages
	}
	user("ShutdownBlockReasonDestroy", w.hwnd)
}

// do runs an action that the window or the tray offers right now.
func (w *window) do(a action) {
	switch a {
	case actOpen:
		w.reveal()
		return
	case actQuit:
		w.quit()
		return
	}
	if !w.view.offers(a) {
		return
	}
	switch a {
	case actForget:
		w.start(true)
		return
	case actConnect, actRetry:
		if w.stdin == nil {
			w.start(false)
			return
		}
		w.send("r")
		w.s.retry(w.now())
	case actOther:
		w.send("pair")
		w.s.retry(w.now())
	case actPair:
		code := pairingCode(getText(w.entry))
		if code != "" {
			w.send(code)
		}
		w.s.code(code, w.now())
	case actStop:
		w.stop()
	}
	w.refresh()
	if w.s.phase == phaseInvalid {
		w.selectCode()
	}
}

func (w *window) reveal() {
	show(w.hwnd, true)
	if user("IsIconic", w.hwnd) != 0 {
		user("ShowWindow", w.hwnd, 9) // SW_RESTORE
	}
	user("SetForegroundWindow", w.hwnd)
}

// hide leaves the connection to the tray. Windows can end a program without a
// visible window sooner.
func (w *window) hide(closing bool) bool {
	if !w.tray.shown || !w.leaving.IsZero() {
		return false
	}
	show(w.hwnd, false)
	w.trayHint(closing)
	return true
}

// defaultID answers what Enter does: the button that has the focus, otherwise
// the main action. Cancel is never the answer by itself.
func (w *window) defaultID() uintptr {
	const exists = 0x534b0000
	if i := w.slotOf(user("GetFocus")); i >= 0 {
		return exists | uintptr(idButton+i)
	}
	for _, b := range w.view.buttons {
		if b.primary {
			return exists | idButton
		}
	}
	return 0
}

func windowProc(hwnd, msg, wp, lp uintptr) uintptr {
	w := &ui
	if w.hwnd != hwnd {
		return user("DefWindowProcW", hwnd, msg, wp, lp)
	}
	switch msg {
	case 0x111: // WM_COMMAND
		id, code := int(wp&0xffff), wp>>16&0xffff
		if id == idEntry && (code == 0x100 || code == 0x200) { // focus came or went
			w.repaint()
		}
		if slot := id - idButton; code == 0 && slot >= 0 && slot < len(w.buttons) {
			for _, b := range w.view.buttons {
				if b.slot() == slot {
					w.do(b.action)
					break
				}
			}
		}
		return 0
	case 0x400: // DM_GETDEFID
		return w.defaultID()
	case 0x0f: // WM_PAINT
		var p paintInfo
		w.canvas.show(user("BeginPaint", hwnd, uintptr(unsafe.Pointer(&p))), 0, 0)
		user("EndPaint", hwnd, uintptr(unsafe.Pointer(&p)))
		return 0
	case 0x318: // WM_PRINTCLIENT
		w.canvas.show(wp, 0, 0)
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x133, 0x138: // WM_CTLCOLOREDIT, WM_CTLCOLORSTATIC
		return w.color(wp, lp)
	case 0x135: // WM_CTLCOLORBTN
		return w.paper(paperBar)
	case 0x2b: // WM_DRAWITEM
		d := **(**drawItem)(unsafe.Pointer(&lp))
		if d.id < idEntry {
			w.drawLabel(d, w.scene.labels[d.id-idLabel])
		} else {
			w.drawButton(d)
		}
		return 1
	case 0x113: // WM_TIMER
		w.refresh()
		return 0
	case 0x24: // WM_GETMINMAXINFO
		// The layout decides the size, also for one larger than the screen.
		limits := *(**[10]int32)(unsafe.Pointer(&lp))
		limits[8], limits[9] = 32767, 32767
		return 0
	case 0x05: // WM_SIZE
		if wp == 0 {
			w.resize()
		}
		return 0
	case 0x06: // WM_ACTIVATE
		if wp&0xffff == 0 {
			w.focus = user("GetFocus")
		} else if w.focus != 0 {
			if w.focus == hwnd || w.has(w.focus) {
				user("SetFocus", w.focus)
			} else {
				w.focusMain() // It is gone since then.
			}
			return 0
		}
	case 0x2e0: // WM_DPICHANGED
		dpi, at := int(wp&0xffff), **(**[4]int32)(unsafe.Pointer(&lp))
		user("SetWindowPos", hwnd, 0, uintptr(at[0]), uintptr(at[1]), 0, 0, 0x15)
		l := w.look
		if !w.testing {
			l = systemLook(dpi)
		}
		w.restyle(l, dpi)
		return 0
	case 0x1a, 0x31a, 0x15: // WM_SETTINGCHANGE, WM_THEMECHANGED, WM_SYSCOLORCHANGE
		if l := systemLook(w.dpi); !w.testing && l != w.look {
			w.restyle(l, w.dpi)
		}
	case 0x7e: // WM_DISPLAYCHANGE. Large text fits a larger or smaller screen.
		if !w.testing {
			w.restyle(w.look, w.dpi)
		}
	case 0x10: // WM_CLOSE
		// Without an engine, or with one that does not end, there is no
		// connection to keep.
		if w.stdin == nil || w.s.overdue(w.now()) || !w.hide(true) {
			w.quit()
		}
		return 0
	case 0x11: // WM_QUERYENDSESSION. Later the engine may be gone already.
		w.leave()
		return 1
	case 0x16: // WM_ENDSESSION
		if wp != 0 {
			w.leave()
			user("DestroyWindow", hwnd)
		} else if !w.leaving.IsZero() {
			w.leaving = time.Time{}
			w.reveal() // The connection has ended. Show where it can start again.
		}
		return 0
	case 0x02: // WM_DESTROY
		w.trayRemove()
		user("PostQuitMessage", 0)
		return 0
	case 0x112: // WM_SYSCOMMAND
		if wp&0xfff0 == 0xf020 && w.hide(false) { // SC_MINIMIZE
			return 0
		}
	case wmTray:
		w.trayEvent(wp, lp)
		return 0
	case wmReveal:
		w.reveal()
		return 0
	case wmEngine:
		for {
			select {
			case s := <-w.events:
				w.receive(s)
				continue
			default:
			}
			return 0
		}
	default:
		if msg == w.taskbarCreated && msg != 0 {
			w.tray.shown = false
			w.trayUpdate()
			return 0
		}
	}
	return user("DefWindowProcW", hwnd, msg, wp, lp)
}

func (w *window) loop() {
	show(w.hwnd, true)
	w.focusMain()
	var m message
	for int32(user("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if user("IsDialogMessageW", w.hwnd, uintptr(unsafe.Pointer(&m))) == 0 {
			user("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			user("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
}

// Exercise actual native controls on a hidden window without starting a tunnel.
func (w *window) selfTest() bool {
	now := w.now()
	w.s.begin(now)
	w.s.event(status{phasePairing, ""}, now)
	w.refresh()
	setText(w.entry, "0123-4567-89ab")
	if pairingCode(getText(w.entry)) != "0123456789AB" || w.icons[0] == 0 || w.icons[1] == 0 {
		return false
	}
	w.s.event(status{phaseTunnel, "192.168.49.1"}, now)
	w.refresh()
	title := getText(w.labels[labelTitle])
	return title == w.l.text("Connected", "연결됨") && getText(w.entry) == "" &&
		getText(w.labels[labelHops+hopPhone]) == w.l.text("Phone, works", "휴대폰, 정상") &&
		strings.Contains(getText(w.buttons[1]), "&D")
}

// prepare selects per-monitor scaling before the first window exists. Windows
// also has to ask this program first when a session ends, before the engine and
// the helper, which keep the usual level of 0x280.
func prepare() {
	kernel.NewProc("SetProcessShutdownParameters").Call(0x300, 0)
	if v2 := user32.NewProc("SetProcessDpiAwarenessContext"); v2.Find() == nil {
		if ok, _, _ := v2.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	user("SetProcessDPIAware")
}

// startPatience is how long a second start waits for the window of the first.
// Tests wait less.
var startPatience = 10 * time.Second

// alone is false if the app already runs for this person. Its window opens
// then, also if it is still starting. If it has none, this start still goes
// away: a second engine could only say that one is running already.
func alone() bool {
	for end := time.Now().Add(startPatience); ; time.Sleep(50 * time.Millisecond) {
		// Windows gives the name back when the first program ends.
		name, err := windows.CreateMutex(nil, false, wide(`Local\`+className))
		if err != windows.ERROR_ALREADY_EXISTS {
			return true
		}
		windows.CloseHandle(name)
		if revealOther() || time.Now().After(end) {
			return false
		}
	}
}

func revealOther() bool {
	other := user("FindWindowW", uintptr(unsafe.Pointer(wide(className))), 0)
	if other == 0 {
		return false
	}
	var process uint32
	user("GetWindowThreadProcessId", other, uintptr(unsafe.Pointer(&process)))
	user("AllowSetForegroundWindow", uintptr(process))
	return user("PostMessageW", other, wmReveal, 0, 0) != 0
}

func main() {
	runtime.LockOSThread()
	prepare()
	ui.testing = len(os.Args) == 2 && os.Args[1] == "--self-test"
	ui.l = "en"
	if id, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call(); id&0x3ff == 0x12 {
		ui.l = "ko"
	}
	if !ui.testing && !alone() {
		return
	}
	if !ui.create() {
		if !ui.testing {
			text := ui.l.text("Could not open the zRelay window.", "zRelay 창을 열 수 없습니다.")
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
