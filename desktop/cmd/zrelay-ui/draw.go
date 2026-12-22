package main

import (
	"encoding/binary"
	"math"
)

// ink names a color by its role. The palette decides how it looks.
type ink int

const (
	inkText ink = iota
	inkMuted
	inkLine
	inkUnknown
	inkGood
	inkAttention
	inkBroken
	inkWaiting
	inkOnTone // on a disc in the color of a state
	inkDisc   // a hop without a known state
	paperPage
	paperPanel
	paperBar
	paperField
	inkAccent
	inkOnAccent
	inkButton
	inkButtonText
	inkButtonEdge
	inkCount
)

var tones = [...]ink{unknown: inkUnknown, good: inkGood, attention: inkAttention, broken: inkBroken, waiting: inkWaiting}

// palette holds red, green and blue in one number, red first.
type palette [inkCount]uint32

var lightPalette = palette{
	inkText: 0x1b1b1b, inkMuted: 0x5d5d5d, inkLine: 0xdcdcdc, inkUnknown: 0x6b6b6b,
	inkGood: 0x0f7b0f, inkAttention: 0x9d5d00, inkBroken: 0xc42b1c, inkWaiting: 0x005fb8,
	inkOnTone: 0xffffff, inkDisc: 0xe6e6e6,
	paperPage: 0xffffff, paperPanel: 0xf3f3f3, paperBar: 0xf3f3f3, paperField: 0xffffff,
	inkAccent: 0x005fb8, inkOnAccent: 0xffffff,
	inkButton: 0xfdfdfd, inkButtonText: 0x1b1b1b, inkButtonEdge: 0xb8b8b8,
}

var darkPalette = palette{
	inkText: 0xffffff, inkMuted: 0xc0c0c0, inkLine: 0x4a4a4a, inkUnknown: 0xa0a0a0,
	inkGood: 0x6ccb5f, inkAttention: 0xfce100, inkBroken: 0xff99a4, inkWaiting: 0x60cdff,
	inkOnTone: 0x1b1b1b, inkDisc: 0x474747,
	paperPage: 0x2b2b2b, paperPanel: 0x383838, paperBar: 0x202020, paperField: 0x1f1f1f,
	inkAccent: 0x60cdff, inkOnAccent: 0x101010,
	inkButton: 0x373737, inkButtonText: 0xffffff, inkButtonEdge: 0x6a6a6a,
}

// contrastPalette uses only the colors that a person chose for high contrast.
func contrastPalette(window, text, face, faceText, highlight, highlightText uint32) palette {
	var p palette
	for i := range p {
		p[i] = text
	}
	for _, i := range []ink{paperPage, paperPanel, paperBar, paperField, inkOnTone, inkDisc} {
		p[i] = window
	}
	p[inkAccent], p[inkOnAccent] = highlight, highlightText
	p[inkButton], p[inkButtonText], p[inkButtonEdge] = face, faceText, faceText
	return p
}

type shapeKind int

const (
	shapeBox  shapeKind = iota // x, y, w, h with corners of radius r
	shapeDisc                  // center x, y and radius r
	shapeRing                  // the same with a line of this width
	shapeLine                  // from x, y to x2, y2 with round ends of radius r
	shapeOval                  // outline with the radii w and h
)

type shape struct {
	kind       shapeKind
	x, y, w, h float64
	x2, y2     float64
	r, line    float64
	ink        ink
}

// canvas is a top-down bitmap in the byte order of Windows, opaque unless it
// starts clear.
type canvas struct {
	w, h   int
	pixels []uint32
}

func newCanvas(w, h int) canvas { return canvas{w, h, make([]uint32, max(0, w*h))} }

func (c canvas) fill(r rect, color uint32) {
	for y := max(0, r.y); y < min(c.h, r.bottom()); y++ {
		for x := max(0, r.x); x < min(c.w, r.right()); x++ {
			c.pixels[y*c.w+x] = 0xff000000 | color
		}
	}
}

