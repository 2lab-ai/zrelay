package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func pump() {
	var m message
	for i := 0; i < 1000 && user("PeekMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) != 0; i++ {
		if m.id != 0x12 { // WM_QUIT of an earlier window
			user("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
	}
}

// drawn asks Windows for the room that a text takes in a control of this
// width, the way a label breaks its lines.
func drawn(f font, text string, width int) (int, int) {
	r := [4]int32{2: int32(width)}
	gdi("SelectObject", ui.pen.dc, ui.pen.fonts[f])
	user("DrawTextW", ui.pen.dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0xc50) // measure, break words, expand tabs, no access keys
	return int(r[2]), int(r[3])
}

// misplaced compares every control with the layout and with the room that
// its text needs.
func misplaced() []string {
	var found []string
	check := func(h uintptr, want rect, w, height int) {
		var r [4]int32
		user("GetWindowRect", h, uintptr(unsafe.Pointer(&r)))
		user("MapWindowPoints", 0, ui.hwnd, uintptr(unsafe.Pointer(&r)), 2)
		got := rect{int(r[0]), int(r[1]), int(r[2] - r[0]), int(r[3] - r[1])}
		if got != want || !visible(h) {
			found = append(found, fmt.Sprintf("%q is at %v, not at %v", getText(h), got, want))
		}
		if w > got.w || height > got.h {
			found = append(found, fmt.Sprintf("%q needs %d × %d, not %d × %d", getText(h), w, height, got.w, got.h))
		}
	}
	for i, l := range ui.scene.labels {
		if l.text != "" {
			w, h := drawn(l.font, shown(l.seen), l.w)
			check(ui.labels[i], l.rect, w, h)
		}
	}
	for i, b := range ui.view.buttons {
		w, h := drawn(fontText, shown(b.label), ui.scene.w)
		check(ui.buttons[b.slot()], ui.scene.buttons[i], w+int(12*ui.scale), h+int(4*ui.scale))
	}
	var client [4]int32
	user("GetClientRect", ui.hwnd, uintptr(unsafe.Pointer(&client)))
	if int(client[2]) != ui.scene.w || int(client[3]) != ui.scene.h {
		found = append(found, fmt.Sprintf("the window has %d × %d, not %d × %d", client[2], client[3], ui.scene.w, ui.scene.h))
	}
	return found
}

// setLook goes through the same path as a new monitor and a new theme.
func setLook(l look, dpi int) {
	ui.look = l
	at := [4]int32{}
	user("SendMessageW", ui.hwnd, 0x2e0, uintptr(dpi|dpi<<16), uintptr(unsafe.Pointer(&at)))
}

func looks(l locale) map[string]look {
	face := "Segoe UI"
	if l == "ko" {
		face = "Malgun Gothic" // the system font of Korean Windows
	}
	return map[string]look{
		"light":    {palette: lightPalette, face: face, text: 1},
		"dark":     {palette: darkPalette, dark: true, face: face, text: 1},
		"contrast": {palette: contrastPalette(0, 0xffffff, 0, 0xffffff, 0x1aebff, 0), face: face, text: 1},
		"large":    {palette: lightPalette, face: face, text: 2},
	}
}

func put(e example) {
	ui.s = e.session
	ui.now = func() time.Time { return e.now }
	ui.refresh()
	if ui.view.entry != "" && strings.HasPrefix(e.name, "code") {
		setText(ui.entry, "0123-4567-89A")
	}
}

// Every state in the real window. Each text fits with the fonts of Windows,
// and each control sits where the layout put it. If ZRELAY_UI_RENDERS names a
// directory, the states are also saved there as pictures.
func TestRenders(t *testing.T) {
	dir := os.Getenv("ZRELAY_UI_RENDERS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	start, saved := time.Now(), 0
	for _, l := range []locale{"ko", "en"} {
		openWindow(t, l)
		for _, way := range []struct {
			look    string
			percent int
			picture bool
		}{
			{"light", 100, true}, {"dark", 100, true}, {"light", 200, true}, {"dark", 200, true},
			{"large", 100, true}, {"contrast", 100, true}, {"light", 125, false}, {"light", 150, false}, {"large", 150, false},
		} {
			setLook(looks(l)[way.look], 96*way.percent/100)
			for _, e := range examples(l) {
				if time.Since(start) > 90*time.Second {
					t.Fatalf("out of time after %d pictures", saved)
				}
				name := fmt.Sprintf("%s-%s-%s-%d", e.name, l, way.look, way.percent)
				put(e)
				for _, problem := range misplaced() {
					t.Errorf("%s: %s", name, problem)
				}
				if dir == "" || !way.picture {
					continue
				}
				user("UpdateWindow", ui.hwnd)
				pump()
				picture := capture()
				if picture == nil {
					t.Errorf("%s stayed empty", name)
				} else if err := save(filepath.Join(dir, name+".png"), picture); err != nil {
					t.Fatal(err)
				} else {
					saved++
				}
			}
		}
		user("DestroyWindow", ui.hwnd)
	}
	t.Logf("%d pictures in %v", saved, time.Since(start))
}

func save(name string, picture image.Image) error {
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, picture); err != nil {
		return err
	}
	return os.WriteFile(name, b.Bytes(), 0o644)
}

// capture asks for the whole window with its title bar first and for its
// client area last. An answer without the drawing of the window is no picture.
func capture() image.Image {
	var outer, client [4]int32
	var origin [2]int32
	user("GetWindowRect", ui.hwnd, uintptr(unsafe.Pointer(&outer)))
	user("GetClientRect", ui.hwnd, uintptr(unsafe.Pointer(&client)))
	user("ClientToScreen", ui.hwnd, uintptr(unsafe.Pointer(&origin)))
	left, top := int(origin[0]-outer[0]), int(origin[1]-outer[1])
	for _, way := range []struct {
		full bool
		draw func(dc uintptr)
	}{
		{true, func(dc uintptr) { user("PrintWindow", ui.hwnd, dc, 2) }}, // with full content
		{true, func(dc uintptr) { user("PrintWindow", ui.hwnd, dc, 0) }},
		{false, func(dc uintptr) { user("SendMessageW", ui.hwnd, 0x317, dc, 0x1c) }}, // WM_PRINT of client, background and children
	} {
		w, h, x, y := int(outer[2]-outer[0]), int(outer[3]-outer[1]), left, top
		if !way.full {
			w, h, x, y = int(client[2]), int(client[3]), 0, 0
		}
		c := grab(w, h, way.draw)
		if len(c.pixels) == 0 || !same(c, ui.canvas, x, y) {
			continue
		}
		picture := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
		for i, v := range c.pixels {
			picture.SetNRGBA(i%c.w, i/c.w, color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		}
		return picture
	}
	return nil
}

func grab(w, h int, draw func(dc uintptr)) canvas {
	info := bitmapHeader{width: int32(w), height: -int32(h), planes: 1, bits: 32}
	info.size = uint32(unsafe.Sizeof(info))
	dc := gdi("CreateCompatibleDC", 0)
	defer gdi("DeleteDC", dc)
	var bits *uint32
	bitmap := gdi("CreateDIBSection", dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return canvas{}
	}
	defer gdi("DeleteObject", bitmap)
	old := gdi("SelectObject", dc, bitmap)
	draw(dc)
	gdi("GdiFlush")
	c := newCanvas(w, h)
	copy(c.pixels, unsafe.Slice(bits, w*h))
	gdi("SelectObject", dc, old)
	return c
}

// same compares what no text covers: the left margin with the button bar, and
// the places on the path, which their controls copy from the drawing. The title
// has to be there too.
func same(got, want canvas, left, top int) bool {
	if got.w < left+want.w || got.h < top+want.h {
		return false
	}
	parts := []rect{{0, 0, int(margin * ui.scale), want.h}}
	if ui.view.routed {
		for _, l := range ui.scene.labels[labelHops:] {
			parts = append(parts, rect{l.x, l.y, l.w, int(28 * ui.scale)})
		}
	}
	for _, r := range parts {
		different := 0
		for y := r.y; y < r.bottom(); y++ {
			for x := r.x; x < r.right(); x++ {
				if (got.pixels[(top+y)*got.w+left+x]^want.pixels[y*want.w+x])&0xffffff != 0 {
					different++
				}
			}
		}
		if different > r.w*r.h/50 {
			return false
		}
	}
	title := ui.scene.labels[labelTitle]
	for y := title.y; y < title.bottom(); y++ {
		for x := title.x; x < title.right(); x++ {
			if got.pixels[(top+y)*got.w+left+x]&0xffffff != ui.look.palette[paperPage] {
				return true
			}
		}
	}
	return false
}
