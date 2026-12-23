package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

var noon = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

// drive sends events without waiting between them.
func drive(events ...status) session {
	s := session{}
	s.begin(noon)
	for _, e := range events {
		s.event(e, noon)
	}
	return s
}

func at(seconds float64) time.Time {
	return noon.Add(time.Duration(seconds * float64(time.Second)))
}

func (s *session) counters(t *testing.T, seconds float64, phoneUs, active, pending, tcp int, up, down uint64) {
	t.Helper()
	e, ok := event("@zrelay\tlinkstats\t" + exampleStats(phoneUs, active, pending, tcp, 512, up, down))
	if !ok {
		t.Fatal("statistics rejected")
	}
	s.event(e, at(seconds))
}

func TestSearch(t *testing.T) {
	s := drive(status{phaseSearching, ""})
	if v := s.view("en", at(14)); v.title != "Looking for your phone…" || v.offers(actRetry) || v.call != "" {
		t.Fatalf("too early: %+v", v)
	}
	v := s.view("en", at(15))
	if v.title != "Phone not found" || !v.offers(actRetry) || !v.offers(actOther) || !v.offers(actStop) || v.path[hopPhone].tone != attention {
		t.Fatalf("got %+v", v)
	}
	s.retry(at(20))
	if v := s.view("en", at(21)); v.title != "Looking for your phone…" {
		t.Fatal("a retry searches again")
	}
	// After a new code the way back is the code, not another phone. The engine
	// still looks for the phone of the code that it has.
	s = drive(status{phasePairing, ""})
	s.code("0123456789AB", noon)
	s.event(status{phaseSearching, ""}, noon)
	if v := s.view("en", at(15)); !strings.Contains(v.note, "code") || v.offers(actOther) {
		t.Fatalf("got %+v", v)
	}
	s.event(status{phaseInvalid, ""}, at(16))
	if v := s.view("en", at(16)); !v.entry || !strings.Contains(v.note, "different code") {
		t.Fatalf("got %+v", v)
	}
	// Once the phone has answered, its code is known.
	for _, answer := range []string{phaseApproval, phaseConnecting, phaseLost, phaseError} {
		s = drive(status{phasePairing, ""})
		s.code("0123456789AB", noon)
		s.event(status{answer, ""}, noon)
		s.retry(noon)
		s.lost = time.Time{}
		if v := s.view("en", at(15)); !v.offers(actOther) || strings.Contains(v.note, "code") {
			t.Fatalf("after %s: %+v", answer, v)
		}
	}
	s = drive(status{phasePairing, ""})
	s.code("", at(17))
	if v := s.view("en", at(17)); !v.entry || !strings.Contains(v.note, "12 characters") {
		t.Fatalf("got %+v", v)
	}
}

func TestApproval(t *testing.T) {
	s := drive(status{phaseSearching, ""}, status{phaseApproval, exampleRequest})
	v := s.view("en", noon)
	if v.request.code != "12CD-3456-78EF" || v.request.address != "192.168.49.212" || !strings.Contains(v.note, "both values match. Windows then asks") || v.buttons[0].primary {
		t.Fatalf("got %+v", v)
	}
	// Values that cannot be shown must not lead to an approval.
	s = drive(status{phaseSearching, ""}, status{phaseApproval, "12CD-3456-78EF · your laptop"})
	v = s.view("en", noon)
	if v.request.code != "" || !strings.Contains(v.note, "Do not allow") || !v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
}

