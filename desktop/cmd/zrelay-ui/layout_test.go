package main

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

// wideText measures a little more than the fonts of Windows do.
type wideText float64

func (k wideText) width(f font, text string) int {
	em := 0.0
	for _, r := range text {
		switch {
		case fontSizes[f].fixed:
			em += 0.56
		case r >= 0x1100 && r < 0x2000, r >= 0x3000:
			em += 0.95
		case strings.ContainsRune(" .,:'il·’()“”", r):
			em += 0.32
		case strings.ContainsRune("mwMW", r):
			em += 0.92
		default:
			em += 0.58
		}
	}
	return int(math.Ceil(em * fontSizes[f].size * float64(k)))
}

func (k wideText) height(f font) int { return int(math.Ceil(fontSizes[f].size * 1.36 * float64(k))) }

func overlap(a, b rect) bool {
	return a.w > 0 && b.w > 0 && a.x < b.right() && b.x < a.right() && a.y < b.bottom() && b.y < a.bottom()
}

func TestLayout(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2, 3.375} {
		for _, l := range []locale{"en", "ko"} {
			for _, e := range examples(l) {
				v := e.session.view(l, e.now)
				m := wideText(scale)
				s := arrange(l, v, m, scale)
				name := e.name + " " + string(l)
				var all []rect
				for i, p := range s.labels {
					if p.text == "" {
						continue
					}
					lines := strings.Split(p.seen, newline)
					for _, line := range lines {
						if w := m.width(p.font, shown(line)); w > p.w {
							t.Errorf("%s at %v: %q needs %d of %d", name, scale, line, w, p.w)
						}
					}
					if len(lines)*m.height(p.font) > p.h {
						t.Errorf("%s at %v: %q is too high", name, scale, p.text)
					}
					if i == labelNote && len(lines) > 2 && e.name != "error-long" {
						t.Errorf("%s at %v: three lines of text: %q", name, scale, p.text)
					}
					if i == labelTitle && len(lines) > 1 {
						t.Errorf("%s at %v: the state needs two lines: %q", name, scale, p.text)
					}
					if whole := strings.Join(strings.Fields(v.note), " "); i == labelNote && strings.Join(strings.Fields(p.text), " ") != whole {
						t.Errorf("%s at %v: %q shows only %q", name, scale, whole, p.text)
					}
					if p.bottom() > s.footer {
						t.Errorf("%s at %v: %q is behind the buttons", name, scale, p.text)
					}
					all = append(all, p.rect)
				}
				if v.entry != "" {
					all = append(all, s.field)
				}
				all = append(all, s.buttons...)
				for i, r := range all {
					if r.x < 0 || r.y < 0 || r.right() > s.w || r.bottom() > s.h {
						t.Errorf("%s at %v: %v is outside of %d × %d", name, scale, r, s.w, s.h)
					}
					for _, other := range all[:i] {
						if overlap(r, other) {
							t.Errorf("%s at %v: %v and %v overlap", name, scale, r, other)
						}
					}
				}
				for _, b := range s.buttons {
					if float64(b.h) < 32*scale-1 {
						t.Errorf("%s: a button is only %d high", name, b.h)
					}
				}
				if want := int(math.Round((sceneHeight-barHeight)*scale)) + int(math.Round(barHeight*scale)); s.h != want {
					t.Errorf("%s at %v: the height is %d, not %d", name, scale, s.h, want)
				}
			}
		}
	}
}

// Only a window that grows moves. Otherwise it stays where a person put it.
func TestWindowStaysWhereItIs(t *testing.T) {
	area := rect{0, 40, 1000, 700} // down to 740
	for _, c := range []struct {
		name                string
		top, before, height int
		want                int
	}{
		{"nothing changes", 500, 400, 400, 500},
		{"lower than before", 500, 400, 380, 500},
		{"higher, with room", 100, 400, 420, 100},
		{"higher, over the edge", 330, 400, 420, 320},
		{"higher, dragged down", 600, 400, 420, 320},
		{"higher than the screen", 60, 400, 900, 40},
		{"at the top already", 40, 400, 900, 40},
		{"above the top", -20, 400, 900, -20},
	} {
		if got := raised(c.top, c.before, c.height, area); got != c.want {
			t.Errorf("%s: moved to %d, not %d", c.name, got, c.want)
		}
	}
}

func tonesOf(v view) []tone { return []tone{v.path[0].tone, v.path[1].tone, v.path[2].tone} }

