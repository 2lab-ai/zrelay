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

// tone is the state of one thing. A symbol and a word always carry it, for a
// place on the path at least the word for screen readers. Color repeats it.
type tone int

const (
	unknown tone = iota
	good
	attention
	broken
	waiting
)

// The places on the path of the traffic.
const (
	hopLaptop = iota
	hopPhone
	hopInternet
)

var places = [3]words{{"This laptop", "이 노트북"}, {"Phone", "휴대폰"}, {"Internet", "인터넷"}}

// hop is a place on the path. Its word is on screen only where something is
// wrong. A screen reader says it in any case.
type hop struct {
	tone tone
	word string
}

func (h hop) seen() string {
	if h.tone == attention || h.tone == broken {
		return h.word
	}
	return ""
}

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
	entry       string // the name of the code entry, with its access key
	request     request
	requestText [2]string
	reply       string // the response time of the phone
	path        [3]hop // from this laptop to the Internet
	routed      bool   // The path is worth a look.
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

// path has a word for each place that says no more than its tone.
func (l locale) path(tones ...tone) (path [3]hop) {
	for i, t := range tones {
		path[i] = hop{t, l.say([...]words{unknown: {"not checked", "확인 전"}, good: {"works", "정상"}, broken: noReply, waiting: {"checking", "확인 중"}}[t])}
	}
	return path
}

func (s *session) view(l locale, now time.Time) view {
	t := l.text
	v := view{tone: waiting}
	wait := now.Sub(s.since)

	switch s.phase {
	case phasePairing, phaseInvalid:
		v.title, v.call = t("Pair your phone", "휴대폰 등록"), phasePairing
		v.entry = t("C&ode shown in zRelay on the phone", "휴대폰의 zRelay에 보이는 코드(&O)")
		if s.phase == phaseInvalid {
			v.tone, v.title = attention, t("Check the code", "코드 확인 필요")
			v.note = t("The phone on this Wi-Fi has a different code.", "이 Wi-Fi에 있는 휴대폰의 코드와 다릅니다.")
			if s.malformed {
				v.note = t("The code has 12 characters, 0–9 and A–F.", "코드는 숫자와 A~F로 된 12자리입니다.")
			}
		}
		v.offer(l.button(actPair), l.cancel())

	case phaseSearching:
		if s.lost {
			s.retryView(&v, l, now)
			break
		}
		v.title = t("Looking for your phone", "휴대폰 찾는 중")
		v.offer(l.cancel())
		if wait >= searchPatience {
			v.tone, v.title, v.call = attention, t("Phone not found", "휴대폰을 찾지 못함"), "missing phone"
			v.note = t("Turn on sharing on the phone and join its Wi-Fi on this laptop.", "휴대폰에서 공유를 켜고 이 노트북을 그 Wi-Fi에 연결하세요.")
			v.offer(l.retryNow(), l.cancel(), l.button(actOther))
			if s.entered {
				v.note = t("Check the code and join the phone’s Wi-Fi on this laptop.", "코드를 확인하고 이 노트북을 휴대폰 Wi-Fi에 연결하세요.")
				// The engine asks for the code again after this command.
				v.offer(button{actRetry, t("&Enter the code again", "코드 다시 입력(&E)"), true}, l.cancel())
			}
		}

	case phaseLost:
		s.retryView(&v, l, now)

	case phaseApproval:
		v.title, v.call = t("Allow on your phone", "휴대폰에서 승인하세요"), phaseApproval
		v.offer(l.cancel())
		if q, ok := parseRequest(s.detail); ok {
			v.request, v.requestText = q, [2]string{t("Device code", "기기 코드"), "IP"}
			v.note = t("Allow only if both match.", "둘 다 같을 때만 승인하세요.")
		} else {
			// Without the values nobody can compare anything.
			v.tone, v.title = attention, t("Device code not available", "기기 코드를 표시할 수 없음")
			v.note = t("Do not allow this laptop on the phone.", "휴대폰에서 이 노트북을 승인하지 마세요.")
			v.offer(l.button(actRetry), l.cancel())
		}

	case phaseConnecting:
		if s.prompt == promptNone {
			s.retryView(&v, l, now)
			break
		}
		// The permission lasts as long as the engine keeps this phone.
		v.title = t("Connecting", "연결 중")
		v.note = t("If Windows asks, your permission also covers reconnecting until you disconnect.",
			"Windows가 권한을 물으면, 그 권한은 연결을 해제할 때까지 다시 연결할 때도 적용됩니다.")
		if s.prompt == promptAhead {
			v.title, v.call = t("Allow zRelay-Connect", "zRelay-Connect를 허용하세요"), phaseConnecting
			v.note = t("This also covers reconnecting to this phone until you disconnect.", "연결을 해제할 때까지 이 휴대폰에 다시 연결할 때도 적용됩니다.")
			if wait >= promptPatience {
				v.note = t("Click the flashing shield on the taskbar to allow it, also for reconnecting until you disconnect.",
					"작업 표시줄에서 깜박이는 방패를 누르고, 연결을 해제할 때까지 다시 연결하는 것도 허용하세요.")
			}
		}
		v.offer(l.cancel())

	case phaseTunnel:
		s.tunnelView(&v, l, now)

	case phaseBrowser:
		v.tone, v.routed, v.path = good, true, l.path(good, good, unknown)
		v.title = t("Only the browser is connected", "브라우저만 연결됨")
		v.note = t("Use the browser window that zRelay opened.", "zRelay가 연 브라우저 창을 사용하세요.")
		v.offer(l.button(actStop))

	case phaseError, phaseFatal, phaseMissing, phaseFailed:
		p := s.problem()
		v.tone, v.title, v.note, v.call = broken, l.say(p.title), l.say(p.note), "problem "+p.title.en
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
		v.title = t("Disconnecting", "연결 해제 중")
		if s.quitting {
			v.title = t("Quitting", "종료 중")
		}
		if s.overdue(now) {
			// Nobody can retry before the engine has ended. It goes on without
			// the window too.
			v.tone, v.title, v.note, v.call = broken, l.say(unconfirmed), l.say(ifOffline), "problem "+unconfirmed.en
			v.offer(l.button(actQuit))
		}

	default:
		v.tone, v.title = unknown, t("Not connected", "연결 안 됨")
		v.note = t("Join this laptop to the phone’s Wi-Fi first.", "먼저 이 노트북을 휴대폰 Wi-Fi에 연결하세요.")
		v.offer(l.button(actConnect))
	}
	v.tip = strings.TrimSpace("zRelay\n" + v.title + "\n" + v.reply)
	return v
}

