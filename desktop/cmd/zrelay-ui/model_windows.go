package main

import (
	"encoding/hex"
	"strings"
)

type status struct {
	state, detail string
}

func event(line string) (status, bool) {
	prefix, rest, ok := strings.Cut(line, "\t")
	if !ok || prefix != "@zrelay" {
		return status{}, false
	}
	name, detail, ok := strings.Cut(rest, "\t")
	if !ok || strings.ContainsAny(detail, "\x00\r\n\t") {
		return status{}, false
	}
	switch name {
	case "pairing", "invalid", "searching", "approval", "connecting", "tunnel",
		"browser", "disconnected", "error", "fatal":
		return status{name, detail}, true
	}
	return status{}, false
}

func pairingCode(text string) string {
	code := strings.NewReplacer("-", "", " ", "").Replace(text)
	if _, err := hex.DecodeString(code); err != nil || len(code) != 12 {
		return ""
	}
	return strings.ToUpper(code)
}

type locale string

func (l locale) text(en, ko string) string {
	if l == "ko" {
		return ko
	}
	return en
}

func (l locale) describe(s status) (string, string) {
	t := l.text
	switch s.state {
	case "pairing", "invalid":
		if s.state == "invalid" {
			return t("Check the code", "코드 확인 필요"), t("Enter the 12 characters on the phone again. Use 0–9 and A–F.", "휴대전화의 12자리 코드를 다시 입력하세요. 숫자와 A~F만 사용할 수 있습니다.")
		}
		return t("Pair your phone", "휴대전화 등록"), t("Enter the 12-character code shown in zRelay on the phone.", "휴대전화의 zRelay에 표시된 12자리 연결 코드를 입력하세요.")
	case "searching":
		return t("Finding your phone…", "휴대전화 찾는 중…"), t("Join the phone’s Wi-Fi and check that automatic connection is enabled on the phone.", "휴대전화의 Wi-Fi에 연결하고 휴대전화에서 자동 연결 설정을 확인하세요.")
	case "approval":
		return t("Waiting for approval", "승인 대기 중"), t("Match the Connect code and this PC’s IP on your phone. Tap Allow once.", "휴대전화에서 Connect 기기 코드와 이 PC의 IP를 대조한 뒤 한 번 승인을 누르세요.")
	case "connecting":
		return t("Connecting…", "연결 중…"), t("All apps requires Windows approval for temporary routes and Cloudflare DNS.", "모든 앱 연결에는 임시 경로와 Cloudflare DNS를 위한 Windows 관리자 승인이 필요합니다.")
	case "tunnel":
		return t("All apps connected", "모든 앱 연결됨"), t("The phone tunnel is active for TCP, UDP and ping.", "휴대전화 터널로 TCP, UDP, ping을 사용합니다.")
	case "browser":
		return t("Browser proxy ready", "브라우저 프록시 준비됨"), t("Use the separate browser window. Approve this PC on the phone if prompted.", "별도 브라우저 창을 사용하세요. 휴대전화에서 승인 요청이 보이면 이 PC의 IP를 확인하고 승인하세요.")
	case "disconnected":
		return t("Reconnecting…", "다시 연결하는 중…"), t("Waiting for the phone to return to this Wi-Fi network.", "같은 Wi-Fi에서 휴대전화가 다시 감지되면 연결합니다.")
	case "error", "fatal":
		return t("Connection issue", "연결 문제"), s.detail
	case "stopping":
		return t("Disconnecting…", "연결 해제 중…"), t("Waiting for Connect to finish restoring settings.", "Connect가 설정을 복원하고 있습니다.")
	case "failed":
		return t("Connect stopped", "Connect 중단됨"), t("Check network settings before reconnecting.", "다시 연결하기 전에 네트워크 설정을 확인하세요.")
	case "missing":
		return t("Cannot start Connect", "Connect 실행 실패"), t("Extract the whole ZIP. Keep zRelay.exe and zRelay-Connect.exe in the same folder.", "ZIP 전체를 풀고 zRelay.exe와 zRelay-Connect.exe를 같은 폴더에 두세요.")
	default:
		return t("Ready to connect", "연결 준비됨"), t("Start Wi-Fi in zRelay on your phone and join it on this PC. Turn on All apps on the phone for a full tunnel.", "휴대전화에서 zRelay Wi-Fi를 열고 이 PC를 연결하세요. 전체 터널을 사용하려면 휴대전화에서 모든 앱을 켜세요.")
	}
}
