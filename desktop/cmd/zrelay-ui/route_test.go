package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRouteDetailOnScreen(t *testing.T) {
	for _, l := range []locale{"en", "ko"} {
		base := said(l, exampleErrors["routes"])
		plain := explain(base)
		for n := 1; n <= 16; n++ {
			stage := fmt.Sprintf("R%02d", n)
			note := routeNotes[stage]
			if note.en == "" || note.ko == "" || note.en == note.ko {
				t.Fatalf("%s needs an action in both languages", stage)
			}
			for _, fields := range []string{"", " E87", " IF23", " E4294967295 IF4294967295"} {
				tag := " [" + stage + fields + "]"
				for _, phase := range []string{phaseError, phaseLost} {
					s := drive(status{phaseApproval, exampleRequest}, status{phaseConnecting, ""}, event1(t, phase, base+tag))
					v := s.view(l, noon)
					if s.phase != phaseError || s.prompt != promptNone || s.failing.IsZero() ||
						v.title != l.say(plain.title) || v.note != l.say(note)+tag || v.tone != broken ||
						len(v.buttons) != 2 || v.buttons[0] != l.button(actRetry) || v.buttons[1] != l.cancel() {
						t.Fatalf("%s %s%s: got %+v", l, phase, tag, v)
					}
					for _, scale := range []float64{1, 1.25, 1.5, 2, 3.375} {
						layout := arrange(l, v, wideText(scale), scale)
						label := layout.labels[labelNote]
						lines := strings.Split(label.seen, newline)
						if len(lines) > 2 || strings.Join(lines, " ") != v.note || label.bottom() > layout.footer {
							t.Fatalf("%s at %v: %q does not fit: %q", l, scale, v.note, label.seen)
						}
					}
				}
			}
		}
		if explain(base).note != plain.note {
			t.Fatalf("%s: a later error inherited the previous detail", l)
		}
	}
}

func TestOnlyRouteSentencesCarryStages(t *testing.T) {
	for _, l := range []locale{"en", "ko"} {
		for _, text := range []string{
			said(l, exampleErrors["dns"]) + " [R01]",
			said(l, exampleErrors["routes"]) + " [R05 IF4294967296]",
			said(l, exampleErrors["routes"]) + " [R16] extra",
			"other [R05 IF23]",
		} {
			if r := explain(text); r.engine != nil || r.retried || r.helper {
				t.Errorf("treated %q as a route failure", text)
			}
		}
	}
}
