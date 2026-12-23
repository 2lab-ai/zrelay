package main

import (
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// openWindow creates the real window without a tray or an engine.
func openWindow(t *testing.T, l locale) {
	t.Helper()
	runtime.LockOSThread()
	prepare()
	ui = window{testing: true, l: l}
	if !ui.create() {
		t.Fatal("the window was not created")
	}
	user("ShowWindow", ui.hwnd, 4) // without activation
	t.Cleanup(func() {
		user("DestroyWindow", ui.hwnd)
		runtime.UnlockOSThread()
	})
}

func TestNativeControls(t *testing.T) {
	openWindow(t, "ko")
	if !ui.selfTest() {
		t.Fatal("window self-test failed")
	}
	// The resource object that also gives zRelay.exe its icon.
	if user("LoadImageW", ui.instance, 1, 1, 32, 32, 0) == 0 {
		t.Fatal("the program has no icon")
	}
	in, next := run(t, child("script"), func() {})
	ui.stdin = in
	ui.s.begin(time.Now())
	read := func(state string) {
		t.Helper()
		ui.receive(next(state))
	}
	// A press arrives as the control sends it.
	press := func(slot uintptr) {
		user("SendMessageW", ui.hwnd, 0x111, idButton+slot, ui.buttons[slot])
	}
	read(phasePairing)
	if user("GetFocus") != ui.entry {
		t.Fatal("the code entry must have the focus")
	}
	if got := user("SendMessageW", ui.hwnd, 0x400, 0, 0); got != 0x534b0000|idButton {
		t.Fatalf("Enter must pair, got %#x", got)
	}
	setText(ui.entry, "q")
	press(0)
	if ui.s.phase != phaseInvalid || !strings.EqualFold(getText(ui.entry), "q") {
		t.Fatal("a command must not pass for a pairing code, and the text stays for a correction")
	}
	setText(ui.entry, "0123-4567-89ab")
	press(0)
	if user("SendMessageW", ui.hwnd, 0x400, 0, 0) != 0 {
		t.Fatal("Enter must not cancel the search")
	}
	read(phaseError)
	if getText(ui.labels[labelNote]) != "잠시 후 재시도" || getText(ui.entry) != "" {
		t.Fatal("lost the localized error")
	}
	press(0)
	read(phaseTunnel)
	if user("GetWindowLongPtrW", ui.buttons[0], ^uintptr(15))&0x10000000 != 0 {
		t.Fatal("a working connection offers Disconnect only")
	}
	press(1)
	read(phaseLost)
	if ui.s.phase != phaseStopping {
		t.Fatal("failed to wait for the child")
	}
	read(phaseExited)
	if ui.stdin != nil || ui.s.phase != phaseIdle || getText(ui.buttons[0]) != "연결(&C)" {
		t.Fatal("disconnect failed")
	}
}

// connected gives the window an engine with a tunnel. The answer says whether
// that engine still runs.
func connected(t *testing.T, mode string) (running func() bool) {
	t.Helper()
	var gone atomic.Bool
	ended := make(chan struct{})
	cmd := child(mode)
	in, err := launch(cmd, func() {}, func(s status) {
		last := s.state == phaseMissing || s.state == phaseFailed || s.state == phaseExited
		gone.Store(last)
		ui.report(s)
		if last {
			close(ended)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	ui.s.begin(ui.now())
	ui.stdin = in
	t.Cleanup(func() {
		in.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		<-ended // Its last event must not reach the next window.
	})
	until(t, func() bool { return ui.s.phase == phaseTunnel })
	return func() bool { return !gone.Load() }
}

// until handles messages until the window gets there.
func until(t *testing.T, there func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !there(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the window stays at %q", getText(ui.labels[labelTitle]))
		}
		pump()
	}
}

func send(msg, wp, lp uintptr) uintptr { return user("SendMessageW", ui.hwnd, msg, wp, lp) }

func open() bool { return user("IsWindow", ui.hwnd) != 0 }

// An engine that does not end leaves a window that says so and that closes.
func TestSlowEngine(t *testing.T) {
	for name, act := range map[string]struct{ end, close func() }{
		"disconnect, then the button": {func() { ui.do(actStop) }, func() { send(0x111, idButton, ui.buttons[0]) }},
		"quit, then X":                {func() { ui.do(actQuit) }, func() { send(0x10, 0, 0) }},
		"disconnect, then quit":       {func() { ui.do(actStop) }, func() { ui.do(actQuit) }},
	} {
		t.Run(name, func(t *testing.T) {
			openWindow(t, "en")
			ui.tray.shown = true
			late := time.Duration(0)
			ui.now = func() time.Time { return time.Now().Add(late) }
			running := connected(t, "stuck")
			act.end()
			late = quitPatience - 5*time.Second
			send(0x113, timerID, 0)
			if ui.s.phase != phaseStopping || ui.has(ui.buttons[0]) {
				t.Fatalf("too early: %q", getText(ui.labels[labelTitle]))
			}
			late = quitPatience
			send(0x113, timerID, 0)
			if !open() {
				t.Fatal("the window went away without a word")
			}
			if title := getText(ui.labels[labelTitle]); title != "Network settings not confirmed" || !visible(ui.buttons[0]) || getText(ui.buttons[0]) != "&Quit zRelay" {
				t.Fatalf("%q with %q", title, getText(ui.buttons[0]))
			}
			if act.close(); open() {
				t.Fatal("the window does not close")
			}
			if !running() {
				t.Fatal("the engine has to restore the settings")
			}
		})
	}
}

// Signing out and shutting down wait for the engine like Quit does. If
// somebody stops them, the window goes on.
func TestEndOfSession(t *testing.T) {
	const query, end, x = 0x11, 0x16, 0x10
	title := func() string { return getText(ui.labels[labelTitle]) }
	hide := func() {
		t.Helper()
		ui.tray.shown = true
		if send(x, 0, 0); visible(ui.hwnd) || !open() {
			t.Fatal("X leaves a connection to the tray")
		}
	}
	t.Run("stopped", func(t *testing.T) {
		openWindow(t, "en")
		running := connected(t, "slow")
		hide()
		if send(query, 0, 0) != 1 || running() || ui.stdin != nil {
			t.Fatal("Windows may go on before the engine has ended")
		}
		if !visible(ui.hwnd) {
			t.Fatal("Windows gives an app without a window less time")
		}
		send(end, 0, 0)
		if !open() || !visible(ui.hwnd) || title() != "Not connected" || !visible(ui.buttons[0]) {
			t.Fatalf("no window to connect with, but %q", title())
		}
		// Everything works as before.
		connected(t, "slow")
		hide()
		ui.do(actQuit)
		until(t, func() bool { return !open() })
	})
	t.Run("signed out", func(t *testing.T) {
		openWindow(t, "ko")
		running := connected(t, "slow")
		if send(query, 0, 0) != 1 || running() || !open() {
			t.Fatal("the engine has to end first")
		}
		if send(end, 1, 0); open() {
			t.Fatal("the app is still there")
		}
	})
	t.Run("without a question", func(t *testing.T) {
		openWindow(t, "en")
		running := connected(t, "slow")
		if send(end, 1, 0); running() || open() {
			t.Fatal("the engine has to end first")
		}
	})
	t.Run("during quit", func(t *testing.T) {
		openWindow(t, "en")
		running := connected(t, "slow")
		ui.do(actQuit)
		if send(query, 0, 0) != 1 || running() || open() {
			t.Fatal("the app quits anyway")
		}
	})
	t.Run("too slow", func(t *testing.T) {
		usual := endPatience
		endPatience = 200 * time.Millisecond
		defer func() { endPatience = usual }()
		openWindow(t, "en")
		ui.tray.shown = true
		running, start := connected(t, "stuck"), time.Now()
		if send(query, 0, 0) != 1 || time.Since(start) < endPatience || time.Since(start) > 10*time.Second {
			t.Fatalf("Windows waited %v", time.Since(start))
		}
		if !running() || !visible(ui.hwnd) || title() != "Disconnecting" {
			t.Fatalf("the engine needs its time, got %q", title())
		}
		send(end, 0, 0)
		if !open() || title() != "Disconnecting" {
			t.Fatalf("got %q", title())
		}
		// The next one gets its time too, and X does not hide what is ending.
		start = time.Now()
		if send(query, 0, 0); time.Since(start) < endPatience {
			t.Fatal("no time for the engine")
		}
		if send(x, 0, 0); !visible(ui.hwnd) || !ui.s.quitting {
			t.Fatal("the window hides from Windows")
		}
		if send(end, 1, 0); open() {
			t.Fatal("the app is still there")
		}
	})
	t.Run("too slow, then stopped", func(t *testing.T) {
		usual := endPatience
		endPatience = time.Millisecond
		defer func() { endPatience = usual }()
		openWindow(t, "en")
		running := connected(t, "slow")
		if send(query, 0, 0) != 1 || !running() {
			t.Fatal("the engine still has to be at work")
		}
		send(end, 0, 0)
		if title() != "Disconnecting" || visible(ui.buttons[0]) {
			t.Fatalf("a second engine must not start beside this one, got %q", title())
		}
		until(t, func() bool { return ui.stdin == nil })
		if running() || title() != "Not connected" || !visible(ui.buttons[0]) {
			t.Fatalf("no way to connect again, got %q", title())
		}
		connected(t, "slow")
	})
	t.Run("nothing to end", func(t *testing.T) {
		openWindow(t, "en")
		if send(query, 0, 0) != 1 || !open() {
			t.Fatal("no reason to wait")
		}
		if send(end, 0, 0); !open() || title() != "Not connected" {
			t.Fatalf("got %q", title())
		}
		// Windows ends programs from higher to lower levels. Others have 0x280.
		var level, flags uint32
		kernel.NewProc("GetProcessShutdownParameters").Call(uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&flags)))
		if level != 0x300 {
			t.Fatalf("the engine can end before the window, level %#x", level)
		}
	})
}

// An engine that still runs keeps its window, also when it names a problem
// that only a new one can solve.
func TestOneEngine(t *testing.T) {
	openWindow(t, "en")
	running := connected(t, "slow")
	ui.receive(status{phaseError, exampleEnds["record-damaged"]})
	first := ui.stdin
	if !ui.view.offers(actForget) {
		t.Fatal("nothing to press")
	}
	if ui.do(actForget); ui.stdin != first || !running() || ui.s.phase != phaseError {
		t.Fatal("a second engine started")
	}
}

// The window follows its text and leaves its place to the person.
func TestDraggedDown(t *testing.T) {
	openWindow(t, "en")
	place := func() (top, bottom int) {
		var r [4]int32
		user("GetWindowRect", ui.hwnd, uintptr(unsafe.Pointer(&r)))
		return int(r[1]), int(r[3])
	}
	area := ui.workArea()
	drag := func() int {
		user("SetWindowPos", ui.hwnd, 0, uintptr(area.x+50), uintptr(area.bottom()-200), 0, 0, 0x15)
		top, bottom := place()
		if bottom <= area.bottom() {
			t.Fatalf("a window down to %d is not below %d", bottom, area.bottom())
		}
		return top
	}
	ui.s.begin(noon)
	ui.s.event(status{phaseTunnel, ""}, noon)
	ui.now = func() time.Time { return noon }
	ui.refresh()
	want := drag()
	for i, ms := range []int{9, 640, 1200} {
		ui.s.event(status{"linkstats", exampleStats(1000*ms, 1, 0, 1, 512, 0, 0)}, noon)
		send(0x113, timerID, 0)
		if top, _ := place(); top != want || getText(ui.labels[labelReply]) != "Response time "+replyTime(time.Duration(ms)*time.Millisecond) {
			t.Fatalf("%d: with %q the window jumps from %d to %d", i, getText(ui.labels[labelReply]), want, top)
		}
	}
	// Larger text needs a higher window.
	ui.scene.h += 60
	ui.resize()
	if _, bottom := place(); bottom != area.bottom() {
		t.Fatalf("the window ends at %d, not at %d", bottom, area.bottom())
	}
	want = drag()
	ui.resize()
	if top, _ := place(); top != want {
		t.Fatalf("the window jumps from %d to %d", want, top)
	}
}

// X and minimizing keep the connection. The first X says so, also after
// minimizing has said it.
func TestHide(t *testing.T) {
	openWindow(t, "en")
	running := connected(t, "slow")
	ui.tray.shown = true
	for i, c := range []struct {
		msg, wp uintptr
		hinted  int
	}{{0x112, 0xf020, 2}, {0x10, 0, 3}, {0x112, 0xf020, 3}} {
		send(c.msg, c.wp, 0)
		if visible(ui.hwnd) || !open() || !running() || ui.s.phase != phaseTunnel || ui.tray.hinted != c.hinted {
			t.Fatalf("%d: visible %v, hint %d after %#x", i, visible(ui.hwnd), ui.tray.hinted, c.msg)
		}
		send(wmReveal, 0, 0)
		if !visible(ui.hwnd) {
			t.Fatal("the window does not come back")
		}
	}
}

// The keyboard stays on a control that is there, and never moves to Cancel by
// itself.
func TestFocus(t *testing.T) {
	openWindow(t, "en")
	all := examples("en")
	state := func(name string) {
		for _, e := range all {
			if e.name == name {
				put(e)
				return
			}
		}
		t.Fatal(name)
	}
	for _, from := range []string{"not-found", "pairing", "lost-phone-long"} {
		for _, h := range []uintptr{ui.entry, ui.buttons[0], ui.buttons[1], ui.buttons[2]} {
			for _, e := range all {
				state(from)
				if !ui.has(h) {
					break
				}
				user("SetFocus", h)
				put(e)
				now := user("GetFocus")
				if now != ui.hwnd && !ui.has(now) || now == ui.buttons[1] && h != ui.buttons[1] {
					t.Fatalf("%s after %s: the focus moved from %#x to %#x", e.name, from, h, now)
				}
				if got := user("SendMessageW", ui.hwnd, 0x400, 0, 0); now == ui.hwnd && got != 0 && got != 0x534b0000|idButton {
					t.Fatalf("%s: Enter does %#x", e.name, got)
				}
			}
		}
	}
	// Another window is active while the state changes.
	for _, c := range []struct {
		name string
		want uintptr
	}{{"pairing", ui.entry}, {"not-found", ui.buttons[2]}, {"denied", ui.buttons[0]}, {"lost-phone", ui.hwnd}} {
		state("not-found")
		user("SetFocus", ui.buttons[2])
		user("SendMessageW", ui.hwnd, 0x06, 0, 0) // WM_ACTIVATE
		user("SetFocus", 0)
		state(c.name)
		user("SetFocus", 0)
		user("SendMessageW", ui.hwnd, 0x06, 1, 0)
		if got := user("GetFocus"); got != c.want {
			t.Errorf("%s: the window came back with the focus on %#x, not on %#x", c.name, got, c.want)
		}
	}
}

// A code that does not match stays for a correction, selected as a whole.
func TestCodeStays(t *testing.T) {
	openWindow(t, "en")
	ui.s.begin(ui.now())
	for i, c := range []struct{ answer, kept string }{{phaseInvalid, "0123456789AB"}, {phasePairing, "0123456789AB"}, {phaseApproval, ""}} {
		ui.receive(status{phasePairing, ""})
		setText(ui.entry, "0123456789AB")
		ui.s.code(pairingCode(getText(ui.entry)), ui.now())
		ui.refresh()
		ui.receive(status{c.answer, ""})
		if got := getText(ui.entry); got != c.kept {
			t.Errorf("%d: %q after %s", i, got, c.answer)
		}
		if selected := user("SendMessageW", ui.entry, 0xb0, 0, 0); c.kept != "" && selected != 12<<16 { // EM_GETSEL
			t.Errorf("%d: selected %#x", i, selected)
		}
	}
}

// Codes and addresses leave the controls together with the state that shows
// them.
func TestHiddenControlsAreEmpty(t *testing.T) {
	openWindow(t, "en")
	all := examples("en")
	state := func(name string) example {
		for _, e := range all {
			if e.name == name {
				return e
			}
		}
		panic(name)
	}
	request, pairing := state("approval"), state("pairing")
	for _, e := range all {
		for _, before := range []example{request, pairing} {
			put(before)
			if before.name == pairing.name {
				setText(ui.entry, "0123-4567-89AB")
			} else if getText(ui.labels[labelBlock+1]) != "12CD-3456-78EF" {
				t.Fatal("the code to compare is not on screen")
			}
			put(e)
			for _, h := range append(ui.labels[:], ui.buttons[:]...) {
				if got := getText(h); !ui.has(h) && got != "" {
					t.Errorf("%s after %s: %q is hidden and still there", e.name, before.name, got)
				}
			}
			if got := getText(ui.entry); !e.session.keepsCode() && got != "" {
				t.Errorf("%s after %s: the entry still has %q", e.name, before.name, got)
			}
		}
	}
}

// A second start opens the window of the first. Without a window it goes away,
// unless the first has ended meanwhile.
func TestOneWindow(t *testing.T) {
	usual := startPatience
	defer func() { startPatience = usual }()
	first, err := windows.CreateMutex(nil, false, wide(`Local\`+className))
	if err != nil {
		t.Skip("zRelay is running")
	}
	startPatience = 200 * time.Millisecond
	if alone() {
		t.Fatal("a second app starts beside one that has no window yet")
	}
	startPatience = 20 * time.Second
	time.AfterFunc(200*time.Millisecond, func() { windows.CloseHandle(first) })
	if !alone() {
		t.Fatal("nothing runs, and nothing starts")
	}
	openWindow(t, "en")
	show(ui.hwnd, false)
	if alone() {
		t.Fatal("two windows")
	}
	pump()
	if !visible(ui.hwnd) {
		t.Fatal("the window did not open")
	}
}

// A screen reader gets the name of a control from its text, also where a
// person sees only a symbol, and the name of the entry from the label before
// it.
func TestNames(t *testing.T) {
	for _, l := range []locale{"en", "ko"} {
		openWindow(t, l)
		for _, e := range examples(l) {
			put(e)
			for i, h := range ui.labels {
				if ui.has(h) && getText(h) != ui.scene.labels[i].text {
					t.Errorf("%s %s: label %d says %q", e.name, l, i, getText(h))
				}
			}
			for _, b := range ui.view.buttons {
				if got := getText(ui.buttons[b.slot()]); got != b.label {
					t.Errorf("%s %s: a button is called %q, not %q", e.name, l, got, b.label)
				}
			}
			if ui.view.routed && getText(ui.labels[labelHops+hopPhone]) != l.text("Phone, ", "휴대폰, ")+ui.view.path[hopPhone].word {
				t.Errorf("%s %s: the phone says %q", e.name, l, getText(ui.labels[labelHops+hopPhone]))
			}
			if ui.view.entry != "" && (user("GetWindow", ui.entry, 3) != ui.labels[labelEntry] || getText(ui.labels[labelEntry]) != ui.view.entry) {
				t.Errorf("%s %s: the entry has no name", e.name, l)
			}
		}
		user("DestroyWindow", ui.hwnd)
	}
}

// States, themes and scales come and go without a trace in the limited
// resources of the system.
func TestResourcesAreFreed(t *testing.T) {
	openWindow(t, "en")
	count := func() (n [2]uintptr) { // GDI objects, then windows, icons and menus
		for i := range n {
			n[i] = user("GetGuiResources", uintptr(windows.CurrentProcess()), uintptr(i))
		}
		return n
	}
	var some []example
	for i, e := range examples("en") {
		if i%6 == 0 {
			some = append(some, e)
		}
	}
	round := func() {
		for _, name := range []string{"light", "contrast", "dark"} {
			for _, dpi := range []int{192, 96} {
				setLook(looks("en")[name], dpi)
				for _, e := range some {
					put(e)
					user("UpdateWindow", ui.hwnd)
				}
			}
		}
		for size := 16; size <= 32; size += 8 {
			user("DestroyIcon", trayIcon(size, good).icon())
		}
		pump()
	}
	round()
	before := count()
	for range 3 {
		round()
	}
	for i, n := range count() {
		if n > before[i]+4 {
			t.Errorf("resource %d grew from %d to %d", i, before[i], n)
		}
	}
}