// Windows asks on the first connection of a run, after another phone was
// paired and after the engine lost its permission. The window announces a
// prompt then and at no other time.
func TestPermission(t *testing.T) {
	phone, request := status{phaseConnecting, "192.168.49.1"}, status{phaseApproval, exampleRequest}
	tunnel, search := status{phaseTunnel, "192.168.49.1"}, status{phaseSearching, ""}
	browser, ended := status{phaseBrowser, "192.168.49.1"}, status{phaseLost, ""}
	lost := func(name string) status { return status{phaseLost, exampleLosses[name]} }
	failed := func(name string) status { return status{phaseError, exampleErrors[name]} }
	up := []status{search, request, phone, tunnel}
	type trial struct {
		name   string
		want   prompt
		events []status
	}
	trials := []trial{
		{"a browser may be all there is", promptMaybe, []status{search, phone}},
		{"first connection", promptAhead, []status{search, request, phone}},
		{"the link is lost while the prompt is open", promptAhead, []status{search, request, phone, lost("lost-phone"), phone}},
		{"sharing starts again while the prompt is open", promptAhead, []status{search, request, phone, lost("lost-session"), request, phone}},
		{"after a loss and a retry", promptNone, append(up, lost("lost-phone"), search, phone)},
		{"the phone allows this laptop again", promptNone, append(up, lost("lost-approval"), request, phone)},
		{"the phone allows a new sharing session", promptNone, append(up, lost("lost-session"), request, phone)},
		{"after the phone reached its limit", promptNone, append(up, lost("lost-phone"), failed("data-limit"), request, phone)},
		{"after the phone blocked this laptop", promptNone, append(up, lost("lost-phone"), failed("denied"), search, phone)},
		{"after a problem that goes away by itself", promptNone, append(up, failed("routes"), request, phone)},
		{"the helper is gone", promptAhead, append(up, lost("lost-phone"), failed("helper-stopped"), search, phone)},
		{"the helper is gone and the phone asks", promptAhead, append(up, failed("helper-stopped"), search, request, phone)},
		{"the prompt was refused", promptAhead, append(up, failed("helper-stopped"), search, phone, failed("no-permission"), search, phone)},
		{"cleanup not confirmed", promptAhead, append(up, failed("cleanup"), search, phone)},
		{"an error that is not listed", promptNone, append(up, status{phaseError, "Something else"}, search, phone)},
		{"another phone", promptMaybe, append(up, ended, status{phasePairing, ""}, search, phone)},
		{"after a browser", promptMaybe, []status{search, phone, browser, ended, phone}},
		{"the helper waits during a browser session", promptNone, append(up, lost("lost-session"), phone, browser, ended, request, phone)},
		{"the helper ends during a browser session", promptAhead, append(up, lost("lost-session"), phone, browser, ended, failed("helper-stopped"), search, phone)},
	}
	// What only an engine with the permission can say on the first attempt.
	for _, name := range []string{"lost-approval", "lost-setup", "lost-helper", "lost-silent", "lost-cleanup"} {
		trials = append(trials, trial{name, promptNone, []status{search, request, phone, lost(name), search, phone}})
	}
	for name, want := range map[string]prompt{"routes": promptNone, "dns": promptNone, "adapter": promptNone,
		"no-permission": promptAhead, "setup-failed": promptAhead, "helper-stopped": promptAhead, "cleanup": promptAhead} {
		trials = append(trials, trial{name, want, []status{search, request, phone, failed(name), search, phone}})
	}
	// The engine tries again by itself as long as it has the permission. The
	// same reason as an error means that it has to ask again.
	for _, reason := range []string{exampleErrors["lost-contact"], exampleLosses["lost-phone"], exampleLosses["lost-session"], exampleLosses["lost-approval"], exampleLosses["lost-helper"]} {
		trials = append(trials, trial{"given up: " + reason, promptAhead, append(up, status{phaseError, reason}, search, phone)})
	}
	for _, c := range trials {
		s := drive(c.events...)
		if s.prompt != c.want {
			t.Errorf("%s: got %d, want %d", c.name, s.prompt, c.want)
		}
		for _, l := range []locale{"en", "ko"} {
			first, later := s.view(l, noon), s.view(l, at(10))
			if c.want == promptNone {
				if strings.Contains(first.note+later.note+first.path[hopLaptop].word, "Windows") || first.step != 0 || later.call != "" ||
					!strings.Contains(first.note, l.text("Setting up the network on this laptop", "이 노트북의 네트워크를 설정하고 있습니다")) || later.note != first.note {
					t.Errorf("%s: %q, %q", c.name, first.note, later.note)
				}
				continue
			}
			asks := l.text("in the Windows prompt", "권한 창에서")
			if c.want == promptMaybe {
				asks = l.text("If Windows asks", "권한을 물으면")
			}
			covers := l.text("This also covers reconnecting to this phone until you disconnect.", "연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다.")
			if !strings.Contains(first.note, asks) || !strings.Contains(first.note, covers) || first.step != 3 || !strings.Contains(later.note, covers) {
				t.Errorf("%s: %q, %q", c.name, first.note, later.note)
			}
			// The shield flashes only for a prompt that is really there.
			if got := strings.Contains(later.note, l.text("shield on the taskbar", "작업 표시줄에서 깜박이는 방패")); got != (c.want == promptAhead) || got != (later.call != "") {
				t.Errorf("%s: after a while %q, %q", c.name, later.note, later.call)
			}
		}
		// The next request of the phone says the same.
		s.event(request, noon)
		if got := strings.Contains(s.view("en", noon).note, "Windows"); got != (c.want != promptNone) {
			t.Errorf("%s: the approval says %q", c.name, s.view("en", noon).note)
		}
	}
}

