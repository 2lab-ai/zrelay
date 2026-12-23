package main

// words is one text in both languages.
type words struct{ en, ko string }

func (l locale) say(w words) string { return l.text(w.en, w.ko) }

// reason explains what the engine said. It names the place, what happened and
// what helps.
type reason struct {
	engine []words // The engine sends a sentence without a code.
	hop    int
	word   words // the state of the hop

	title, note words // A person has to change something.
	action      action
	retried     bool // The engine tries again without Retry too.

	again words // Nothing to do yet. The engine connects again by itself.
	late  words // the same after a while

	// Only the part of the engine that has the permission of Windows leads to
	// this. After an error that is not retried, that part is gone. So it is
	// after an error that has words for again.
	helper bool
}

var retryAndAllow = words{"Retry and allow zRelay-Connect when Windows asks.", "다시 시도한 뒤 Windows가 물으면 zRelay-Connect를 허용하세요."}

// What is known when the engine has not confirmed that it restored the
// network settings.
var (
	unconfirmed = words{"Network settings not confirmed", "네트워크 설정 복구를 확인하지 못함"}
	checkNeeded = words{"Check needed", "확인 필요"}
	ifOffline   = words{"If this laptop is offline without zRelay, restart Windows.", "zRelay 없이도 인터넷이 안 되면 Windows를 다시 시작하세요."}
)

