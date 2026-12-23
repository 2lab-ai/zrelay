package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type trayIconData struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}

type tray struct {
	shown  bool
	icon   uintptr
	tone   tone
	tip    string
	called string // the reason of the last notification
	hinted bool
}

func (w *window) trayCall(action uintptr, flags uint32, title, text string, level uint32) bool {
	data := trayIconData{hwnd: w.hwnd, id: 1, flags: flags, callback: wmTray, icon: w.tray.icon, infoFlags: level}
	data.size = uint32(unsafe.Sizeof(data))
	put := func(to []uint16, text string) {
		from, _ := windows.UTF16FromString(text)
		copy(to[:len(to)-1], from) // The last unit stays the end.
	}
	put(data.tip[:], w.tray.tip)
	put(data.title[:], title)
	put(data.info[:], text)
	if action == 4 { // NIM_SETVERSION
		data.version = 4
	}
	ok, _, _ := notify.Call(action, uintptr(unsafe.Pointer(&data)))
	return ok != 0
}

func (w *window) trayUpdate() {
	if w.testing {
		return
	}
	const message, icon, tip, showTip, info = 0x1, 0x2, 0x4, 0x80, 0x10
	t, v := &w.tray, w.view
	if t.icon == 0 || t.tone != v.tone || t.tip != v.tip || !t.shown {
		old := t.icon
		size := int(user("GetSystemMetricsForDpi", 49, user("GetDpiForSystem")))
		t.icon, t.tone, t.tip = trayIcon(size, v.tone).icon(), v.tone, v.tip
		if t.shown {
			t.shown = w.trayCall(1, message|icon|tip|showTip, "", "", 0)
		}
		if !t.shown {
			t.shown = w.trayCall(0, message|icon|tip|showTip, "", "", 0)
			w.trayCall(4, 0, "", "", 0)
		}
		user("DestroyIcon", old)
	}
	hidden := !visible(w.hwnd)
	if !t.shown {
		if hidden {
			w.reveal() // Nothing else leads back to the window.
		}
		return
	}
	// Say it once when a person has to act and cannot see the window. A new
	// attempt of the engine does not repeat it, a new connection does.
	if v.call != "" && v.call != t.called {
		if hidden {
			level := uint32(1) // information
			if v.tone == broken {
				level = 2 // warning
			}
			w.trayCall(1, info, v.title, v.note, level)
		} else if user("GetForegroundWindow") != w.hwnd {
			user("FlashWindow", w.hwnd, 1) // Its button on the taskbar asks for attention.
		}
		t.called = v.call
	}
	if v.tone == good {
		t.called = ""
	}
}

func (w *window) trayHint() {
	if w.tray.hinted || w.testing {
		return
	}
	w.tray.hinted = true
	w.trayCall(1, 0x10, w.l.text("zRelay keeps running", "zRelay는 계속 실행 중입니다"),
		w.l.text("Click this icon to open the window. Right-click it to quit.", "이 아이콘을 누르면 창이 열립니다. 종료하려면 오른쪽 클릭하세요."), 1)
}

func (w *window) trayRemove() {
	if w.tray.shown {
		w.trayCall(2, 0, "", "", 0)
		w.tray.shown = false
	}
	user("DestroyIcon", w.tray.icon)
	w.tray.icon = 0
}

func (w *window) trayEvent(at, event uintptr) {
	switch event & 0xffff {
	case 0x400, 0x401, 0x405: // selected, selected by keyboard, notification
		w.reveal()
	case 0x7b: // WM_CONTEXTMENU
		w.trayMenu(uintptr(int16(at)), uintptr(int16(at>>16)))
	}
}

func (w *window) trayMenu(x, y uintptr) {
	menu := user("CreatePopupMenu")
	add := func(flags uintptr, a action, text string) {
		user("AppendMenuW", menu, flags, uintptr(a), uintptr(unsafe.Pointer(wide(text))))
	}
	const disabled, separator = 0x3, 0x800
	add(disabled, actNone, w.view.title)
	add(separator, actNone, "")
	for _, b := range w.view.buttons {
		// Pair needs the code in the window, and Quit follows below.
		if b.action != actPair && b.action != actQuit {
			add(0, b.action, b.label)
		}
	}
	add(0, actOpen, w.l.text("&Open zRelay", "zRelay 열기(&O)"))
	user("SetMenuDefaultItem", menu, uintptr(actOpen), 0)
	add(separator, actNone, "")
	add(0, actQuit, w.l.text("&Quit zRelay", "zRelay 종료(&Q)"))
	// The menu closes on a click elsewhere only for a foreground window.
	user("SetForegroundWindow", w.hwnd)
	chosen := user("TrackPopupMenuEx", menu, 0x1a2, x, y, w.hwnd, 0) // returns the command, opens upwards
	user("PostMessageW", w.hwnd, 0, 0, 0)
	user("DestroyMenu", menu)
	a := action(chosen)
	w.do(a)
	if a == actOther || a == actForget || a == actRetry && w.s.entered {
		w.reveal() // The code goes into the window.
	}
}
