package main

import (
	"fmt"
	"strings"
	"time"
)

type locale string

func (l locale) text(en, ko string) string {
	if l == "ko" {
		return ko
	}
	return en
}

// tone is the state of one thing. A symbol and a word always carry it. Color
// repeats it.
type tone int

const (
	unknown tone = iota
	good
	attention
	broken
	waiting
)

const (
	hopLaptop = iota
	hopPhone
	hopInternet
)

type hop struct {
	tone              tone
	name, word, value string
}

const dash = "–"

type action int

const (
	actNone action = iota
	actConnect
	actRetry
	actPair
	actOther  // pair another phone
	actForget // clear a damaged registration, then pair
	actStop
	actOpen
	actQuit
)

type button struct {
	action  action
	label   string // with its access key
	primary bool
}

// view is everything the window and the tray show at one moment.
type view struct {
	tone        tone
	title, note string
	clock       string   // time connected
	since       string   // time since a connection was lost
	sinceLabel  string   //
	step        int      // 1 to 3 on the way to a connection
	steps       []string //
	request     request
	requestText [2]string
	entry       bool
	entryLabel  string
	path        [3]hop
	linked      bool // the laptop and the phone talk
	reached     bool // traffic passes the phone
	buttons     []button
	tip         string
	call        string // set while a person has to act. It names the reason.
}

// slot gives each kind of button its own control, so that a changing state
// never puts Cancel under a key press that was meant for the main action.
func (b button) slot() int {
	switch {
	case b.primary:
		return 0
	case b.action == actStop:
		return 1
	}
	return 2
}

func (v view) offers(a action) bool {
	for _, b := range v.buttons {
		if b.action == a {
			return true
		}
	}
	return false
}

func (l locale) button(a action) button {
	t := l.text
	switch a {
	case actConnect:
		return button{a, t("&Connect", "연결(&C)"), true}
	case actRetry:
		return button{a, t("&Retry", "다시 시도(&R)"), true}
	case actPair:
		return button{a, t("&Pair", "등록(&P)"), true}
	case actForget:
		return button{a, t("&Pair again", "다시 등록(&P)"), true}
	case actOther:
		return button{a, t("Pair &another phone", "다른 휴대폰 등록(&A)"), false}
	case actQuit:
		return button{a, t("&Quit zRelay", "zRelay 종료(&Q)"), true}
	default:
		return button{actStop, t("&Disconnect", "연결 해제(&D)"), false}
	}
}

// retryNow only shortens a wait. The engine connects without it too.
func (l locale) retryNow() button {
	return button{actRetry, l.text("&Retry now", "지금 다시 시도(&R)"), true}
}

func (l locale) cancel() button { return button{actStop, l.text("Ca&ncel", "취소(&N)"), false} }

func (v *view) offer(buttons ...button) { v.buttons = buttons }

func (v *view) set(i int, tone tone, word string) { v.path[i].tone, v.path[i].word = tone, word }