func TestReadings(t *testing.T) {
	s := drive(status{phaseTunnel, "192.168.49.1"})
	v := s.view("en", at(1))
	if v.tone != good || v.path[hopPhone].tone != waiting || v.path[hopLaptop].value != dash || v.path[hopPhone].value != dash || v.path[hopInternet].value != dash {
		t.Fatalf("nothing is measured yet: %+v", v.path)
	}
	s.counters(t, 3, 12600, 4, 1, 3, 1000, 5000)
	v = s.view("en", at(3))
	if v.path[hopPhone].value != "13 ms" || v.path[hopLaptop].value != dash || v.path[hopInternet] != (hop{unknown, "Internet", "Not checked", "4 connections"}) {
		t.Fatalf("one sample has no rate: %+v", v.path)
	}
	s.counters(t, 6, 12600, 1, 0, 1, 4000, 305000)
	v = s.view("en", at(6))
	if v.path[hopLaptop].value != "↓ 100 KB/s   ↑ 1.0 KB/s" || v.path[hopInternet] != (hop{good, "Internet", "In use", "1 connection"}) || v.tip != "zRelay · Connected · All apps · 13 ms" {
		t.Fatalf("got %+v %q", v.path, v.tip)
	}
	// No change is a known zero, not a dash. Old traffic proves nothing.
	for i := 1; i <= 11; i++ {
		s.counters(t, float64(6+3*i), 12600, 1, 0, 1, 4000, 305000)
	}
	v = s.view("en", at(39))
	if v.path[hopLaptop].value != "↓ 0 B/s   ↑ 0 B/s" || v.path[hopInternet].tone != unknown {
		t.Fatalf("got %+v", v.path)
	}
	// Bytes without an open connection say nothing about the Internet.
	s = drive(status{phaseTunnel, ""})
	s.counters(t, 0, 9000, 2, 2, 2, 0, 0)
	s.counters(t, 3, 9000, 2, 2, 2, 0, 9_000_000)
	if v = s.view("en", at(3)); v.path[hopInternet].tone != unknown {
		t.Fatal("opening connections are no Internet")
	}
	// Counters of a new tunnel start again.
	s.counters(t, 6, 9000, 2, 0, 2, 0, 0)
	if v = s.view("en", at(6)); v.path[hopLaptop].value != dash {
		t.Fatalf("got %q", v.path[hopLaptop].value)
	}
}

func TestSlowAndSilent(t *testing.T) {
	s := drive(status{phaseTunnel, ""})
	s.counters(t, 0, 199_000, 1, 0, 1, 0, 0)
	if v := s.view("en", noon); v.tone != good {
		t.Fatal("199 ms is not slow")
	}
	s.counters(t, 3, 200_000, 1, 0, 1, 0, 0)
	if v := s.view("en", at(3)); v.title != "Connected · Slow" || v.tone != attention {
		t.Fatalf("got %+v", v)
	}
	s.counters(t, 6, 0, 1, 0, 1, 0, 0)
	if v := s.view("en", at(6)); v.tone != good || v.path[hopPhone].word != "Timed out" || v.path[hopPhone].value != dash {
		t.Fatalf("one miss is a reading: %+v", v.path)
	}
	// The engine gives up after four misses in a row and reconnects by itself.
	s.counters(t, 9, 0, 1, 0, 1, 0, 0)
	v := s.view("en", at(9))
	if v.title != "Phone is not replying" || v.path[hopPhone].tone != broken || v.path[hopPhone].word != "Not replying · last reply 6 s ago" || v.path[hopLaptop].value != dash || v.offers(actRetry) || v.call != "" {
		t.Fatalf("got %+v", v)
	}
	s.counters(t, 12, 12_000, 1, 0, 1, 0, 0)
	if v := s.view("en", at(20)); v.tone != good || v.path[hopPhone].value != "12 ms" {
		t.Fatalf("got %+v", v)
	}
	if v := s.view("en", at(21)); v.title != "Checking the connection…" || v.path[hopPhone].word != "Checking · last reply 9 s ago" || v.path[hopPhone].value != dash || v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
	// No statistics at all, not even one.
	s = drive(status{phaseTunnel, ""})
	if v := s.view("en", at(9)); v.title != "Checking the connection…" || v.path[hopPhone].word != "Checking" {
		t.Fatalf("got %+v", v)
	}
}

