package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every state that the window can show, reached with real engine events.
type example struct {
	name    string
	event   string // the last line of the engine, or what else led here
	session session
	now     time.Time
}

const exampleRequest = "12CD-3456-78EF · 192.168.49.212"

func exampleStats(phoneUs, active, pending, tcp, limit int, up, down uint64) string {
	return fmt.Sprintf(`{"v":1,"phoneUs":%d,"via":"mux","active":%d,"pending":%d,"dns":0,"limit":%d,"busy":0,"lanes":2,"iface":"zRelay","link":"","primary":false,"up":%d,"down":%d,"tcp":%d,"udp":%d,"udpShared":true}`,
		phoneUs, active, pending, limit, up, down, tcp, active-tcp)
}

// What the engine says after an error and while it goes on by itself. The
// names belong to the pictures.
var (
	exampleErrors = map[string]string{
		"denied":         "The phone blocked this computer. Unblock the matching IP and try again.",
		"data-limit":     "The phone's data limit was reached. Increase the limit and retry.",
		"cannot-approve": "Phone approval is unavailable. Restart sharing with All apps on.",
		"not-verified":   "Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
		"phone-update":   "Update zRelay on your phone to use signed Connect approval.",
		"routes":         "Check the phone’s Wi-Fi link and other VPN routes.",
		"dns":            "Could not set temporary DNS. Check VPN and DNS settings.",
		"adapter":        "Could not start the network adapter. Keep the files of the ZIP together and close other VPNs.",
		"no-permission":  "Administrator access is required for All apps.",
		"setup-failed":   "Could not start network routes. Check Wi-Fi and permissions, then retry.",
		"helper-stopped": "The network helper stopped. Retry and allow it again.",
		"cleanup":        "Could not confirm that network settings were restored. Check this laptop’s routes and DNS.",
		"lost-contact":   "Lost contact with the phone. Check Wi-Fi and retry.",
		"no-browser":     "No supported browser found in its default location. See manual setup on your phone.",
	}
	exampleLosses = map[string]string{
		"lost-phone":       "Lost contact with the phone. Trying again.",
		"lost-unconfirmed": "All apps needs the approved phone on this Wi-Fi.",
		"lost-approval":    "The phone’s approval ended. Allow this laptop on the phone again.",
		"lost-session":     "The phone started a new sharing session.",
		"lost-setup":       "Could not start network routes. Check Wi-Fi and permissions, then retry.",
		"lost-helper":      "Network helper stopped. Check Wi-Fi and retry.",
		"lost-silent":      "The network helper is not responding. Trying again.",
		"lost-cleanup":     "Could not confirm that network settings were restored. Check this laptop’s routes and DNS.",
	}
	exampleEnds = map[string]string{
		"already-running": "Connect is already running. Quit it first or check -autostart status.",
		"record-damaged":  "The paired phone record is damaged. Use -forget to clear it and pair again.",
		"cleanup-at-end":  "Could not verify network cleanup.",
	}
)

// said gives a listed sentence in the language of the window.
func said(l locale, sentence string) string {
	for _, r := range reasons {
		for _, w := range r.engine {
			if w.en == sentence {
				return l.say(w)
			}
		}
	}
	panic(sentence)
}