var reasons = []reason{
	// The phone decides.
	{
		engine: []words{{"The phone blocked this computer. Unblock the matching IP and try again.",
			"휴대폰에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요."}},
		hop: hopPhone, word: words{"Blocked", "차단됨"}, action: actRetry,
		title: words{"Blocked on the phone", "휴대폰에서 차단됨"},
		note:  words{"Unblock this laptop in zRelay on the phone, then retry.", "휴대폰의 zRelay에서 이 노트북을 차단 해제한 뒤 다시 시도하세요."},
	}, {
		engine: []words{{"The phone's data limit was reached. Increase the limit and retry.",
			"휴대폰의 공유 한도를 소진했습니다. 한도를 늘린 뒤 다시 시도하세요."}},
		hop: hopPhone, word: words{"Limit reached", "한도 도달"}, action: actRetry, retried: true,
		title: words{"Phone data limit reached", "휴대폰 데이터 한도 도달"},
		note:  words{"Raise the data limit in zRelay on the phone. This laptop keeps trying.", "휴대폰의 zRelay에서 데이터 한도를 늘리세요. 노트북은 계속 시도하고 있습니다."},
	}, {
		engine: []words{{"Phone approval is unavailable. Restart sharing with All apps on.",
			"휴대폰의 승인을 시작할 수 없습니다. 모든 앱을 켜고 공유를 다시 여세요."}},
		hop: hopPhone, word: words{"No approval", "승인 불가"}, action: actRetry, retried: true,
		title: words{"Phone cannot allow laptops now", "휴대폰에서 승인할 수 없음"},
		note:  words{"Turn on All apps on the phone and start sharing again. This laptop keeps trying.", "휴대폰에서 모든 앱을 켜고 공유를 다시 시작하세요. 노트북은 계속 시도하고 있습니다."},
	}, {
		engine: []words{{"Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
			"Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대폰에서 차단한 뒤 차단 해제하고 다시 시도하세요."}},
		hop: hopPhone, word: words{"Not confirmed", "확인 안 됨"}, action: actRetry, retried: true,
		title: words{"Approval not confirmed", "승인을 확인하지 못함"},
		note:  words{"Block this laptop on the phone, unblock it and allow the new request.", "휴대폰에서 이 노트북을 차단했다가 차단 해제한 뒤 새 요청을 승인하세요."},
	}, {
		engine: []words{{"Update zRelay on your phone to use signed Connect approval.",
			"Connect 서명 승인을 사용하려면 휴대폰의 zRelay를 업데이트하세요."}},
		hop: hopPhone, word: words{"Update needed", "업데이트 필요"}, action: actRetry, retried: true,
		title: words{"Phone app needs an update", "휴대폰 앱 업데이트 필요"},
		note:  words{"Update zRelay on the phone and start sharing again. This laptop keeps trying.", "휴대폰의 zRelay를 업데이트하고 공유를 다시 시작하세요. 노트북은 계속 시도하고 있습니다."},
	},

	// The connection between the two.
	{
		engine: []words{{"Lost contact with the phone. Trying again.", "휴대폰과 연결이 끊겼습니다. 다시 시도하고 있습니다."}},
		hop:    hopPhone,
		again:  words{"The phone does not answer. zRelay connects by itself when it does.", "휴대폰이 응답하지 않습니다. 응답하면 자동으로 연결합니다."},
		late:   words{"The phone does not answer. Check that it is near and still sharing.", "휴대폰이 응답하지 않습니다. 가까이 있고 공유 중인지 확인하세요."},
	}, {
		engine: []words{{"Lost contact with the phone. Check Wi-Fi and retry.", "휴대폰과 연결이 끊겼습니다. Wi-Fi를 확인하고 다시 시도하세요."}},
		hop:    hopPhone, word: words{"No reply", "응답 없음"}, action: actRetry, helper: true,
		title: words{"Phone connection lost", "휴대폰과 연결 끊김"},
		note:  words{"Check that the phone is near and still sharing, then retry.", "휴대폰이 가까이 있고 공유 중인지 확인한 뒤 다시 시도하세요."},
	}, {
		engine: []words{{"The phone started a new sharing session.", "휴대폰에서 공유를 새로 시작했습니다."}},
		hop:    hopPhone, // This can also happen while Windows still asks.
		again:  words{"The phone started sharing again. zRelay asks for a new approval.", "휴대폰에서 공유를 다시 시작했습니다. 새로 승인을 요청합니다."},
	}, {
		engine: []words{{"All apps needs the approved phone on this Wi-Fi.", "이 Wi-Fi에서 휴대폰 연결과 노트북 승인을 확인하세요."}},
		hop:    hopPhone,
		again:  words{"The phone has not confirmed the approval yet. zRelay keeps trying.", "휴대폰이 아직 승인을 확인해 주지 않았습니다. 계속 시도하고 있습니다."},
		late:   words{"The phone does not confirm the approval. Stop sharing on it and start again.", "휴대폰이 승인을 확인해 주지 않습니다. 휴대폰에서 공유를 껐다 켜세요."},
	}, {
		engine: []words{{"The phone’s approval ended. Allow this laptop on the phone again.", "휴대폰 승인이 끝났습니다. 휴대폰에서 이 노트북을 다시 승인하세요."}},
		hop:    hopPhone, helper: true,
		again: words{"The approval on the phone ended. zRelay asks for a new one.", "휴대폰의 승인이 끝났습니다. 새로 승인을 요청합니다."},
	},

	// This laptop.
	{
		engine: []words{{"Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다."}},
		hop:    hopLaptop, word: words{"No permission", "권한 없음"}, action: actRetry, helper: true,
		title: words{"Windows permission needed", "Windows 권한 필요"},
		note:  retryAndAllow,
	}, {
		engine: []words{
			{"Could not start network routes. Check Wi-Fi and permissions, then retry.", "네트워크 경로 설정 실패. Wi-Fi와 권한을 확인하고 다시 시도하세요."},
			{"Network helper stopped. Check permissions and retry.", "네트워크 연결이 중단됐습니다. 권한을 확인한 뒤 다시 시도하세요."},
		},
		hop: hopLaptop, word: words{"Not set up", "설정 안 됨"}, action: actRetry, helper: true,
		title: words{"Laptop setup did not finish", "노트북 설정이 끝나지 않음"},
		note:  retryAndAllow,
		again: words{"The setup of this laptop did not finish. zRelay keeps trying.", "이 노트북의 설정이 끝나지 않았습니다. 계속 시도하고 있습니다."},
	}, {
		engine: []words{
			{"The network helper stopped. Retry and allow it again.", "네트워크 도우미가 종료됐습니다. 다시 시도한 뒤 권한을 허용하세요."},
			{"Network helper stopped. Check Wi-Fi and retry.", "연결이 중단됐습니다. Wi-Fi를 확인하고 다시 시도하세요."},
		},
		hop: hopLaptop, word: words{"Stopped", "중단됨"}, action: actRetry, helper: true,
		title: words{"Connection stopped on this laptop", "이 노트북에서 연결이 중단됨"},
		note:  retryAndAllow,
		again: words{"The connection stopped on this laptop. zRelay connects again by itself.", "이 노트북에서 연결이 중단됐습니다. 자동으로 다시 연결합니다."},
	}, {
		engine: []words{{"The network helper is not responding. Trying again.", "네트워크 도우미가 응답하지 않습니다. 다시 시도하고 있습니다."}},
		hop:    hopLaptop, word: words{"No reply", "응답 없음"}, helper: true,
		again: words{"zRelay-Connect stopped replying on this laptop. zRelay connects again by itself.", "이 노트북의 zRelay-Connect가 응답하지 않습니다. 자동으로 다시 연결합니다."},
	}, {
		engine: []words{{"Check the phone’s Wi-Fi link and other VPN routes.", "휴대폰 Wi-Fi 연결과 다른 VPN 경로를 확인하세요."}},
		hop:    hopLaptop, word: words{"Not set up", "설정 안 됨"}, action: actRetry, retried: true, helper: true,
		title: words{"Network routes not set", "네트워크 경로를 설정하지 못함"},
		note:  words{"Turn off other VPNs and stay on the phone’s Wi-Fi. This laptop keeps trying.", "다른 VPN을 끄고 휴대폰 Wi-Fi 연결을 유지하세요. 노트북은 계속 시도하고 있습니다."},
	}, {
		engine: []words{{"Could not set temporary DNS. Check VPN and DNS settings.", "임시 DNS를 설정하지 못했습니다. VPN과 DNS 설정을 확인하세요."}},
		hop:    hopLaptop, word: words{"No DNS", "DNS 없음"}, action: actRetry, retried: true, helper: true,
		title: words{"DNS not set", "DNS를 설정하지 못함"},
		note:  words{"Turn off other VPNs and apps that change DNS. This laptop keeps trying.", "다른 VPN이나 DNS를 바꾸는 앱을 끄세요. 노트북은 계속 시도하고 있습니다."},
	}, {
		engine: []words{{"Could not start the network adapter. Keep the files of the ZIP together and close other VPNs.",
			"네트워크 어댑터를 시작하지 못했습니다. ZIP의 파일을 한 폴더에 두고 다른 VPN을 종료하세요."}},
		hop: hopLaptop, word: words{"No adapter", "어댑터 없음"}, action: actRetry, retried: true, helper: true,
		title: words{"Network adapter did not start", "네트워크 어댑터가 시작되지 않음"},
		note:  words{"Keep all files of the ZIP in one folder and turn off other VPNs. This laptop keeps trying.", "ZIP의 파일을 모두 한 폴더에 두고 다른 VPN을 끄세요. 노트북은 계속 시도하고 있습니다."},
	}, {
		engine: []words{
			{"Could not confirm that network settings were restored. Check this laptop’s routes and DNS.", "네트워크 설정 복구를 확인하지 못했습니다. 노트북의 경로와 DNS를 확인하세요."},
			{"Could not restore network settings. Check routes and DNS in macOS.", "네트워크 설정 복구를 확인하지 못했습니다. macOS의 경로와 DNS를 확인하세요."},
			{"Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다."},
		},
		hop: hopLaptop, word: checkNeeded, action: actRetry, helper: true,
		title: unconfirmed,
		note:  words{"Retry. " + ifOffline.en, "다시 시도하세요. " + ifOffline.ko},
		again: words{"zRelay is checking that your network settings were restored.", "네트워크 설정이 복구됐는지 확인하고 있습니다."},
	}, {
		engine: []words{{"No supported browser found in its default location. See manual setup on your phone.",
			"지원하는 브라우저를 기본 설치 위치에서 찾지 못했습니다. 휴대폰의 수동 설정 안내를 확인하세요"}},
		hop: hopLaptop, word: words{"No Chrome or Edge", "Chrome·Edge 없음"}, action: actRetry,
		title: words{"No browser found", "브라우저를 찾지 못함"},
		note:  words{"Install Chrome or Edge, or turn on All apps on the phone. Then retry.", "Chrome이나 Edge를 설치하거나 휴대폰에서 모든 앱을 켠 뒤 다시 시도하세요."},
	}, {
		engine: []words{{"Connect is already running. Quit it first or check -autostart status.",
			"Connect가 이미 실행 중입니다. 먼저 종료하거나 -autostart status로 확인하세요."}},
		hop: hopLaptop, word: words{"In use elsewhere", "다른 곳에서 사용 중"}, action: actRetry,
		title: words{"Connect is already running", "Connect가 이미 실행 중"},
		note:  words{"Quit the other zRelay Connect on this laptop, then retry.", "이 노트북에서 실행 중인 다른 zRelay Connect를 종료한 뒤 다시 시도하세요."},
	}, {
		engine: []words{{"The paired phone record is damaged. Use -forget to clear it and pair again.",
			"저장한 휴대폰 정보가 손상됐습니다. -forget 으로 지우고 다시 연결하세요."}},
		hop: hopLaptop, word: words{"Pairing needed", "등록 필요"}, action: actForget,
		title: words{"Saved phone is unreadable", "저장된 휴대폰을 읽을 수 없음"},
		note:  words{"Pair the phone again. You need its 12-character code.", "휴대폰을 다시 등록하세요. 휴대폰의 12자리 코드가 필요합니다."},
	},
}