func TestLostConnection(t *testing.T) {
	lost := status{phaseLost, exampleLosses["lost-phone"]}
	phone, tunnel := status{phaseConnecting, ""}, status{phaseTunnel, ""}
	s := drive(status{phaseApproval, exampleRequest}, phone, tunnel)
	s.event(lost, at(60))
	v := s.view("en", at(60))
	if v.title != "Reconnecting…" || v.since != "0:00" || !strings.Contains(v.note, "connects by itself") || v.offers(actRetry) || !v.offers(actStop) || v.call != "" {
		t.Fatalf("got %+v", v)
	}
	if v = s.view("en", at(79)); v.offers(actRetry) {
		t.Fatal("the engine needs no help yet")
	}
	v = s.view("en", at(80))
	if !v.offers(actRetry) || v.buttons[0].label != "&Retry now" || !strings.Contains(v.note, "does not answer. Check that it is near") || v.call == "" {
		t.Fatalf("a long outage needs a way out: %+v", v)
	}
	// The command shows that it arrived, and the clock of the loss goes on.
	s.retry(at(81))
	if v = s.view("en", at(82)); v.title != "Reconnecting…" || v.since != "0:22" || v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
	if v = s.view("en", at(101)); !v.offers(actRetry) || !strings.Contains(v.note, "Check that the phone is near") {
		t.Fatalf("still nothing after a retry: %+v", v)
	}
	// An error or a request on the way does not hide how long it has been.
	s.event(status{phaseError, exampleErrors["data-limit"]}, at(110))
	s.event(status{phaseApproval, exampleRequest}, at(120))
	s.event(status{phaseSearching, ""}, at(124))
	s.event(phone, at(125))
	if v = s.view("en", at(126)); v.title != "Reconnecting…" || v.since != "1:06" || v.path[hopPhone].word != "Found" || v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
	s.event(tunnel, at(127))
	s.event(lost, at(200))
	if v = s.view("en", at(203)); v.since != "0:03" {
		t.Fatalf("a new loss has its own clock, got %q", v.since)
	}
	// The engine connects again without a word before.
	for _, before := range []status{lost, {phaseError, exampleErrors["routes"]}, {phaseError, exampleErrors["data-limit"]}, {phaseApproval, exampleRequest}} {
		s = drive(status{phaseApproval, exampleRequest}, phone, tunnel, before, tunnel)
		if v = s.view("en", at(1)); v.title != "Connected · All apps" || v.clock != "0:01" || !v.offers(actStop) || s.prompt != promptNone {
			t.Fatalf("after %v: %+v", before, v)
		}
	}
	// Another phone has nothing to do with the loss.
	s = drive(phone, tunnel, status{phaseLost, ""}, status{phasePairing, ""}, status{phaseSearching, ""})
	if v = s.view("en", at(1)); v.title != "Looking for your phone…" || v.since != "" {
		t.Fatalf("got %+v", v)
	}
	// The phone answers and still does not let this laptop in.
	s = drive(tunnel, status{phaseLost, exampleLosses["lost-unconfirmed"]})
	if v = s.view("en", at(20)); !strings.Contains(v.note, "Stop sharing on it") {
		t.Fatalf("got %+v", v)
	}
	// Retry of a first connection. The permission is there, so no step is ahead.
	s = drive(status{phaseApproval, exampleRequest}, phone, status{phaseError, exampleErrors["routes"]})
	s.retry(at(30))
	if v = s.view("en", at(31)); v.title != "Looking for your phone…" || v.step != 0 {
		t.Fatalf("got %+v", v)
	}
	s.event(phone, at(32))
	if v = s.view("en", at(33)); v.title != "Connecting…" || v.step != 0 || v.path[hopLaptop].word != "Setting up" {
		t.Fatalf("got %+v", v)
	}
	// Browser mode opens a new window.
	s = drive(status{phaseBrowser, ""}, status{phaseLost, ""})
	if v = s.view("en", at(1)); !strings.Contains(v.note, "new browser window") {
		t.Fatalf("got %q", v.note)
	}
	// A phone that never connected is no lost connection.
	s = drive(status{phaseSearching, ""}, lost)
	if v = s.view("en", at(1)); v.title != "Trying again…" || v.since != "" {
		t.Fatalf("got %+v", v)
	}
	// Words that are not listed reach the person as they are.
	s = drive(tunnel, status{phaseLost, "The moon is in the way."})
	if v = s.view("en", at(30)); v.note != "The moon is in the way." || !v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
}