func (s *session) view(l locale, now time.Time) view {
	t := l.text
	v := view{path: [3]hop{
		{unknown, t("This laptop", "이 노트북"), t("Ready", "준비됨"), ""},
		{unknown, t("Phone", "휴대폰"), t("Not connected", "연결 안 됨"), ""},
		{unknown, t("Internet", "인터넷"), t("Not checked", "확인 전"), ""},
	}}
	wait := now.Sub(s.since)

	switch s.phase {
	case phasePairing, phaseInvalid:
		v.tone, v.entry, v.call = waiting, true, phasePairing
		v.title = t("Pair your phone", "휴대폰 등록")
		v.note = t("Enter the code that zRelay shows on the phone. You do this once.",
			"휴대폰의 zRelay에 보이는 코드를 입력하세요. 처음 한 번만 하면 됩니다.")
		v.entryLabel = t("Phone c&ode · 12 characters", "휴대폰 코드(&O) · 12자리")
		v.set(hopPhone, waiting, t("Waiting for the code", "코드 기다리는 중"))
		if s.phase == phaseInvalid {
			v.tone = attention
			v.title = t("Check the code", "코드 확인 필요")
			v.note = t("The phone found on this Wi-Fi has a different code. Read it on the phone again.",
				"이 Wi-Fi에서 찾은 휴대폰의 코드와 다릅니다. 휴대폰에서 다시 확인하세요.")
			if s.malformed {
				v.note = t("The code has 12 characters, 0–9 and A–F.", "코드는 숫자와 A~F로 된 12자리입니다.")
			} else {
				v.set(hopPhone, attention, t("Code does not match", "코드가 맞지 않음"))
			}
		}
		v.offer(l.button(actPair), l.cancel())

	case phaseSearching:
		if !s.lost.IsZero() {
			s.retryView(&v, l, now)
			break
		}
		v.tone, v.step = waiting, 1
		v.title = t("Looking for your phone…", "휴대폰 찾는 중…")
		v.note = t("Stay on the phone’s Wi-Fi, even if Windows says “No internet”.",
			"Windows에 ‘인터넷 없음’이 보여도 휴대폰 Wi-Fi 연결을 유지하세요.")
		v.set(hopPhone, waiting, t("Looking", "찾는 중"))
		v.offer(l.cancel())
		if wait >= searchPatience {
			v.tone, v.step, v.call = attention, 0, "missing phone"
			v.title = t("Phone not found", "휴대폰을 찾지 못함")
			v.note = t("Turn on sharing on the phone and join its Wi-Fi on this laptop. zRelay keeps looking.",
				"휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요. 계속 찾고 있습니다.")
			v.set(hopPhone, attention, t("Not found", "찾지 못함"))
			v.offer(l.retryNow(), l.cancel(), l.button(actOther))
			if s.entered {
				v.note = t("Check the code and join the phone’s Wi-Fi on this laptop. zRelay keeps looking.",
					"코드를 확인하고 이 노트북을 휴대폰 Wi-Fi에 연결하세요. 계속 찾고 있습니다.")
				// The engine asks for the code again after this command.
				v.offer(button{actRetry, t("&Enter the code again", "코드 다시 입력(&E)"), true}, l.cancel())
			}
		}

	case phaseLost:
		s.retryView(&v, l, now)

	case phaseApproval:
		v.tone, v.call = waiting, phaseApproval
		v.title = t("Allow on your phone", "휴대폰 승인 대기 중")
		v.set(hopLaptop, good, t("On the phone’s Wi-Fi", "휴대폰 Wi-Fi 연결됨"))
		v.set(hopPhone, waiting, t("Waiting for approval", "승인 대기 중"))
		v.offer(l.cancel())
		if q, ok := parseRequest(s.detail); ok {
			v.request = q
			v.requestText = [2]string{t("Connect code", "Connect 기기 코드"), t("Laptop IP", "노트북 IP")}
			v.note = t("Allow it on the phone only if both values match. Windows then asks for permission once.",
				"휴대폰에 같은 값이 보일 때만 승인하세요. 그다음 Windows가 권한을 한 번 묻습니다.")
			if s.prompt == promptNone {
				v.note = t("Allow it on the phone only if both values match. zRelay then connects by itself.",
					"휴대폰에 같은 값이 보일 때만 승인하세요. 그러면 자동으로 연결됩니다.")
			}
		} else {
			// Without the values nobody can compare anything.
			v.tone = attention
			v.note = t("The code cannot be shown. Do not allow it on the phone. Retry.",
				"코드를 표시할 수 없습니다. 휴대폰에서 승인하지 말고 다시 시도하세요.")
			v.offer(l.button(actRetry), l.cancel())
		}

	case phaseConnecting:
		if s.prompt == promptNone {
			s.retryView(&v, l, now)
			break
		}
		v.tone, v.step, v.linked = waiting, 3, true
		v.title = t("Connecting…", "연결 중…")
		// The permission lasts as long as the engine keeps this phone.
		covers := t(" This also covers reconnecting to this phone until you disconnect.", " 연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다.")
		v.note = t("If Windows asks for permission, allow zRelay-Connect.", "Windows가 권한을 물으면 zRelay-Connect를 허용하세요.") + covers
		v.set(hopLaptop, waiting, t("Setting up", "설정 중"))
		v.set(hopPhone, good, t("Found", "찾음"))
		if s.prompt == promptAhead {
			v.call = phaseConnecting
			v.note = t("Allow zRelay-Connect in the Windows prompt.", "Windows 권한 창에서 zRelay-Connect를 허용하세요.") + covers
			if wait >= promptPatience {
				v.note = t("No Windows prompt? Click the flashing shield on the taskbar.", "권한 창이 안 보이면 작업 표시줄에서 깜박이는 방패를 누르세요.") + covers
			}
			v.set(hopLaptop, waiting, t("Waiting for permission", "권한 대기 중"))
			v.set(hopPhone, good, t("Allowed", "승인됨"))
		}
		v.offer(l.cancel())

	case phaseTunnel:
		s.tunnelView(&v, l, now)

	case phaseBrowser:
		v.tone, v.linked, v.clock = good, true, clock(now.Sub(s.connected))
		v.title = t("Connected · Browser only", "연결됨 · 브라우저만")
		v.note = t("Only the separate browser window uses the phone. If the phone asks, tap Allow web.",
			"따로 열린 브라우저 창만 휴대폰 인터넷을 사용합니다. 휴대폰에 요청이 보이면 웹 승인을 누르세요.")
		v.set(hopLaptop, good, t("Separate browser window", "전용 브라우저 창"))
		v.set(hopPhone, good, t("Browser only", "브라우저만 연결됨"))
		v.offer(l.button(actStop))

	case phaseError, phaseFatal, phaseMissing, phaseFailed:
		p := s.problem()
		v.tone, v.title, v.note, v.call = broken, l.say(p.title), l.say(p.note), "problem "+p.title.en
		v.set(p.hop, broken, l.say(p.word))
		switch {
		case !s.running:
			v.offer(l.button(p.action))
		case s.phase == phaseFatal: // The engine is about to end. Then it can start again.
		case !p.retried:
			v.offer(l.button(p.action), l.cancel())
		case p.hop == hopLaptop || s.late(now): // Who has just changed the laptop need not wait.
			v.offer(l.retryNow(), l.cancel())
		default:
			v.offer(l.cancel())
		}

	case phaseStopping:
		v.title = t("Disconnecting…", "연결 해제 중…")
		if s.quitting {
			v.title = t("Quitting…", "종료 중…")
		}
		v.note = t("Restoring your network settings.", "네트워크 설정을 되돌리고 있습니다.")
		v.tone = waiting
		v.set(hopLaptop, waiting, t("Restoring settings", "설정 되돌리는 중"))
		if s.overdue(now) {
			// Nobody can retry before the engine has ended. It goes on without
			// the window too.
			v.tone, v.title, v.call = broken, l.say(unconfirmed), "problem "+unconfirmed.en
			v.note = t("zRelay is still checking. ", "아직 확인하고 있습니다. ") + l.say(ifOffline)
			v.set(hopLaptop, broken, l.say(checkNeeded))
			v.offer(l.button(actQuit))
		}

	default:
		v.title = t("Not connected", "연결 안 됨")
		v.note = t("Join this laptop to the zRelay Wi-Fi of your phone, then choose Connect.",
			"이 노트북을 휴대폰의 zRelay Wi-Fi에 연결한 뒤 연결을 누르세요.")
		v.offer(l.button(actConnect))
	}
	if s.prompt == promptNone {
		v.step = 0 // Approval and permission are not ahead.
	}
	if v.step > 0 {
		v.steps = []string{t("Find phone", "휴대폰 찾기"), t("Allow", "휴대폰 승인"), t("Set up network", "네트워크 설정")}
	}
	v.tip = "zRelay · " + v.title
	if value := v.path[hopPhone].value; value != "" && value != dash {
		v.tip += " · " + value
	}
	return v
}