// distance is negative inside a shape. Its slope of one pixel makes the edge.
func (s shape) distance(x, y float64) float64 {
	switch s.kind {
	case shapeBox:
		r := math.Min(s.r, math.Min(s.w, s.h)/2)
		dx := math.Abs(x-s.x-s.w/2) - s.w/2 + r
		dy := math.Abs(y-s.y-s.h/2) - s.h/2 + r
		d := math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - r
		if s.line > 0 {
			return math.Abs(d+s.line/2) - s.line/2
		}
		return d
	case shapeDisc:
		return math.Hypot(x-s.x, y-s.y) - s.r
	case shapeRing:
		return math.Abs(math.Hypot(x-s.x, y-s.y)-s.r) - s.line/2
	case shapeOval:
		// Close enough for the thin meridian of a small globe.
		k := math.Hypot((x-s.x)/s.w, (y-s.y)/s.h)
		slope := math.Hypot((x-s.x)/(s.w*s.w), (y-s.y)/(s.h*s.h))
		if slope == 0 {
			return s.w
		}
		return math.Abs(k*(k-1)/slope) - s.line/2
	default:
		dx, dy := s.x2-s.x, s.y2-s.y
		t := 0.0
		if length := dx*dx + dy*dy; length > 0 {
			t = math.Max(0, math.Min(1, ((x-s.x)*dx+(y-s.y)*dy)/length))
		}
		return math.Hypot(x-s.x-t*dx, y-s.y-t*dy) - s.r
	}
}

func (s shape) bounds() (x0, y0, x1, y1 float64) {
	switch s.kind {
	case shapeBox:
		return s.x, s.y, s.x + s.w, s.y + s.h
	case shapeOval:
		return s.x - s.w - s.line, s.y - s.h - s.line, s.x + s.w + s.line, s.y + s.h + s.line
	case shapeLine:
		return math.Min(s.x, s.x2) - s.r, math.Min(s.y, s.y2) - s.r, math.Max(s.x, s.x2) + s.r, math.Max(s.y, s.y2) + s.r
	default:
		r := s.r + s.line
		return s.x - r, s.y - r, s.x + r, s.y + r
	}
}

func (c canvas) draw(p palette, shapes ...shape) {
	for _, s := range shapes {
		x0, y0, x1, y1 := s.bounds()
		for y := max(0, int(y0)-1); y < min(c.h, int(y1)+2); y++ {
			for x := max(0, int(x0)-1); x < min(c.w, int(x1)+2); x++ {
				cover := math.Max(0, math.Min(1, 0.5-s.distance(float64(x)+0.5, float64(y)+0.5)))
				if cover > 0 {
					at := &c.pixels[y*c.w+x]
					*at = blend(*at, p[s.ink], cover)
				}
			}
		}
	}
}

// blend puts a color over a pixel whose colors are not multiplied by its
// opacity, as icons store them.
func blend(under, color uint32, cover float64) uint32 {
	old := float64(under>>24) / 255 * (1 - cover)
	total := cover + old
	out := uint32(math.Round(total*255)) << 24
	for shift := 0; shift <= 16; shift += 8 {
		mix := (float64(color>>shift&0xff)*cover + float64(under>>shift&0xff)*old) / total
		out |= uint32(math.Round(mix)) << shift
	}
	return out
}

// mark is the symbol of a state: a check, an exclamation mark, a cross, dots
// or a short line.
func mark(x, y, r float64, t tone, color ink) []shape {
	line := func(x1, y1, x2, y2 float64) shape {
		return shape{kind: shapeLine, x: x + x1*r, y: y + y1*r, x2: x + x2*r, y2: y + y2*r, r: r * 0.2, ink: color}
	}
	dot := func(dx, dy, size float64) shape {
		return shape{kind: shapeDisc, x: x + dx*r, y: y + dy*r, r: r * size, ink: color}
	}
	switch t {
	case good:
		return []shape{line(-0.75, 0.05, -0.2, 0.6), line(-0.2, 0.6, 0.8, -0.55)}
	case attention:
		return []shape{line(0, -0.85, 0, 0.15), dot(0, 0.75, 0.24)}
	case broken:
		return []shape{line(-0.6, -0.6, 0.6, 0.6), line(-0.6, 0.6, 0.6, -0.6)}
	case waiting:
		return []shape{dot(-0.75, 0, 0.24), dot(0, 0, 0.24), dot(0.75, 0, 0.24)}
	}
	return []shape{line(-0.6, 0, 0.6, 0)}
}