// Some errors end by themselves after a change on the phone. The others wait
// for Retry.
func TestErrors(t *testing.T) {
	for name, sentence := range exampleErrors {
		s := drive(status{phaseSearching, ""}, status{phaseError, sentence})
		first, later := s.view("en", at(19)), s.view("en", at(20))
		alone, laptop := false, false
		switch name {
		case "routes", "dns", "adapter":
			alone, laptop = true, true // Retry helps right after a change here.
		case "data-limit", "cannot-approve", "not-verified", "phone-update":
			alone = true
		}
		if first.offers(actRetry) == (alone && !laptop) || !later.offers(actRetry) || (later.buttons[0].label == "&Retry now") != alone || !first.offers(actStop) {
			t.Errorf("%s: %v, then %v", name, first.buttons, later.buttons)
		}
		// The engine may call the same thing a loss.
		s = drive(status{phaseSearching, ""}, status{phaseLost, sentence})
		if alone && !reflect.DeepEqual(s.view("en", at(19)), first) {
			t.Errorf("%s as a loss: %+v", name, s.view("en", at(19)))
		}
		if first.tone != broken || first.call == "" || first.title == "Connection issue" {
			t.Errorf("%s: %+v", name, first)
		}
	}
	// The engine names a reason once. A second one does not start the wait again.
	s := drive(status{phaseLost, exampleLosses["lost-phone"]})
	s.event(status{phaseError, exampleErrors["data-limit"]}, at(15))
	if v := s.view("en", at(20)); !v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
	s = drive(status{phaseLost, exampleLosses["lost-phone"]})
	s.event(status{phaseConnecting, ""}, at(15))
	s.event(status{phaseLost, exampleLosses["lost-phone"]}, at(16))
	if v := s.view("en", at(20)); !v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
	s = drive(status{phaseError, exampleErrors["data-limit"]})
	s.event(status{phaseLost, exampleLosses["lost-phone"]}, at(15))
	if v := s.view("en", at(20)); !v.offers(actRetry) {
		t.Fatalf("got %+v", v)
	}
}

// Whatever reason the engine gives, the window shows it: in its own words or
// explained, at once and as long as it is the last one, and not cut off.
func TestEveryReasonIsVisible(t *testing.T) {
	type said struct {
		sentence words
		listed   *reason
	}
	all := []said{{words{"The moon is in the way of the phone.", "달이 휴대폰을 가리고 있습니다."}, nil}}
	for _, file := range []string{"os_browser.go", "login.go", "main.go"} {
		for _, w := range sentences(t, filepath.Join("..", "..", file), false) {
			all = append(all, said{w, explained[w.en]})
		}
	}
	for i := range reasons {
		for _, w := range reasons[i].engine {
			all = append(all, said{w, &reasons[i]})
		}
	}
	for _, l := range []locale{"en", "ko"} {
		for _, state := range []string{phaseLost, phaseError} {
			for _, before := range [][]status{{{phaseSearching, ""}}, {{phaseTunnel, ""}}, {{phaseBrowser, ""}}, {{phaseLost, "x"}}, {{phaseError, "x"}}} {
				shown := map[string]*reason{}
				for _, c := range all {
					s := drive(before...)
					sentence := event1(t, state, l.say(c.sentence))
					s.event(sentence, noon)
					for _, seconds := range []float64{0, 19, 20, 3600} {
						v := s.view(l, at(seconds))
						note := strings.Join(strings.Split(arrange(v, wideText(1), 1).labels[labelNote].text, newline), " ")
						if note != v.note {
							t.Errorf("%s %s after %v s: %q is cut off", l, state, seconds, v.note)
						}
						if c.listed == nil || c.listed.title == (words{}) && state == phaseError || c.listed.again == (words{}) && state == phaseLost && !c.listed.retried {
							if v.note != sentence.detail {
								t.Errorf("%s %s after %v s: %q became %q", l, state, seconds, sentence.detail, v.note)
							}
							continue
						}
						if other := shown[v.title+v.note]; other != nil && other != c.listed {
							t.Errorf("%s %s after %v s: %q looks like %q", l, state, seconds, c.listed.engine[0].en, other.engine[0].en)
						}
						shown[v.title+v.note] = c.listed
						ours := false
						for _, w := range []words{c.listed.note, c.listed.again, c.listed.late} {
							ours = ours || w != (words{}) && v.note == l.say(w)
						}
						if !ours {
							t.Errorf("%s %s after %v s: %q does not explain %q", l, state, seconds, v.note, sentence.detail)
						}
					}
				}
			}
		}
	}
}

