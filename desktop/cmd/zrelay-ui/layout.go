package main

import (
	"math"
	"strings"
)

type font int

const (
	fontText   font = iota
	fontTitle       // state line
	fontStrong      // names and values
	fontSmall
	fontLarge // elapsed time
	fontCode  // values that a person compares
	fontEntry
	fontCount
)

// Sizes at 96 DPI and the usual system text size, in pixels.
var fontSizes = [fontCount]struct {
	size  float64
	bold  bool
	fixed bool // every character has the same width
}{
	fontText: {size: 14}, fontTitle: {size: 20, bold: true}, fontStrong: {size: 14, bold: true},
	fontSmall: {size: 12}, fontLarge: {size: 28, bold: true},
	fontCode: {size: 26, bold: true, fixed: true}, fontEntry: {size: 20, fixed: true},
}

// metrics measures one line of text in pixels at the scale of the window.
type metrics interface {
	width(font, string) int
	height(font) int
}

type rect struct{ x, y, w, h int }

func (r rect) right() int  { return r.x + r.w }
func (r rect) bottom() int { return r.y + r.h }

// The text controls in reading order.
const (
	labelTitle = iota
	labelClock
	labelNote
	labelBlock // four of them for steps, values to compare or elapsed time
	labelEntry = labelBlock + 4
	labelHops  = labelEntry + 1 // name, state and value of each hop
	labelCount = labelHops + 9
)

type label struct {
	rect
	text  string
	font  font
	ink   ink
	paper ink
	right bool
}

// scene is a view at its place, in pixels.
type scene struct {
	w, h    int
	footer  int // top of the button bar
	labels  [labelCount]label
	field   rect // the box around the entry
	entry   rect // the entry itself
	buttons []rect
	shapes  []shape
}

const (
	sceneWidth  = 440
	sceneHeight = 406
	margin      = 24
	column      = 28 // symbols
	textLeft    = margin + column + 12
	textWidth   = sceneWidth - margin - textLeft
	barHeight   = 60
	compactRow  = 34
	tallRow     = 58 // at least. Spare room goes to the rows.
	tallestRow  = 66
)

