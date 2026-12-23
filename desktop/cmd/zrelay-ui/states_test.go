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
	retry := act{"Retry now", func(s *session, now time.Time) { s.retry(now) }}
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
		if r.title != (words{}) && !shown(exampleErrors, exampleEnds) || r.again != (words{}) && !shown(exampleLosses) {
			t.Errorf("no example for %q", r.engine[0].en)
		}
		if r.title == (words{}) && r.again == (words{}) {
			t.Errorf("%q explains nothing", r.engine[0].en)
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
// title.
func row(name string, v view) string {
	sign := map[tone]string{unknown: "-", good: "+", attention: "!", broken: "x", waiting: "."}
	cells := []string{name, sign[v.tone] + " " + v.title}
	for _, h := range v.path {
		cells = append(cells, sign[h.tone]+" "+h.word)
	}
	var buttons []string
	for _, b := range v.buttons {
		buttons = append(buttons, shown(b.label))
	}
	return strings.TrimSpace(strings.Join(append(cells, strings.Join(buttons, ", ")), " | "))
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

// Name, state, this laptop, phone, Internet, buttons.
const stateTable = `
idle | - Not connected | - Ready | - Not connected | - Not checked | Connect
searching | . Looking for your phone… | - Ready | . Looking | - Not checked | Cancel
not-found | ! Phone not found | - Ready | ! Not found | - Not checked | Retry now, Cancel, Pair another phone
pairing | . Pair your phone | - Ready | . Waiting for the code | - Not checked | Pair, Cancel
code-malformed | ! Check the code | - Ready | . Waiting for the code | - Not checked | Pair, Cancel
code-other-phone | ! Check the code | - Ready | ! Code does not match | - Not checked | Pair, Cancel
code-not-found | ! Phone not found | - Ready | ! Not found | - Not checked | Enter the code again, Cancel
approval | . Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Cancel
approval-again | . Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Cancel
approval-unreadable | ! Allow on your phone | + On the phone’s Wi-Fi | . Waiting for approval | - Not checked | Retry, Cancel
permission | . Connecting… | . Waiting for permission | + Allowed | - Not checked | Cancel
permission-waiting | . Connecting… | . Waiting for permission | + Allowed | - Not checked | Cancel
connecting | . Connecting… | . Setting up | + Found | - Not checked | Cancel
connected-first | + Connected · All apps | + All apps | . Waiting for a reply | - Not checked | Disconnect
connected | + Connected · All apps | + All apps | + Connected | + In use | Disconnect
connected-long | + Connected · All apps | + All apps | + Connected | + In use | Disconnect
connected-quiet | + Connected · All apps | + All apps | + Connected | - Not checked | Disconnect
slow | ! Connected · Slow | + All apps | ! Slow | + In use | Disconnect
crowded | ! Connected · Crowded | + All apps | + Connected | ! Near the limit | Disconnect
one-miss | + Connected · All apps | + All apps | ! Timed out | + In use | Disconnect
silent | x Phone is not replying | + All apps | x Not replying · last reply 6 s ago | - Not checked | Disconnect
no-status | . Checking the connection… | + All apps | . Checking · last reply 12 s ago | - Not checked | Disconnect
lost-approval | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-cleanup | . Reconnecting… | ! Check needed | . Reconnecting | - Not checked | Cancel
lost-helper | . Reconnecting… | ! Stopped | . Reconnecting | - Not checked | Cancel
lost-phone | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-session | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-setup | . Reconnecting… | ! Not set up | . Reconnecting | - Not checked | Cancel
lost-silent | . Reconnecting… | ! No reply | . Reconnecting | - Not checked | Cancel
lost-unconfirmed | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-approval-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-cleanup-long | . Reconnecting… | ! Check needed | . Reconnecting | - Not checked | Retry now, Cancel
lost-helper-long | . Reconnecting… | ! Stopped | . Reconnecting | - Not checked | Retry now, Cancel
lost-phone-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-session-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-setup-long | . Reconnecting… | ! Not set up | . Reconnecting | - Not checked | Retry now, Cancel
lost-silent-long | . Reconnecting… | ! No reply | . Reconnecting | - Not checked | Retry now, Cancel
lost-unconfirmed-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-other | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-other-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-retry | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
lost-retry-long | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Retry now, Cancel
lost-retry-answered | . Reconnecting… | . Setting up | + Found | - Not checked | Cancel
lost-permission | . Reconnecting… | . Setting up | + Found | - Not checked | Cancel
first-lost | . Trying again… | - Ready | . Trying again | - Not checked | Cancel
first-lost-long | . Trying again… | - Ready | . Trying again | - Not checked | Retry now, Cancel
adapter | x Network adapter did not start | x No adapter | - Not connected | - Not checked | Retry now, Cancel
cannot-approve | x Phone cannot allow laptops now | - Ready | x No approval | - Not checked | Cancel
cleanup | x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Retry, Cancel
data-limit | x Phone data limit reached | - Ready | x Limit reached | - Not checked | Cancel
denied | x Blocked on the phone | - Ready | x Blocked | - Not checked | Retry, Cancel
dns | x DNS not set | x No DNS | - Not connected | - Not checked | Retry now, Cancel
helper-stopped | x Connection stopped on this laptop | x Stopped | - Not connected | - Not checked | Retry, Cancel
lost-contact | x Phone connection lost | - Ready | x No reply | - Not checked | Retry, Cancel
no-browser | x No browser found | x No Chrome or Edge | - Not connected | - Not checked | Retry, Cancel
no-permission | x Windows permission needed | x No permission | - Not connected | - Not checked | Retry, Cancel
not-verified | x Approval not confirmed | - Ready | x Not confirmed | - Not checked | Cancel
phone-update | x Phone app needs an update | - Ready | x Update needed | - Not checked | Cancel
routes | x Network routes not set | x Not set up | - Not connected | - Not checked | Retry now, Cancel
setup-failed | x Laptop setup did not finish | x Not set up | - Not connected | - Not checked | Retry, Cancel
routes-retry | . Connecting… | . Setting up | + Found | - Not checked | Cancel
data-limit-long | x Phone data limit reached | - Ready | x Limit reached | - Not checked | Retry now, Cancel
error | x Connection issue | x Not connected | - Not connected | - Not checked | Retry, Cancel
error-long | x Connection issue | x Not connected | - Not connected | - Not checked | Retry, Cancel
already-running | x Connect is already running | x In use elsewhere | - Not connected | - Not checked | Retry
cleanup-at-end | x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Retry
record-damaged | x Saved phone is unreadable | x Pairing needed | - Not connected | - Not checked | Pair again
browser | + Connected · Browser only | + Separate browser window | + Browser only | - Not checked | Disconnect
browser-lost | . Reconnecting… | - Ready | . Reconnecting | - Not checked | Cancel
disconnecting | . Disconnecting… | . Restoring settings | - Not connected | - Not checked |
quitting | . Quitting… | . Restoring settings | - Not connected | - Not checked |
disconnecting-long | x Network settings not confirmed | x Check needed | - Not connected | - Not checked | Close window
missing | x zRelay-Connect did not start | x Not started | - Not connected | - Not checked | Retry
failed | x Connect stopped unexpectedly | x Stopped | - Not connected | - Not checked | Retry
`