// event1 passes a detail through the protocol.
func event1(t *testing.T, state, detail string) status {
	t.Helper()
	e, ok := event("@zrelay\t" + state + "\t" + detail)
	if !ok {
		t.Fatalf("%q was dropped", detail)
	}
	return e
}

func TestEnd(t *testing.T) {
	s := drive(status{phaseTunnel, ""})
	s.stop(noon)
	s.event(status{phaseLost, ""}, noon)
	if v := s.view("en", noon); v.title != "Disconnecting…" || len(v.buttons) != 0 {
		t.Fatalf("got %+v", v)
	}
	if s.end(phaseExited, noon) || s.phase != phaseIdle || s.running {
		t.Fatalf("got %+v", s)
	}
	s = drive(status{phaseTunnel, ""})
	s.quitting = true
	s.stop(noon)
	if v := s.view("en", noon); v.title != "Quitting…" {
		t.Fatalf("got %+v", v)
	}
	if !s.end(phaseExited, noon) {
		t.Fatal("the window closes with the engine")
	}
	// Quit and Disconnect also work before the engine has started.
	for _, quit := range []bool{true, false} {
		s = drive()
		s.quitting = quit
		s.stop(noon)
		if s.end(phaseMissing, noon) != quit || s.phase != phaseIdle {
			t.Fatalf("got %+v", s)
		}
	}
	s = drive()
	if s.end(phaseMissing, noon) || s.view("en", noon).title != "zRelay-Connect did not start" {
		t.Fatalf("got %+v", s)
	}
	// A failed cleanup stays visible, even when the app was told to quit.
	s = drive(status{phaseTunnel, ""})
	s.quitting = true
	s.stop(noon)
	s.event(status{phaseFatal, "Could not verify network cleanup."}, noon)
	s.event(status{phaseLost, ""}, noon)
	if len(s.view("en", noon).buttons) != 0 || !s.ending() {
		t.Fatal("an engine that is ending takes no command")
	}
	if s.end(phaseFailed, noon) || s.view("en", noon).title != "Network settings not confirmed" || !s.view("en", noon).offers(actRetry) {
		t.Fatalf("got %+v", s)
	}
	s = drive(status{phaseTunnel, ""})
	if s.end(phaseFailed, noon); s.view("en", noon).title != "Connect stopped unexpectedly" {
		t.Fatalf("got %+v", s)
	}
	// Nobody confirmed the cleanup.
	s = drive(status{phaseTunnel, ""})
	s.quitting = true
	s.stop(noon)
	if s.end(phaseFailed, noon) || s.phase != phaseFailed {
		t.Fatalf("got %+v", s)
	}
	// An engine that ends without being asked has failed too.
	s = drive(status{phaseTunnel, ""})
	s.quitting = true
	if s.end(phaseExited, noon) || s.phase != phaseFailed {
		t.Fatalf("got %+v", s)
	}
}