// badge is a symbol on a disc in the color of its state.
func badge(x, y, r float64, t tone) []shape {
	disc := shape{kind: shapeDisc, x: x, y: y, r: r, ink: tones[t]}
	return append([]shape{disc}, mark(x, y, r*0.55, t, inkOnTone)...)
}

// node draws one stop of the path: a laptop, a phone or the Internet.
func node(x, y, r float64, hop int, t tone) []shape {
	disc, color := tones[t], inkOnTone
	if t == unknown {
		disc, color = inkDisc, inkUnknown
	}
	line := r * 0.13
	shapes := []shape{{kind: shapeDisc, x: x, y: y, r: r, ink: disc}}
	switch hop {
	case hopLaptop:
		return append(shapes,
			shape{kind: shapeBox, x: x - 0.42*r, y: y - 0.42*r, w: 0.84 * r, h: 0.62 * r, r: 0.1 * r, line: line, ink: color},
			shape{kind: shapeLine, x: x - 0.55*r, y: y + 0.38*r, x2: x + 0.55*r, y2: y + 0.38*r, r: line * 0.6, ink: color})
	case hopPhone:
		return append(shapes,
			shape{kind: shapeBox, x: x - 0.32*r, y: y - 0.55*r, w: 0.64 * r, h: 1.1 * r, r: 0.14 * r, line: line, ink: color},
			shape{kind: shapeLine, x: x - 0.08*r, y: y + 0.33*r, x2: x + 0.08*r, y2: y + 0.33*r, r: line * 0.45, ink: color})
	}
	return append(shapes,
		shape{kind: shapeRing, x: x, y: y, r: 0.52 * r, line: line, ink: color},
		shape{kind: shapeOval, x: x, y: y, w: 0.22 * r, h: 0.52 * r, line: line * 0.8, ink: color},
		shape{kind: shapeLine, x: x - 0.5*r, y: y, x2: x + 0.5*r, y2: y, r: line * 0.4, ink: color})
}

// link is the way into a hop: a line where traffic gets through, a cross at a
// break and dots where nothing is known.
func link(x, top, bottom, scale float64, t tone, reached bool) []shape {
	if t == broken {
		return mark(x, (top+bottom)/2, math.Min(5*scale, (bottom-top)/2), broken, inkBroken)
	}
	if bottom <= top {
		return nil
	}
	if reached && (t == good || t == attention) {
		return []shape{{kind: shapeLine, x: x, y: top + 1.5*scale, x2: x, y2: bottom - 1.5*scale, r: 1.5 * scale, ink: tones[t]}}
	}
	color := inkUnknown
	if t == waiting {
		color = inkWaiting
	}
	count := max(1, int((bottom-top)/(5*scale)))
	gap := (bottom - top) / float64(count)
	dots := make([]shape, count)
	for i := range dots {
		dots[i] = shape{kind: shapeDisc, x: x, y: top + gap*(float64(i)+0.5), r: 1.3 * scale, ink: color}
	}
	return dots
}

// buttonLook is how a button answers the pointer and the keyboard.
type buttonLook struct{ primary, hot, pressed, focused bool }

func (c canvas) button(p palette, look buttonLook, scale float64) (text uint32) {
	face, edge, label := p[inkButton], p[inkButtonEdge], p[inkButtonText]
	if look.primary {
		face, edge, label = p[inkAccent], p[inkAccent], p[inkOnAccent]
	}
	shade := 0.0
	if look.hot {
		shade = 0.08
	}
	if look.pressed {
		shade = 0.18
	}
	face = blend(0xff000000|face, label, shade) & 0xffffff
	inset := 0.0
	c.fill(rect{0, 0, c.w, c.h}, p[paperBar])
	if look.focused {
		// The ring stays inside the control and does not depend on color.
		c.draw(palette{p[inkText]}, shape{kind: shapeBox, w: float64(c.w), h: float64(c.h), r: 6 * scale, line: 2 * scale})
		inset = 3 * scale
	}
	w, h := float64(c.w)-2*inset, float64(c.h)-2*inset
	line := math.Max(1, math.Floor(scale))
	c.draw(palette{edge}, shape{kind: shapeBox, x: inset, y: inset, w: w, h: h, r: 4 * scale})
	c.draw(palette{face}, shape{kind: shapeBox, x: inset + line, y: inset + line, w: w - 2*line, h: h - 2*line, r: 4*scale - line})
	return label
}