// retryView is for everything that the engine does by itself after a loss or
// a failed attempt. The reason stays as long as it is the last one.
func (s *session) retryView(v *view, l locale, now time.Time) {
	t := l.text
	v.tone = waiting
	v.title = t("Trying again…", "다시 시도 중…")
	v.set(hopPhone, waiting, t("Trying again", "다시 시도 중"))
	if !s.lost.IsZero() {
		v.title = t("Reconnecting…", "다시 연결 중…")
		v.set(hopPhone, waiting, t("Reconnecting", "다시 연결 중"))
		v.since, v.sinceLabel = clock(now.Sub(s.lost)), t("Since the connection was lost", "연결이 끊긴 뒤 지난 시간")
	}
	v.offer(l.cancel())
	if s.phase == phaseConnecting {
		if v.since == "" {
			v.title = t("Connecting…", "연결 중…")
		}
		v.note = t("The phone answered. Setting up the network on this laptop.", "휴대폰이 응답했습니다. 이 노트북의 네트워크를 설정하고 있습니다.")
		v.set(hopLaptop, waiting, t("Setting up", "설정 중"))
		v.set(hopPhone, good, t("Found", "찾음"))
		v.linked = true
		return
	}
	late, why, reason := s.late(now), reason{}, ""
	if s.phase == phaseLost {
		why, reason = explain(s.detail), s.detail
	}
	switch {
	case late && why.late != (words{}):
		v.note = l.say(why.late)
	case why.again != (words{}):
		v.note = l.say(why.again)
	case reason != "":
		v.note = reason // The engine's own words.
	case late:
		v.note = t("Check that the phone is near and still sharing. zRelay keeps trying.",
			"휴대폰이 가까이 있고 공유 중인지 확인하세요. 계속 시도하고 있습니다.")
	case s.browser && !s.lost.IsZero():
		v.note = t("zRelay connects when the phone answers. A new browser window then opens.",
			"휴대폰이 응답하면 자동으로 연결합니다. 그때 새 브라우저 창이 열립니다.")
	default:
		v.note = t("zRelay connects by itself when the phone answers.", "휴대폰이 응답하면 자동으로 연결합니다.")
	}
	if why.hop == hopLaptop && why.word != (words{}) {
		v.set(hopLaptop, attention, l.say(why.word))
	}
	if late {
		v.call = "lost phone"
		v.offer(l.retryNow(), l.cancel())
	}
}