func examples(l locale) []example {
	start := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	var all []example
	type act struct {
		name string
		do   func(*session, time.Time)
	}
	// Each step is an event, a wait or something else that happens.
	add := func(name string, steps ...any) {
		s, now, last := session{phase: phaseIdle, since: start}, start, "start of the app"
		for _, step := range steps {
			switch v := step.(type) {
			case time.Duration:
				now = now.Add(v)
			case string:
				e, ok := event("@zrelay\t" + v)
				if !ok {
					panic(v)
				}
				s.event(e, now)
				last = strings.TrimSpace(strings.Replace(v, "\t", " ", 1))
			case act:
				v.do(&s, now)
				last = v.name
			}
		}
		all = append(all, example{name, last, s, now})
	}
	begin := act{"Connect", func(s *session, now time.Time) { s.begin(now) }}
	exit := func(how string) act {
		return act{"engine " + how, func(s *session, now time.Time) { s.end(how, now) }}
	}
	typed := func(code string) act {
		return act{"Pair", func(s *session, now time.Time) { s.code(code, now) }}
	}
	retry := act{"Retry", func(s *session, now time.Time) { s.retry(now) }}
	search, approve := "searching\t", "approval\t"+exampleRequest
	connect, tunnel := "connecting\t192.168.49.1", "tunnel\t192.168.49.1"
	stats := func(phoneMs, active, pending, tcp, limit int, up, down uint64) string {
		return "linkstats\t" + exampleStats(phoneMs*1000, active, pending, tcp, limit, up, down)
	}
	busy := []any{begin, search, approve, connect, tunnel, stats(15, 4, 0, 3, 512, 0, 0), 3 * time.Second, stats(13, 6, 0, 4, 512, 330_000, 3_600_000)}
	on := func(steps ...any) []any { return append(append([]any{}, busy...), steps...) }
	second := time.Second
	missed := stats(0, 6, 0, 4, 512, 330_000, 3_600_000)

	add("idle")
	add("searching", begin, search, 3*second)
	add("not-found", begin, search, 16*second)
	add("pairing", begin, "pairing\t")
	add("code-malformed", begin, "pairing\t", typed(""))
	add("code-other-phone", begin, "pairing\t", typed("0123456789AB"), "invalid\t")
	add("code-not-found", begin, "pairing\t", typed("0123456789AB"), search, 16*second)
	add("approval", begin, search, approve, 4*second)
	add("approval-again", on("disconnected\t"+said(l, exampleLosses["lost-approval"]), second, approve, 4*second)...)
	add("approval-unreadable", begin, search, "approval\tcode")
	add("permission", begin, search, approve, 4*second, connect, second)
	add("permission-waiting", begin, search, approve, 4*second, connect, 14*second)
	add("connecting", begin, search, connect)
	add("connected-first", begin, search, approve, connect, tunnel, second)
	add("connected", on(second)...)
	add("connected-long", on(3*time.Hour, stats(9, 128, 2, 90, 512, 0, 0), 3*second, stats(188, 128, 2, 90, 512, 298_000_000, 298_400_000))...)
	add("connected-quiet", begin, search, approve, connect, tunnel, stats(15, 0, 0, 0, 512, 0, 0), 3*second, stats(14, 1, 0, 0, 512, 300, 200))
	add("slow", on(3*second, stats(640, 6, 0, 4, 512, 340_000, 3_700_000))...)
	add("crowded", on(3*second, stats(18, 505, 40, 400, 512, 900_000, 9_000_000))...)
	add("one-miss", on(3*second, missed)...)
	add("silent", on(3*second, missed, 3*second, missed)...)
	add("no-status", on(12*second)...)

	for _, name := range sorted(exampleLosses) {
		add(name, on("disconnected\t"+said(l, exampleLosses[name]), 6*second)...)
	}
	lost := "disconnected\t" + said(l, exampleLosses["lost-phone"])
	for _, name := range sorted(exampleLosses) {
		add(name+"-long", on("disconnected\t"+said(l, exampleLosses[name]), 75*second)...)
	}
	add("lost-other", on("disconnected\t"+l.text("Something else is wrong.", "다른 문제가 있습니다."), 6*second)...)
	add("lost-other-long", on("disconnected\t"+l.text("Something else is wrong.", "다른 문제가 있습니다."), 75*second)...)
	add("lost-retry", on(lost, 75*second, retry, 2*second)...)
	add("lost-retry-long", on(lost, 75*second, retry, 25*second)...)
	add("lost-retry-answered", on(lost, 75*second, retry, 2*second, connect, second)...)
	add("lost-permission", on("disconnected\t"+said(l, exampleLosses["lost-approval"]), second, approve, 4*second, connect, second)...)
	add("first-lost", begin, search, lost, 4*second)
	add("first-lost-long", begin, search, lost, 25*second)

	for _, name := range sorted(exampleErrors) {
		add(name, begin, search, 2*second, "error\t"+said(l, exampleErrors[name]))
	}
	add("routes-retry", begin, search, approve, connect, 5*second, "error\t"+said(l, exampleErrors["routes"]), 25*second, retry, second, connect, second)
	add("data-limit-long", begin, search, 2*second, "error\t"+said(l, exampleErrors["data-limit"]), 25*second)
	add("error", begin, search, 2*second, "error\t"+l.text("The browser exited unexpectedly. Check permission to launch the browser.",
		"전용 브라우저가 바로 종료됐습니다. 브라우저 실행 권한을 확인하세요"))
	add("error-long", begin, search, "error\t"+"Get http://192.168.49.1:8787/"+longText())
	for _, name := range sorted(exampleEnds) {
		add(name, begin, "fatal\t"+said(l, exampleEnds[name]), exit(phaseFailed))
	}

	add("browser", begin, search, connect, "browser\t192.168.49.1", 95*second)
	add("browser-lost", begin, search, connect, "browser\t192.168.49.1", 95*second, "disconnected\t", 6*second)
	add("disconnecting", on(act{"Disconnect", func(s *session, now time.Time) { s.stop(now) }}, second)...)
	add("quitting", on(act{"Quit", func(s *session, now time.Time) { s.quitting = true; s.stop(now) }}, second)...)
	add("disconnecting-long", on(act{"Disconnect", func(s *session, now time.Time) { s.stop(now) }}, quitPatience)...)
	add("missing", begin, exit(phaseMissing))
	add("failed", begin, exit(phaseFailed))
	return all
}