// Each state names itself, has at most one main action and keeps its access
// keys apart. Both languages carry the same facts.
func TestWords(t *testing.T) {
	en, ko := examples("en"), examples("ko")
	for i := range en {
		a, b := en[i].session.view("en", en[i].now), ko[i].session.view("ko", ko[i].now)
		name := en[i].name
		if a.title == "" || b.title == a.title || (a.note == "") != (b.note == "") || a.note != "" && b.note == a.note && name != "error-long" {
			t.Errorf("%s: missing words: %q %q %q %q", name, a.title, a.note, b.title, b.note)
		}
		if a.tone != b.tone || !reflect.DeepEqual(tonesOf(a), tonesOf(b)) || a.reply != b.reply || len(a.buttons) != len(b.buttons) || (a.request.code == "") != (b.request.code == "") {
			t.Errorf("%s: the languages differ", name)
		}
		for l, v := range map[locale]view{"en": a, "ko": b} {
			keys, main, slots := "", 0, map[int]bool{}
			for _, button := range v.buttons {
				_, key, ok := strings.Cut(button.label, "&")
				if !ok || strings.Contains(strings.ToUpper(keys), strings.ToUpper(key[:1])) {
					t.Errorf("%s %s: access key of %q", name, l, button.label)
				}
				keys += key[:1]
				if button.primary {
					main++
				}
				if slots[button.slot()] {
					t.Errorf("%s %s: two buttons in one place", name, l)
				}
				slots[button.slot()] = true
			}
			if main > 1 {
				t.Errorf("%s %s: %d main actions", name, l, main)
			}
			words := v.title + v.note + v.entry
			if strings.Contains(words, "휴대전화") || strings.Contains(strings.ToLower(words), "password") || strings.Contains(words, "암호") {
				t.Errorf("%s %s: %q", name, l, words)
			}
			if len(v.tip) > 127 {
				t.Errorf("%s %s: the tooltip is too long", name, l)
			}
		}
	}
}

func contrast(a, b uint32) float64 {
	light := func(c uint32) float64 {
		sum := 0.0
		for i, k := range []float64{0.0722, 0.7152, 0.2126} {
			v := float64(c>>(8*i)&0xff) / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			sum += k * v
		}
		return sum + 0.05
	}
	x, y := light(a), light(b)
	return math.Max(x, y) / math.Min(x, y)
}

func TestContrast(t *testing.T) {
	for name, p := range map[string]palette{"light": lightPalette, "dark": darkPalette, "contrast": contrastPalette(0, 0xffffff, 0, 0xffffff, 0x1aebff, 0)} {
		for _, pair := range [][2]ink{{inkText, paperPage}, {inkMuted, paperPage}, {inkText, paperField},
			{inkOnAccent, inkAccent}, {inkButtonText, inkButton}, {inkOnTone, inkGood}, {inkOnTone, inkAttention}, {inkOnTone, inkBroken}, {inkOnTone, inkWaiting}, {inkOnTone, inkUnknown}} {
			if c := contrast(p[pair[0]], p[pair[1]]); c < 4.5 {
				t.Errorf("%s: colors %v have a contrast of %.1f", name, pair, c)
			}
		}
		for _, i := range []ink{inkGood, inkAttention, inkBroken, inkWaiting, inkUnknown} {
			if c := contrast(p[i], p[paperPage]); c < 3 {
				t.Errorf("%s: state color %d has a contrast of %.1f", name, i, c)
			}
		}
	}
}

func TestIcons(t *testing.T) {
	seen := map[string]bool{}
	for _, size := range []int{16, 20, 24, 32} {
		for tone := unknown; tone <= waiting; tone++ {
			c := trayIcon(size, tone)
			if len(c.pixels) != size*size || c.pixels[size/2]>>24 != 0xff || c.pixels[0]>>24 == 0xff {
				t.Fatalf("icon %d %d has no plate with round corners", size, tone)
			}
			key := ""
			for _, v := range c.pixels {
				key += string(rune(v >> 12 & 0xfff))
			}
			if seen[key] {
				t.Fatalf("icon %d %d looks like another one", size, tone)
			}
			seen[key] = true
		}
	}
}

// A control that shows a part of the window has the same pixels there, and
// none from beyond the edge.
func TestCut(t *testing.T) {
	e := drive(status{phaseTunnel, ""})
	s := arrange("en", e.view("en", noon), wideText(1), 1)
	all := s.paint(lightPalette, false, 1)
	for _, r := range []rect{s.labels[labelHops+hopPhone].rect, {s.w - 10, s.h - 10, 30, 30}} {
		part := all.cut(r)
		for i, got := range part.pixels {
			x, y := r.x+i%r.w, r.y+i/r.w
			want := uint32(0)
			if x < s.w && y < s.h {
				want = all.pixels[y*s.w+x]
			}
			if got != want {
				t.Fatalf("%v: %#x at %d, %d, not %#x", r, got, x, y, want)
			}
		}
	}
	if len(canvas{}.cut(rect{0, 0, 4, 4}).pixels) != 16 {
		t.Fatal("nothing is drawn yet")
	}
}
