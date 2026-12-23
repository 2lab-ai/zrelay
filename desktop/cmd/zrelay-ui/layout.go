package main

import (
	"math"
	"strings"
)

type font int

const (
	fontText  font = iota
	fontTitle      // state line
	fontSmall
	fontLarge // response time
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
	fontText: {size: 14}, fontTitle: {size: 20, bold: true},
	fontSmall: {size: 12}, fontLarge: {size: 32, bold: true},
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
	labelNote
	labelBlock // four of them for values to compare
	labelEntry = labelBlock + 4
	labelReply = labelEntry + 1 // The window draws the controls from here on.
	labelHops  = labelReply + 1
	labelCount = labelHops + 3
)

type label struct {
	rect
	text  string // what a screen reader says
	seen  string // what a person sees
	font  font
	ink   ink
	align int // left, center or right in the numbers of Windows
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
	sceneHeight = 246
	margin      = 24
	pathWidth   = 240
	wordWidth   = 92 // below the phone, in the middle
	barHeight   = 60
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

func arrange(l locale, v view, m metrics, scale float64) scene {
	px := func(n float64) int { return int(math.Round(n * scale)) }
	at := func(n float64) float64 { return n * scale }
	s := scene{w: px(sceneWidth)}
	left, right := px(margin), px(sceneWidth-margin)
	width := right - left
	put := func(i int, f font, text string, r rect, color ink) *label {
		s.labels[i] = label{rect: r, text: text, seen: text, font: f, ink: color}
		return &s.labels[i]
	}
	// A block of wrapped lines. It returns the bottom.
	block := func(i int, f font, text string, left, y, limit int) int {
		if text == "" {
			return y
		}
		width := right - left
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
		put(i, f, strings.Join(lines, newline), rect{left, y, width, h}, inkText)
		return y + h
	}

	y := px(22)
	title := left
	if !v.routed && (v.tone == attention || v.tone == broken) { // The path has its own mark.
		s.shapes = badge(at(margin+12), float64(y)+float64(m.height(fontTitle))/2, at(12), v.tone)
		title += px(34)
	}
	y = block(labelTitle, fontTitle, v.title, title, y, 2) + px(4)
	// Two lines are the rule. Keep their place, so that nothing below moves.
	note, line := y, m.height(fontText)
	y += 2*line + px(12)

	// The rest sits on the button bar. The window is as high as its highest
	// state in all of them.
	row, small := m.height(fontCode)+px(6), m.height(fontSmall)
	field, reply := m.height(fontEntry)+px(12), m.height(fontLarge)
	content := max(px(sceneHeight-barHeight), y+max(reply, small+px(6)+field)+px(16))
	bottom := content - px(16)
	lines := 3
	if v.entry == "" && v.request.code == "" && !v.routed {
		lines = max(lines, (content-px(4)-note)/line) // Nothing is below the engine's own words.
	}
	block(labelNote, fontText, v.note, left, note, lines)
	switch {
	case v.entry != "":
		s.field = rect{left, bottom - field, width, field}
		s.entry = rect{left + px(10), s.field.y + px(6), width - px(20), field - px(12)}
		put(labelEntry, fontSmall, v.entry, rect{left, s.field.y - px(6) - small, width, small}, inkMuted)
	case v.request.code != "":
		value := max(m.width(fontSmall, v.requestText[0]), m.width(fontSmall, v.requestText[1])) + px(16)
		for i, text := range [2]string{v.request.code, v.request.address} {
			top := bottom - (2-i)*row
			put(labelBlock+2*i, fontSmall, v.requestText[i], rect{left, top + (row-small)/2, value, small}, inkMuted)
			put(labelBlock+2*i+1, fontCode, text, rect{left + value, top + px(3), width - value, row - px(6)}, inkText)
		}
	case v.routed:
		radius, word, path := px(14), px(wordWidth), px(pathWidth)
		high := 2*radius + px(4) + small
		side, top := (path-word)/2, bottom-high
		if v.reply != "" {
			number := put(labelReply, fontLarge, l.text("Response time ", "응답 시간 ")+v.reply, rect{left + path, top + radius - reply/2, width - path, reply}, inkText)
			number.seen, number.align = v.reply, 2
		}
		spots := [3]rect{{left, top, side, high}, {left + side, top, word, high}, {left + side + word, top, side, high}}
		center, step := float64(top+radius), (path-2*radius)/2
		for i, h := range v.path {
			x := float64(left + radius + i*step)
			if i > 0 {
				gap := float64(radius) + at(6)
				s.shapes = append(s.shapes, link(x-float64(step)+gap, x-gap, center, scale, v.path[hopLaptop].tone == good, h.tone)...)
			}
			s.shapes = append(s.shapes, node(x, center, float64(radius), i, h.tone)...)
			place := put(labelHops+i, fontSmall, l.say(places[i])+", "+h.word, spots[i], inkText)
			place.seen, place.align = "", i
			if h.seen {
				place.seen = h.word
			}
		}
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