func (s *session) tunnelView(v *view, l locale, now time.Time) {
	t := l.text
	silence := s.silence(now)
	v.clock = clock(now.Sub(s.connected))
	v.path[hopLaptop] = hop{good, v.path[hopLaptop].name, t("All apps", "모든 앱"), dash}
	v.path[hopPhone].value, v.path[hopInternet].value = dash, dash
	phone, internet := &v.path[hopPhone], &v.path[hopInternet]
	last := ""
	if !s.replied.IsZero() {
		last = fmt.Sprintf(t(" · last reply %d s ago", " · 마지막 응답 %d초 전"), int(now.Sub(s.replied).Seconds()))
	}
	v.offer(l.button(actStop))
	// The engine gives a silent phone up after a few seconds and connects
	// again by itself. Until then only the reading is missing.
	switch {
	case s.misses > 1:
		v.tone = broken
		v.title = t("Phone is not replying", "휴대폰 응답 없음")
		v.note = t("zRelay keeps checking. It reconnects by itself if the phone stays silent.",
			"계속 확인하고 있습니다. 응답이 없으면 자동으로 다시 연결합니다.")
		phone.tone, phone.word = broken, t("Not replying", "응답 없음")+last
		return
	case silence >= statsPatience:
		v.tone = waiting
		v.title = t("Checking the connection…", "연결 확인 중…")
		v.note = t("No status for a few seconds. zRelay checks this by itself.", "몇 초째 연결 상태가 오지 않습니다. zRelay가 스스로 확인합니다.")
		phone.tone, phone.word = waiting, t("Checking", "확인 중")+last
		return
	}
	v.tone, v.linked, v.reached = good, true, true
	v.title = t("Connected · All apps", "연결됨 · 모든 앱")
	v.note = t("All apps use the phone’s connection.", "모든 앱이 휴대폰 인터넷을 사용합니다.")
	phone.tone, phone.word = waiting, t("Waiting for a reply", "응답 확인 중")
	if s.statsAt.IsZero() {
		return
	}
	if s.measured {
		v.path[hopLaptop].value = "↓ " + rate(s.down) + "   ↑ " + rate(s.up)
	}
	internet.value = fmt.Sprintf(t("%d connections", "연결 %d개"), s.stats.Active)
	if s.stats.Active == 1 {
		internet.value = t("1 connection", "연결 1개")
	}
	// Open connections that carry data are the only sign of the Internet that
	// the engine gives. Without them nothing is known about it.
	if !s.traffic.IsZero() && now.Sub(s.traffic) < trafficPatience {
		internet.tone, internet.word = good, t("In use", "사용 중")
	}
	if s.misses > 0 {
		phone.tone, phone.word = attention, t("Timed out", "시간 초과")
		return
	}
	reply := time.Duration(s.stats.PhoneUs) * time.Microsecond
	phone.tone, phone.word, phone.value = good, t("Connected", "연결됨"), replyTime(reply)
	switch {
	case s.stats.Active*10 >= s.stats.Limit*9:
		v.tone = attention
		v.title = t("Connected · Crowded", "연결됨 · 혼잡")
		v.note = t("Close to the connection limit. Pause apps that use a lot of traffic.",
			"연결 수가 한도에 가깝습니다. 통신량이 많은 앱을 잠시 멈추세요.")
		internet.tone, internet.word = attention, t("Near the limit", "한도 임박")
		internet.value = fmt.Sprintf("%d / %d", s.stats.Active, s.stats.Limit)
	case reply >= slowReply:
		v.tone = attention
		v.title = t("Connected · Slow", "연결됨 · 느림")
		v.note = t("In zRelay on the phone, turn on “Keep the screen on, dimmed”, or move closer.", "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜거나 더 가까이 두세요.")
		phone.tone, phone.word = attention, t("Slow", "느림")
		if reply >= time.Second {
			phone.word = t("Very slow", "매우 느림")
		}
	}
}