// An engine that takes too long to end is no reason to say nothing, or to say
// that all is well. The window can close, and the engine goes on without it.
func TestSlowEnd(t *testing.T) {
	for _, quit := range []bool{false, true} {
		for _, l := range []locale{"en", "ko"} {
			s := drive(status{phaseTunnel, ""})
			s.quitting = quit
			s.stop(noon)
			s.event(status{phaseLost, ""}, at(44))
			usual := l.text("Disconnecting…", "연결 해제 중…")
			if quit {
				usual = l.text("Quitting…", "종료 중…")
			}
			if v := s.view(l, at(44)); v.title != usual || len(v.buttons) != 0 || v.call != "" {
				t.Fatalf("too early: %+v", v)
			}
			cleanup := explain("Could not verify network cleanup.")
			v := s.view(l, at(45))
			if v.title != l.say(cleanup.title) || v.path[hopLaptop].word != l.say(cleanup.word) || v.tone != broken || v.call == "" ||
				!strings.HasSuffix(l.say(cleanup.note), v.note[strings.Index(v.note, ". ")+2:]) {
				t.Errorf("quit %v: %+v", quit, v)
			}
			// Retry needs an engine that has ended.
			if len(v.buttons) != 1 || !v.offers(actQuit) || shown(v.buttons[0].label) != l.text("Quit zRelay", "zRelay 종료(Q)") || !v.buttons[0].primary || strings.Contains(v.note, l.text("Retry", "다시 시도")) {
				t.Errorf("quit %v: %q with %+v", quit, v.note, v.buttons)
			}
			// The end of the engine still counts.
			ends := s
			if ends.end(phaseExited, at(50)) != quit || ends.phase != phaseIdle {
				t.Errorf("quit %v: %+v", quit, ends)
			}
			s.event(status{phaseFatal, l.say(cleanup.engine[2])}, at(50))
			if s.end(phaseFailed, at(51)) || !s.view(l, at(51)).offers(actRetry) || s.view(l, at(51)).title != v.title {
				t.Errorf("quit %v: %+v", quit, s)
			}
		}
	}
}

// A typed code stays while its phone is looked for, because it may need a
// correction. After that it is nobody's business.
func TestCodeIsForgotten(t *testing.T) {
	for name, next := range map[string]func(*session){
		"disconnect": func(s *session) { s.stop(noon) },
		"fatal":      func(s *session) { s.event(status{phaseFatal, "x"}, noon) },
		"fatal, end": func(s *session) { s.event(status{phaseFatal, "x"}, noon); s.end(phaseFailed, noon) },
		"failed":     func(s *session) { s.end(phaseFailed, noon) },
		"missing":    func(s *session) { s.end(phaseMissing, noon) },
		"approval":   func(s *session) { s.event(status{phaseApproval, exampleRequest}, noon) },
		"error":      func(s *session) { s.event(status{phaseError, "x"}, noon) },
		"connected":  func(s *session) { s.event(status{phaseTunnel, ""}, noon) },
	} {
		s := drive(status{phasePairing, ""})
		if !s.keepsCode() {
			t.Fatal("the entry is on screen")
		}
		s.code("0123456789AB", noon)
		s.event(status{phaseSearching, ""}, noon)
		if s.retry(at(16)); !s.keepsCode() {
			t.Fatal("the code may need a correction")
		}
		if next(&s); s.keepsCode() {
			t.Errorf("the code outlives %q", name)
		}
	}
}

// A window that hides says what goes on and how to quit. Who closes it for the
// first time hears that the connection stays, whatever was said before.
func TestHideHint(t *testing.T) {
	const click, closing = false, true
	connected := []session{drive(status{phaseTunnel, ""}), drive(status{phaseBrowser, ""})}
	others := []session{{phase: phaseIdle}, drive(), drive(status{phaseApproval, exampleRequest}), drive(status{phaseTunnel, ""}, status{phaseLost, ""}),
		drive(status{phaseError, "x"})}
	for _, l := range []locale{"en", "ko"} {
		stays, quit := l.text("The connection stays on.", "연결은 그대로 유지됩니다."), l.text("Quit zRelay", "zRelay 종료")
		for i, s := range append(connected, others...) {
			for _, how := range []bool{click, closing} {
				h := s.hint(l, how)
				if h.weight == 0 || h.title == "" || len(utf16.Encode([]rune(h.title))) > 63 || len(utf16.Encode([]rune(h.text))) > 255 {
					t.Errorf("%s %d: %+v", l, i, h)
				}
				if strings.Contains(h.text, stays) != (i < len(connected)) || !strings.Contains(h.text, quit) || !strings.Contains(h.text, l.text("right-click", "오른쪽 클릭")) {
					t.Errorf("%s %s: %q", l, s.phase, h.text)
				}
			}
		}
	}
	general, hidden, closed := others[1].hint("en", closing).weight, connected[0].hint("en", click).weight, connected[0].hint("en", closing).weight
	if others[0].hint("en", click).weight != general || !(general < hidden && hidden < closed) {
		t.Errorf("weights %d, %d, %d", general, hidden, closed)
	}
	s := connected[0]
	s.quitting = true
	s.stop(noon)
	if h := s.hint("en", closing); h.weight != 0 {
		t.Errorf("nothing keeps running, but %+v", h)
	}
}