// wrap breaks between words. A word that is too long alone is broken inside.
func wrap(m metrics, f font, text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		next := strings.TrimSpace(line + " " + word)
		if m.width(f, next) <= width {
			line = next
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		line = ""
		for _, r := range word {
			if line != "" && m.width(f, line+string(r)) > width {
				lines = append(lines, line)
				line = ""
			}
			line += string(r)
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

const newline = "\r\n"

func arrange(v view, m metrics, scale float64) scene {
	px := func(n float64) int { return int(math.Round(n * scale)) }
	at := func(n float64) float64 { return n * scale }
	s := scene{w: px(sceneWidth)}
	left, width, right := px(textLeft), px(textWidth), px(sceneWidth-margin)
	middle := at(margin) + at(column)/2
	draw := func(shapes ...shape) { s.shapes = append(s.shapes, shapes...) }
	put := func(i int, f font, text string, r rect, color ink) *label {
		s.labels[i] = label{rect: r, text: text, font: f, ink: color, paper: paperPage}
		return &s.labels[i]
	}
	// A block of wrapped lines. It returns the bottom.
	block := func(i int, f font, text string, y, width, limit int, color ink) int {
		lines := wrap(m, f, text, width)
		if len(lines) > limit {
			lines = lines[:limit]
			last := []rune(lines[limit-1])
			for len(last) > 0 && m.width(f, string(last)+"…") > width {
				last = last[:len(last)-1]
			}
			lines[limit-1] = string(last) + "…"
		}
		h := len(lines) * m.height(f)
		put(i, f, strings.Join(lines, newline), rect{left, y, width, h}, color)
		return y + h
	}

	// The state line, one sentence and what the state needs.
	y := px(22)
	room := width
	if v.clock != "" {
		w := m.width(fontSmall, v.clock) + px(4)
		put(labelClock, fontSmall, v.clock, rect{right - w, y + (m.height(fontTitle)-m.height(fontSmall))/2, w, m.height(fontSmall)}, inkMuted).right = true
		room -= w + px(8)
	}
	draw(badge(middle, float64(y)+float64(m.height(fontTitle))/2, at(12), v.tone)...)
	y = block(labelTitle, fontTitle, v.title, y, room, 2, inkText) + px(4)
	// Two lines are the rule. Keep their place, so that nothing below moves.
	y = max(block(labelNote, fontText, v.note, y, width, 3, inkText), y+2*m.height(fontText))

	compact := true
	y += px(16)
	switch {
	case v.entry:
		h := m.height(fontSmall)
		put(labelEntry, fontSmall, v.entryLabel, rect{left, y, width, h}, inkMuted)
		s.field = rect{left, y + h + px(6), width, m.height(fontEntry) + px(12)}
		s.entry = rect{s.field.x + px(10), s.field.y + px(6), s.field.w - px(20), m.height(fontEntry)}
		y = s.field.bottom()
	case v.request.code != "":
		row := m.height(fontCode) + px(6)
		box := rect{left, y, width, 2*row + px(16)}
		draw(shape{kind: shapeBox, x: float64(box.x), y: float64(box.y), w: float64(box.w), h: float64(box.h), r: at(6), ink: paperPanel})
		value := px(14) + max(m.width(fontSmall, v.requestText[0]), m.width(fontSmall, v.requestText[1])) + px(12)
		for i, text := range [2]string{v.request.code, v.request.address} {
			top := box.y + px(8) + i*row + px(3)
			put(labelBlock+2*i, fontSmall, v.requestText[i], rect{left + px(14), top + (m.height(fontCode)-m.height(fontSmall))/2, value - px(14), m.height(fontSmall)}, inkMuted).paper = paperPanel
			put(labelBlock+2*i+1, fontCode, text, rect{left + value, top, box.w - value - px(8), m.height(fontCode)}, inkText).paper = paperPanel
		}
		y = box.bottom()
	case v.since != "":
		put(labelBlock, fontLarge, v.since, rect{left, y, width, m.height(fontLarge)}, inkText)
		y += m.height(fontLarge)
		put(labelBlock+1, fontSmall, v.sinceLabel, rect{left, y, width, m.height(fontSmall)}, inkMuted)
		y += m.height(fontSmall)
	case v.step > 0:
		slot, radius := width/len(v.steps), at(10)
		for i, name := range v.steps {
			x := left + i*slot
			center := float64(y) + radius
			state, color := unknown, inkMuted
			if i+1 < v.step {
				state = good
			} else if i+1 == v.step {
				state, color = waiting, inkText
			}
			if i > 0 {
				line := shape{kind: shapeLine, x: float64(x-slot) + 2*radius + at(8), y: center, x2: float64(x) - at(8), y2: center, r: at(1), ink: inkLine}
				if i+1 <= v.step {
					line.ink = tones[good]
				}
				draw(line)
			}
			if state == unknown {
				draw(shape{kind: shapeRing, x: float64(x) + radius, y: center, r: radius - at(1), line: at(2), ink: inkLine})
			} else {
				draw(badge(float64(x)+radius, center, radius, state)...)
			}
			put(labelBlock+i, fontSmall, name, rect{x, y + px(26), slot, m.height(fontSmall)}, color)
		}
		y += px(26) + m.height(fontSmall)
	default:
		compact = false
		y -= px(16)
	}

	// The path sits on the button bar. The window grows only for text that
	// needs more room.
	row := px(tallRow)
	if compact {
		row = px(compactRow)
	}
	above, below := px(16), px(10)
	used := y + px(16) + above + below
	content := max(px(sceneHeight-barHeight), used+3*row)
	if !compact {
		row = min(px(tallestRow), (content-used)/3)
	}
	top := content - below - 3*row
	draw(shape{kind: shapeBox, x: at(margin), y: float64(top - above/2), w: float64(right) - at(margin), h: math.Max(1, math.Floor(scale)), ink: inkLine})
	radius := at(14)
	if compact {
		radius = at(11)
	}
	previous := 0.0
	for i, stop := range v.path {
		center := float64(top+i*row) + float64(row)/2
		if i > 0 {
			gap := at(3)
			if compact {
				gap = at(2)
			}
			draw(link(middle, previous+radius+gap, center-radius-gap, scale, stop.tone, i == hopPhone && v.linked || i > hopPhone && v.reached)...)
		}
		previous = center
		draw(node(middle, center, radius, i, stop.tone)...)
		name, word, value := labelHops+3*i, labelHops+3*i+1, labelHops+3*i+2
		strong, small := m.height(fontStrong), m.height(fontSmall)
		wordInk := inkText
		if stop.tone == good || stop.tone == unknown {
			wordInk = inkMuted
		}
		sign := px(15)
		if compact {
			w := m.width(fontSmall, stop.word) + px(2)
			x := right - w
			put(name, fontStrong, stop.name, rect{left, int(center) - strong/2, x - sign - left - px(8), strong}, inkText)
			put(word, fontSmall, stop.word, rect{x, int(center) - small/2, w, small}, wordInk)
			draw(mark(float64(x)-at(9), center, at(4.5), stop.tone, tones[stop.tone])...)
			continue
		}
		w := 0
		if stop.value != "" {
			w = m.width(fontStrong, stop.value) + px(4)
			color := inkText
			if stop.value == dash {
				color = inkMuted
			}
			put(value, fontStrong, stop.value, rect{right - w, int(center) - strong/2, w, strong}, color).right = true
			w += px(12)
		}
		y := int(center) - (strong+small+px(1))/2
		put(name, fontStrong, stop.name, rect{left, y, width - w, strong}, inkText)
		y += strong + px(1)
		put(word, fontSmall, stop.word, rect{left + sign, y, width - w - sign, small}, wordInk)
		draw(mark(float64(left)+at(5), float64(y)+float64(small)/2+at(0.5), at(4.5), stop.tone, tones[stop.tone])...)
	}

	// The way back is always at the right end and the main action before it.
	s.footer, s.h = content, content+px(barHeight)
	s.buttons = make([]rect, len(v.buttons))
	x, h := right, max(px(32), m.height(fontText)+px(12))
	for _, i := range buttonOrder(v.buttons) {
		w := max(px(92), m.width(fontText, shown(v.buttons[i].label))+px(30))
		if i == 2 {
			x = px(margin) + w
		}
		s.buttons[i] = rect{x - w, content + (px(barHeight)-h)/2, w, h}
		x -= w + px(8)
	}
	return s
}

// raised is the top of a window whose height was another one before. Growing
// must not push its buttons off the screen. Otherwise it stays where a person
// put it.
func raised(top, before, height int, area rect) int {
	if height <= before || top <= area.y || top+height <= area.bottom() {
		return top
	}
	return max(area.y, area.bottom()-height)
}

// buttonOrder lists the buttons from the right. A third one stands apart on
// the left.
func buttonOrder(buttons []button) []int {
	return [][]int{nil, {0}, {1, 0}, {1, 0, 2}}[len(buttons)]
}