var explained = func() map[string]*reason {
	all := map[string]*reason{}
	for i := range reasons {
		for _, said := range reasons[i].engine {
			all[said.en], all[said.ko] = &reasons[i], &reasons[i]
		}
	}
	return all
}()

// explain returns an empty reason for a sentence that is not listed.
func explain(sentence string) reason {
	if r := explained[sentence]; r != nil {
		return *r
	}
	return reason{}
}

// problem explains why nothing works until somebody acts.
func (s *session) problem() reason {
	switch s.phase {
	case phaseMissing:
		return reason{hop: hopLaptop, action: actRetry, word: words{"Not started", "시작 안 됨"},
			title: words{"zRelay-Connect did not start", "zRelay-Connect를 시작하지 못함"},
			note: words{"Extract the whole ZIP into one folder. Check that security software did not block it.",
				"ZIP 전체를 한 폴더에 푸세요. 보안 프로그램이 막지 않았는지도 확인하세요."}}
	case phaseFailed:
		return reason{hop: hopLaptop, action: actRetry, word: words{"Stopped", "중단됨"},
			title: words{"Connect stopped unexpectedly", "Connect가 예기치 않게 종료됨"},
			note:  words{"Retry. If this laptop stays offline, restart Windows.", "다시 시도하세요. 노트북 인터넷이 계속 안 되면 Windows를 다시 시작하세요."}}
	}
	if r := explain(s.detail); r.title != (words{}) {
		return r
	}
	// The engine's own words are all that is known about anything else.
	r := reason{hop: hopLaptop, action: actRetry, word: words{"Not connected", "연결 안 됨"},
		title: words{"Connection issue", "연결 문제"}, note: words{s.detail, s.detail}}
	if s.detail == "" {
		r.note = words{"Try connecting again.", "다시 연결해 주세요."}
	}
	return r
}
