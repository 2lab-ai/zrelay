package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"runtime"
	"time"
)

// Keep HTTPS certificate verification in the browser. Only this temporary
// profile uses the phone's HTTP proxy and avoids HTTP/3 over UDP.
func streamArgs(profile, host, address string) []string {
	return append(browserArgs(profile, host, address), "--disable-quic", "--new-window", "https://chzzk.naver.com/")
}

// Owned by watch. A nil exit channel disables the select case until the
// user explicitly opens the window, even when a tunnel reconnects.
type streamWindow struct {
	browserWindow
	ready func() bool
	prove func(context.Context, phone, *net.IPNet, bool) proofResult
	open  func(phone) (browserWindow, error)
}

func newStreamWindow(m *monitor) streamWindow {
	return streamWindow{
		ready: func() bool { return runtime.GOOS == "darwin" && m.tunnelReady.Load() },
		prove: requestProof,
		open:  func(p phone) (browserWindow, error) { return launchBrowser(browserPaths(), p.host, p.port, streamArgs) },
	}
}

func (w *streamWindow) toggle(ctx context.Context, m *monitor, active connection, pin string) {
	if w.close != nil {
		w.stop(m.ui)
		return
	}
	p := active.phone
	valid := func(links linkTable) bool {
		return ctx.Err() == nil && w.ready() && !active.expired(time.Now(), false) &&
			m.matches(p) && links.contains(p)
	}
	if m.ui == nil || m.login != nil || active.close == nil || !p.full || pin == "" || pin != p.pin {
		m.ui.emit("streaming", "error")
		return
	}
	links := m.links()
	if !valid(links) || w.prove(ctx, p, links[p.link], true) != approvalProof || !valid(m.links()) {
		m.ui.emit("streaming", "error")
		return
	}
	window, err := w.open(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		m.ui.emit("streaming", "error")
		return
	}
	w.browserWindow = window
	if !valid(m.links()) {
		w.stop(m.ui)
		return
	}
	m.ui.emit("streaming", "ready")
}

func (w *streamWindow) stop(ui uiEvents) {
	if w.close == nil {
		return
	}
	err := w.close()
	w.browserWindow = browserWindow{}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		ui.emit("streaming", "error")
		return
	}
	ui.emit("streaming", "closed")
}