// hint is what a notification says about a window that hides. One with more
// weight is news also after another one.
type hint struct {
	weight      int
	title, text string
}

// hint has nothing to say when the app is about to end.
func (s *session) hint(l locale, closing bool) hint {
	if s.quitting {
		return hint{}
	}
	h := hint{1, l.text("zRelay keeps running", "zRelay는 계속 실행 중입니다"),
		l.text("Click this icon to open the window. To quit, right-click it and choose Quit zRelay.",
			"이 아이콘을 누르면 창이 열립니다. 종료하려면 오른쪽 클릭하고 zRelay 종료를 누르세요.")}
	if s.phase == phaseTunnel || s.phase == phaseBrowser {
		h.weight = 2
		h.text = l.text("The connection stays on. To quit, right-click this icon and choose Quit zRelay.",
			"연결은 그대로 유지됩니다. 종료하려면 이 아이콘을 오른쪽 클릭하고 zRelay 종료를 누르세요.")
		if closing {
			h.weight = 3 // Closing looks most like the end of it.
		}
	}
	return h
}

func clock(d time.Duration) string {
	seconds := max(0, int(d.Seconds()))
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func replyTime(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d ms", max(1, d.Round(time.Millisecond).Milliseconds()))
}

func rate(perSecond float64) string {
	units := []string{"B", "KB", "MB", "GB"}
	unit := 0
	for perSecond >= 999.5 && unit+1 < len(units) {
		perSecond /= 1000
		unit++
	}
	if unit > 0 && perSecond < 99.95 {
		return fmt.Sprintf("%.1f %s/s", perSecond, units[unit])
	}
	return fmt.Sprintf("%.0f %s/s", perSecond, units[unit])
}

// shown is a label as it appears, without the sign of its access key.
func shown(label string) string { return strings.ReplaceAll(label, "&", "") }