// relayMark is a path between two ends on a dark plate, readable on a light
// and on a dark taskbar. The path runs from one corner to the other.
func relayMark(size int, from, to float64, ink uint32) (canvas, palette) {
	c, n := newCanvas(size, size), float64(size)
	p := palette{0x1b1b1b, ink}
	c.draw(p, shape{kind: shapeBox, w: n, h: n, r: n * 0.2, ink: 0})
	a, b, r := n*from, n*to, math.Max(0.8, n*0.055)
	for _, line := range [][4]float64{{a, a, b, a}, {b, a, a, b}, {a, b, b, b}} {
		c.draw(p, shape{kind: shapeLine, x: line[0], y: line[1], x2: line[2], y2: line[3], r: r, ink: 1})
	}
	c.draw(p, shape{kind: shapeDisc, x: a, y: a, r: r * 1.8, ink: 1}, shape{kind: shapeDisc, x: b, y: b, r: r * 1.8, ink: 1})
	return c, p
}

func appIcon(size int) canvas {
	c, _ := relayMark(size, 0.24, 0.76, 0xffffff)
	return c
}

// trayIcon adds the state as a sign in the corner. A quiet mark without a
// sign means that nothing is running.
func trayIcon(size int, t tone) canvas {
	if t == unknown {
		c, _ := relayMark(size, 0.24, 0.76, 0x9a9a9a)
		return c
	}
	c, p := relayMark(size, 0.17, 0.6, 0xffffff)
	// A ring in the color of the plate separates the sign from the mark.
	center, radius := float64(size)*0.73, float64(size)*0.27
	c.draw(p, shape{kind: shapeDisc, x: center, y: center, r: radius + float64(size)*0.05, ink: 0})
	c.draw(darkPalette, badge(center, center, radius, t)...)
	return c
}

// paint draws everything of the window but its controls.
func (s scene) paint(p palette, focused bool, scale float64) canvas {
	c := newCanvas(s.w, s.h)
	c.fill(rect{0, 0, s.w, s.footer}, p[paperPage])
	c.fill(rect{0, s.footer, s.w, s.h - s.footer}, p[paperBar])
	c.fill(rect{0, s.footer, s.w, max(1, int(scale))}, p[inkLine])
	c.draw(p, s.shapes...)
	if s.field.w > 0 {
		c.entryBox(p, s.field, focused, scale)
	}
	return c
}

// resource is the form in which Windows keeps an icon: a header, the pixels
// from the bottom up and an empty mask, since pixels carry their own opacity.
func (c canvas) resource() []byte {
	mask := (c.w + 31) / 32 * 4 * c.h
	b := binary.LittleEndian.AppendUint32(nil, 40)
	for _, v := range []uint32{uint32(c.w), uint32(2 * c.h), 1 | 32<<16, 0, 0, 0, 0, 0, 0} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	for y := c.h - 1; y >= 0; y-- {
		for _, v := range c.pixels[y*c.w : (y+1)*c.w] {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	return append(b, make([]byte, mask)...)
}

// entryBox is the frame of the code entry. The entry itself has none.
func (c canvas) entryBox(p palette, r rect, focused bool, scale float64) {
	edge, line := p[inkButtonEdge], math.Max(1, math.Floor(scale))
	if focused {
		edge, line = p[inkAccent], 2*line
	}
	x, y, w, h := float64(r.x), float64(r.y), float64(r.w), float64(r.h)
	c.draw(palette{edge}, shape{kind: shapeBox, x: x, y: y, w: w, h: h, r: 4 * scale})
	c.draw(palette{p[paperField]}, shape{kind: shapeBox, x: x + line, y: y + line, w: w - 2*line, h: h - 2*line, r: math.Max(0, 4*scale-line)})
}