// notice is what a notification says. Windows shows none without a text.
func (v view) notice() (title, text string) {
	if v.note == "" {
		return "", v.title
	}
	return v.title, v.note
}

// retryView is for everything that the engine does by itself after a loss or
// a failed attempt. It says what a person can change, and only then.
func (s *session) retryView(v *view, l locale, now time.Time) {
	t := l.text
	v.title = t("Connecting", "연결 중")
	if s.lost {
		v.title = t("Reconnecting", "다시 연결 중")
	}
	v.offer(l.cancel())
	if s.phase == phaseConnecting {
		return
	}
	late, why := s.late(now), reason{hop: hopPhone}
	if s.phase == phaseLost {
		if why = explain(s.detail); why.word != (words{}) {
			v.routed, v.path = true, l.path(unknown, unknown, unknown)
			v.path[why.hop] = hop{attention, l.say(why.word)}
		} else {
			v.note = s.detail // The engine's own words are all that is known.
		}
	}
	if late {
		v.call = "lost phone"
		v.offer(l.retryNow(), l.cancel())
		if why.late != (words{}) {
			v.note = l.say(why.late)
		} else if v.note == "" && why.hop == hopPhone {
			v.note = l.say(nearAndSharing)
		}
	}
}

func (s *session) tunnelView(v *view, l locale, now time.Time) {
	t := l.text
	v.routed, v.path = true, l.path(good, good, unknown)
	v.offer(l.button(actStop))
	// The engine gives a silent phone up after a few seconds and connects
	// again by itself. Until then only the reading is missing.
	switch {
	case s.misses > 1:
		v.tone, v.title = broken, t("Phone is not replying", "휴대폰 응답 없음")
		v.path = l.path(good, broken, unknown)
		return
	case s.silence(now) >= statsPatience:
		v.title = t("Checking the connection", "연결 확인 중")
		v.path = l.path(good, waiting, unknown)
		return
	}
	v.tone, v.title = good, t("Connected", "연결됨")
	// Open connections that carry data are the only sign of the Internet that
	// the engine gives. Without them nothing is known about it.
	if !s.traffic.IsZero() && now.Sub(s.traffic) < trafficPatience {
		v.path = l.path(good, good, good)
	}
	if s.reply > 0 {
		v.reply = replyTime(s.reply)
	}
	switch {
	case s.stats.Limit > 0 && s.stats.Active*10 >= s.stats.Limit*9:
		v.tone, v.title = attention, t("Too many connections", "연결이 너무 많음")
		v.note = t("Pause apps that use a lot of traffic.", "통신량이 많은 앱을 잠시 멈추세요.")
	case s.reply >= slowReply:
		v.tone, v.title = attention, t("Slow", "느림")
		v.note = t("In zRelay on the phone, turn on “Keep the screen on, dimmed”.", "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜세요.")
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
		l.text("To quit, right-click this icon and choose Quit zRelay.", "종료하려면 이 아이콘을 오른쪽 클릭하고 zRelay 종료를 누르세요.")}
	if s.phase == phaseTunnel || s.phase == phaseBrowser {
		h.weight, h.title = 2, l.text("The connection stays on", "연결은 그대로 유지됩니다")
		if closing {
			h.weight = 3 // Closing looks most like the end of it.
		}
	}
	return h
}

func replyTime(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d ms", max(1, d.Round(time.Millisecond).Milliseconds()))
}

// shown is a label as it appears, without the sign of its access key.
func shown(label string) string { return strings.ReplaceAll(label, "&", "") }
