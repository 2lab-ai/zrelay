package main

import (
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	kernel = windows.NewLazySystemDLL("kernel32.dll")
	dwm    = windows.NewLazySystemDLL("dwmapi.dll")
	notify = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
)

//go:uintptrescapes
func user(name string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(name).Call(args...)
	return r
}

//go:uintptrescapes
func gdi(name string, args ...uintptr) uintptr {
	r, _, _ := gdi32.NewProc(name).Call(args...)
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
	var s [1024]uint16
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

func visible(hwnd uintptr) bool { return user("IsWindowVisible", hwnd) != 0 }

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

type paintInfo struct {
	dc              uintptr
	erase           int32
	area            [4]int32
	restore, update int32
	reserved        [32]byte
}

type drawItem struct {
	kind, id, item, action, state uint32
	hwnd, dc                      uintptr
	area                          [4]int32
	data                          uintptr
}

type trackMouse struct {
	size, flags uint32
	hwnd        uintptr
	hover       uint32
}

type monitorInfo struct {
	size       uint32
	full, work [4]int32
	flags      uint32
}

type logFont struct {
	height, width, escapement, orientation, weight int32
	flags                                          [8]byte
	face                                           [32]uint16
}

type windowMetrics struct {
	size                                                         uint32
	border, scrollWidth, scrollHeight, captionWidth, captionHigh int32
	caption                                                      logFont
	smallWidth, smallHeight                                      int32
	small                                                        logFont
	menuWidth, menuHeight                                        int32
	menu, status, message                                        logFont
	padding                                                      int32
}

type highContrast struct {
	size, flags uint32
	scheme      *uint16
}

type bitmapHeader struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	xDensity, yDensity     int32
	used, important        uint32
}

// The sizes that Windows expects from a 64-bit program.
var (
	_ [72]byte  = [unsafe.Sizeof(windowClass{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(message{})]byte{}
	_ [72]byte  = [unsafe.Sizeof(paintInfo{})]byte{}
	_ [64]byte  = [unsafe.Sizeof(drawItem{})]byte{}
	_ [24]byte  = [unsafe.Sizeof(trackMouse{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(monitorInfo{})]byte{}
	_ [504]byte = [unsafe.Sizeof(windowMetrics{})]byte{}
	_ [16]byte  = [unsafe.Sizeof(highContrast{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(bitmapHeader{})]byte{}
	_ [976]byte = [unsafe.Sizeof(trayIconData{})]byte{}
)

// look is what the system decides about the appearance.
type look struct {
	palette palette
	dark    bool
	face    string
	text    float64 // text size relative to the usual one
}

func setting(root registry.Key, path, name string) (uint64, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	v, _, err := key.GetIntegerValue(name)
	return v, err == nil
}

func systemLook(dpi int) look {
	l := look{palette: lightPalette, face: "Segoe UI", text: 1}
	light, ok := setting(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme")
	if ok && light == 0 {
		l.palette, l.dark = darkPalette, true
	}
	contrast := highContrast{}
	contrast.size = uint32(unsafe.Sizeof(contrast))
	known := user("SystemParametersInfoW", 0x42, uintptr(contrast.size), uintptr(unsafe.Pointer(&contrast)), 0) != 0
	if contrast.scheme != nil {
		windows.LocalFree(windows.Handle(unsafe.Pointer(contrast.scheme))) // Windows allocates the name of the scheme.
	}
	if known && contrast.flags&1 != 0 {
		color := func(i uintptr) uint32 { return swap(uint32(user("GetSysColor", i))) }
		// Window, its text, button face, its text, highlight, its text.
		l.palette = contrastPalette(color(5), color(8), color(15), color(18), color(13), color(14))
		l.dark = false // The person's own colors apply to the title bar too.
	}
	m := windowMetrics{}
	m.size = uint32(unsafe.Sizeof(m))
	if user("SystemParametersInfoForDpi", 0x29, uintptr(m.size), uintptr(unsafe.Pointer(&m)), 0, uintptr(dpi)) != 0 && m.message.face[0] != 0 {
		l.face = windows.UTF16ToString(m.message.face[:])
		l.text = math.Abs(float64(m.message.height)) / (12 * float64(dpi) / 96)
	}
	// The accessibility setting for larger text.
	if percent, ok := setting(registry.CURRENT_USER, `Software\Microsoft\Accessibility`, "TextScaleFactor"); ok {
		l.text = max(l.text, float64(percent)/100)
	}
	l.text = min(max(l.text, 1), 2.25)
	return l
}

// swap turns red first into blue first, as GDI wants colors, and back.
func swap(color uint32) uint32 { return color&0xff<<16 | color&0xff00 | color>>16&0xff }

func (c canvas) show(dc uintptr, x, y int) {
	if len(c.pixels) == 0 {
		return
	}
	info := bitmapHeader{width: int32(c.w), height: -int32(c.h), planes: 1, bits: 32}
	info.size = uint32(unsafe.Sizeof(info))
	gdi("SetDIBitsToDevice", dc, uintptr(x), uintptr(y), uintptr(c.w), uintptr(c.h), 0, 0, 0, uintptr(c.h),
		uintptr(unsafe.Pointer(&c.pixels[0])), uintptr(unsafe.Pointer(&info)), 0)
}

func (c canvas) icon() uintptr {
	data := c.resource()
	return user("CreateIconFromResourceEx", uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(c.w), uintptr(c.h), 0)
}

// pen measures text with the fonts of the window.
type pen struct {
	dc      uintptr
	fonts   [fontCount]uintptr
	heights [fontCount]int
}

func newPen(l look, scale float64) *pen {
	p := &pen{dc: gdi("CreateCompatibleDC", 0)}
	for i, f := range fontSizes {
		weight, face := uintptr(400), l.face
		if f.bold {
			weight = 600
		}
		if f.fixed {
			face = "Consolas"
		}
		size := int(math.Round(f.size * scale))
		p.fonts[i] = gdi("CreateFontW", uintptr(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(face))))
		var metrics [16]int32
		gdi("SelectObject", p.dc, p.fonts[i])
		gdi("GetTextMetricsW", p.dc, uintptr(unsafe.Pointer(&metrics)))
		p.heights[i] = int(metrics[0])
	}
	return p
}

func (p *pen) height(f font) int { return p.heights[f] }

func (p *pen) width(f font, text string) int {
	s, err := windows.UTF16FromString(text)
	if err != nil || len(s) < 2 {
		return 0
	}
	var size [2]int32
	gdi("SelectObject", p.dc, p.fonts[f])
	gdi("GetTextExtentPoint32W", p.dc, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&size)))
	return int(size[0])
}

func (p *pen) close() {
	gdi("DeleteDC", p.dc) // This also lets go of the selected font.
	for _, f := range p.fonts {
		gdi("DeleteObject", f)
	}
}