func sorted(m map[string]string) []string {
	var names []string
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func longText() string {
	text := ""
	for i := 0; i < 60; i++ {
		text += fmt.Sprintf("segment%d ", i)
	}
	return text
}

// A sentence that the window explains has an example for each way in which it
// can be shown. The other tests look at the examples only.
func TestEveryReasonHasAnExample(t *testing.T) {
	for i := range reasons {
		r := &reasons[i]
		shown := func(all ...map[string]string) bool {
			for _, m := range all {
				for _, sentence := range m {
					if explained[sentence] == r {
						return true
					}
				}
			}
			return false
		}
		if r.title != (words{}) && !shown(exampleErrors, exampleEnds) || r.title == (words{}) && !shown(exampleLosses) {
			t.Errorf("no example for %q", r.engine[0].en)
		}
	}
	for _, l := range []locale{"en", "ko"} {
		seen := map[string]bool{}
		for _, e := range examples(l) {
			if seen[e.name] {
				t.Errorf("two examples are called %s", e.name)
			}
			seen[e.name] = true
		}
	}
}

// row is what a person sees of a state apart from the sentence below its
// title: the signs of the three places, with a name where something is wrong.
func row(name string, v view) string {
	sign := map[tone]string{unknown: "-", good: "+", attention: "!", broken: "x", waiting: "."}
	path := ""
	for _, h := range v.path {
		path += " " + sign[h.tone]
		if h.seen {
			path += h.word
		}
	}
	if !v.routed {
		path = ""
	}
	var buttons []string
	for _, b := range v.buttons {
		buttons = append(buttons, shown(b.label))
	}
	return strings.TrimSpace(strings.Join([]string{name, sign[v.tone] + " " + v.title, strings.TrimSpace(path), strings.Join(buttons, ", ")}, " | "))
}

func TestStateTable(t *testing.T) {
	want := strings.Split(strings.TrimSpace(stateTable), "\n")
	all := examples("en")
	for i, e := range all {
		if got := row(e.name, e.session.view("en", e.now)); i >= len(want) || got != want[i] {
			t.Errorf("after %q\n%s", e.event, got)
		}
	}
	if len(want) != len(all) {
		t.Errorf("%d rows for %d states", len(want), len(all))
	}
}

// Name, state, path from this laptop over the phone to the Internet, buttons.
const stateTable = `
idle | - Not connected |  | Connect
searching | . Looking for your phone |  | Cancel
not-found | ! Phone not found |  | Retry, Cancel, Pair another phone
pairing | . Pair your phone |  | Pair, Cancel
code-malformed | ! Check the code |  | Pair, Cancel
code-other-phone | ! Check the code |  | Pair, Cancel
code-not-found | ! Phone not found |  | Enter the code again, Cancel
approval | . Allow on your phone |  | Cancel
approval-again | . Allow on your phone |  | Cancel
approval-unreadable | ! Device code not available |  | Retry, Cancel
permission | . Allow zRelay-Connect |  | Cancel
permission-waiting | . Click the shield on the taskbar |  | Cancel
connecting | . Connecting |  | Cancel
connected-first | + Connected | + + - | Disconnect
connected | + Connected | + + + | Disconnect
connected-long | + Connected | + + + | Disconnect
connected-quiet | + Connected | + + - | Disconnect
slow | ! Slow | + ! + | Disconnect
crowded | ! Too many connections | + + ! | Disconnect
one-miss | + Connected | + + + | Disconnect
silent | x Phone is not replying | + x - | Disconnect
no-status | . Checking the connection | + . - | Disconnect
lost-approval | . Reconnecting | - !Not allowed - | Cancel
lost-cleanup | . Reconnecting | !Checking - - | Cancel
lost-helper | . Reconnecting | !Stopped - - | Cancel
lost-phone | . Reconnecting | - !No reply - | Cancel
lost-session | . Reconnecting | - !Restarted - | Cancel
lost-setup | . Reconnecting | !Not set up - - | Cancel
lost-silent | . Reconnecting | !No reply - - | Cancel
lost-unconfirmed | . Reconnecting | - !Not confirmed - | Cancel
lost-approval-long | . Reconnecting | - !Not allowed - | Retry, Cancel
lost-cleanup-long | . Reconnecting | !Checking - - | Retry, Cancel
lost-helper-long | . Reconnecting | !Stopped - - | Retry, Cancel
lost-phone-long | . Reconnecting | - !No reply - | Retry, Cancel
lost-session-long | . Reconnecting | - !Restarted - | Retry, Cancel
lost-setup-long | . Reconnecting | !Not set up - - | Retry, Cancel
lost-silent-long | . Reconnecting | !No reply - - | Retry, Cancel
lost-unconfirmed-long | . Reconnecting | - !Not confirmed - | Retry, Cancel
lost-other | . Reconnecting |  | Cancel
lost-other-long | . Reconnecting |  | Retry, Cancel
lost-retry | . Reconnecting |  | Cancel
lost-retry-long | . Reconnecting |  | Retry, Cancel
lost-retry-answered | . Reconnecting |  | Cancel
lost-permission | . Reconnecting |  | Cancel
first-lost | . Connecting | - !No reply - | Cancel
first-lost-long | . Connecting | - !No reply - | Retry, Cancel
adapter | x Network adapter did not start |  | Retry, Cancel
cannot-approve | x Phone cannot allow laptops now |  | Cancel
cleanup | x Network settings not confirmed |  | Retry, Cancel
data-limit | x Phone data limit reached |  | Cancel
denied | x Blocked on the phone |  | Retry, Cancel
dns | x DNS not set |  | Retry, Cancel
helper-stopped | x Connection stopped on this laptop |  | Retry, Cancel
lost-contact | x Phone connection lost |  | Retry, Cancel
no-browser | x No browser found |  | Retry, Cancel
no-permission | x Windows permission needed |  | Retry, Cancel
not-verified | x Approval not confirmed |  | Cancel
phone-update | x Phone app needs an update |  | Cancel
routes | x Network routes not set |  | Retry, Cancel
setup-failed | x Laptop setup did not finish |  | Retry, Cancel
routes-retry | . Connecting |  | Cancel
data-limit-long | x Phone data limit reached |  | Retry, Cancel
error | x Connection issue |  | Retry, Cancel
error-long | x Connection issue |  | Retry, Cancel
already-running | x Connect is already running |  | Retry
cleanup-at-end | x Network settings not confirmed |  | Retry
record-damaged | x Saved phone is unreadable |  | Pair again
browser | + Only the browser is connected | + + - | Disconnect
browser-lost | . Reconnecting |  | Cancel
disconnecting | . Disconnecting |  |
quitting | . Quitting |  |
disconnecting-long | x Network settings not confirmed |  | Quit zRelay
missing | x zRelay-Connect did not start |  | Retry
failed | x Connect stopped unexpectedly |  | Retry
`

// visible is every text that a person sees in the window, the tray and a
// notification.
func (s scene) visible(v view) []string {
	title, text := v.notice()
	all := []string{title, text, v.tip}
	for _, l := range s.labels {
		all = append(all, shown(strings.ReplaceAll(l.seen, newline, " ")))
	}
	for _, b := range v.buttons {
		all = append(all, shown(b.label))
	}
	return all
}

// These states are fine or change by themselves. The title says it all.
var withoutSentence = map[string]bool{"searching": true, "pairing": true, "connected-first": true, "connected": true, "connected-long": true,
	"connected-quiet": true, "one-miss": true, "silent": true, "no-status": true, "lost-approval": true, "lost-cleanup": true,
	"lost-helper": true, "lost-phone": true, "lost-session": true, "lost-setup": true, "lost-silent": true, "lost-unconfirmed": true,
	"lost-cleanup-long": true, "lost-helper-long": true, "lost-setup-long": true, "lost-silent-long": true, "lost-retry": true,
	"lost-retry-answered": true, "lost-permission": true, "first-lost": true, "routes-retry": true, "record-damaged": true, "browser-lost": true,
	"disconnecting": true, "quitting": true}

// A person reads what to do, once, and nothing else.
func TestNothingToSpare(t *testing.T) {
	for _, l := range []locale{"en", "ko"} {
		size := map[[2]int]string{}
		for _, e := range examples(l) {
			v := e.session.view(l, e.now)
			s := arrange(l, v, wideText(1), 1)
			name := e.name + " " + string(l)
			if withoutSentence[e.name] != (v.note == "") {
				t.Errorf("%s: the sentence is %q", name, v.note)
			}
			ours := v.note != e.session.detail // The engine has its own way to write.
			for _, text := range s.visible(v) {
				if ours && strings.ContainsAny(text, "·|…") || strings.Contains(text, " / ") || strings.Contains(text, " – ") {
					t.Errorf("%s: %q joins two facts", name, text)
				}
			}
			if ours && len(strings.FieldsFunc(v.note, func(r rune) bool { return r == '.' })) > 1 {
				t.Errorf("%s: more than one sentence: %q", name, v.note)
			}
			if strings.HasSuffix(v.title, ".") || strings.Contains(v.note, v.title) {
				t.Errorf("%s: %q says %q again", name, v.note, v.title)
			}
			if title, text := v.notice(); v.call != "" && text == "" || title == text {
				t.Errorf("%s: a notification says %q and %q", name, title, text)
			}
			for _, b := range v.buttons {
				if b.primary && (b.action == actStop || b.action == actOther) {
					t.Errorf("%s: %q is not the main action", name, b.label)
				}
			}
			// The path says something, or it is not there. A place has its word
			// on screen only if the title does not say what is wrong, and
			// always for a screen reader.
			marked := 0
			for i, h := range v.path {
				hop := s.labels[labelHops+i]
				if (hop.text != "") != v.routed {
					t.Errorf("%s: place %d says %q", name, i, hop.text)
				}
				wrong := h.tone == attention || h.tone == broken
				if (hop.seen != "") != (wrong && e.session.phase == phaseLost) || !strings.HasSuffix(hop.text, hop.seen) || v.routed && (h.word == "" || hop.text == h.word) {
					t.Errorf("%s: place %d shows %q and says %q", name, i, hop.seen, hop.text)
				}
				if wrong {
					marked++
				}
			}
			if up := e.session.phase == phaseTunnel || e.session.phase == phaseBrowser; marked > 1 || v.routed != (up || marked == 1) {
				t.Errorf("%s: a path with %d marks", name, marked)
			}
			if reply := s.labels[labelReply]; reply.seen != v.reply || v.reply != "" && (!v.routed || !strings.HasSuffix(reply.text, " "+v.reply)) {
				t.Errorf("%s: the response time is %q and says %q", name, reply.seen, reply.text)
			}
			size[[2]int{s.w, s.h}] = name
		}
		if len(size) != 1 {
			t.Errorf("the window has %d sizes: %v", len(size), size)
		}
	}
}

// What stays on screen stays in its place while values and states change.
func TestNothingJumps(t *testing.T) {
	places := map[int]rect{}
	for _, e := range examples("en") {
		v := e.session.view("en", e.now)
		for i, l := range arrange("en", v, wideText(1), 1).labels {
			if i == labelTitle || i == labelNote {
				l.x, l.w, l.h = 0, 0, 0 // They grow to the right and down, and a symbol can come first.
			}
			if l.text == "" {
				continue
			}
			if before, ok := places[i]; ok && before != l.rect {
				t.Errorf("%s: label %d moves from %v to %v", e.name, i, before, l.rect)
			}
			places[i] = l.rect
		}
	}
}
