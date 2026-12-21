package main

import (
	"fmt"
	"io"
	"strings"
)

// The front end owns the child's stdin. Closing it ends the session, even if
// the phone has already been paired. Status never carries a pairing secret.
type uiEvents func(state, detail string)

func (send uiEvents) emit(state, detail string) {
	if send != nil {
		send(state, detail)
	}
}

func uiStream(out io.Writer) uiEvents {
	return func(state, detail string) {
		detail = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(detail)
		fmt.Fprintf(out, "@zrelay\t%s\t%s\n", state, detail)
	}
}

type helperEvents struct {
	authorized func() bool
	changed    bool
	state      func(bool)
	failed     func(error)
	ui         uiEvents
}

// Only the privileged helper can confirm that routes and DNS are ready.
func (send uiEvents) helperEvent(p phone) helperEvents {
	return helperEvents{ui: send, state: func(ready bool) {
		if ready {
			send.emit("tunnel", p.host)
		} else {
			send.emit("error", msg("Network helper stopped. Check permissions and retry.", "네트워크 연결이 중단됐습니다. 권한을 확인한 뒤 다시 시도하세요."))
		}
	}}
}

var errMenuRollback = osError{
	"Could not restore network settings. Check routes and DNS in macOS.",
	"네트워크 설정 복구를 확인하지 못했습니다. macOS의 경로와 DNS를 확인하세요.",
}

// Only fixed control messages can become menu text. Never display tool output.
func menuFailureDetail(line string, fallback error) error {
	switch line {
	case "failure admin":
		return adminNeeded
	case "failure approval":
		return osError{"Phone approval or connection lost. Check Wi-Fi and allow this Mac again.", "휴대전화 승인 또는 연결이 끊겼습니다. Wi-Fi를 확인한 뒤 이 Mac을 다시 승인하세요."}
	case "failure rollback":
		return errMenuRollback
	case "failure primary":
		return osError{"Could not verify the temporary default route. Turn off that option and retry.", "임시 기본 경로를 확인할 수 없습니다. 해당 옵션을 끄고 다시 시도하세요."}
	case "failure dns":
		return osError{"Could not set temporary DNS. Check VPN and DNS settings.", "임시 DNS를 설정하지 못했습니다. VPN과 DNS 설정을 확인하세요."}
	case "failure routes":
		return osError{"Check the phone’s Wi-Fi link and other VPN routes.", "휴대전화 Wi-Fi 연결과 다른 VPN 경로를 확인하세요."}
	default:
		return fallback
	}
}
