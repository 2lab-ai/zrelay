package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/2lab-ai/zrelay/desktop/internal/winroute"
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
	// A caller that sets keep receives the authorized helper once and gets
	// lost each time a tunnel is gone while the helper stays. It also sets
	// lost and failed.
	keep func(*helperLink)
	lost func(error)
	ui   uiEvents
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

var errHelperSilent = osError{
	"The network helper is not responding. Trying again.",
	"네트워크 도우미가 응답하지 않습니다. 다시 시도하고 있습니다.",
}

var errHelperStopped = osError{
	"The network helper stopped. Choose Retry.",
	"네트워크 도우미가 종료됐습니다. 다시 시도를 누르세요.",
}

var errPhoneKept = osError{
	"The saved phone was kept. Choose Retry to replace it.",
	"저장한 휴대폰을 그대로 두었습니다. 교체하려면 다시 시도를 누르세요.",
}

var errApprovalEnded = osError{
	"Phone approval or connection lost. Check Wi-Fi and allow this Mac again.",
	"휴대폰 승인 또는 연결이 끊겼습니다. Wi-Fi를 확인한 뒤 이 Mac을 다시 승인하세요.",
}

var errTunnelDNS = osError{
	"Could not set temporary DNS. Check VPN and DNS settings.",
	"임시 DNS를 설정하지 못했습니다. VPN과 DNS 설정을 확인하세요.",
}

var errTunnelRoutes = osError{
	"Check the phone’s Wi-Fi link and other VPN routes.",
	"휴대폰 Wi-Fi 연결과 다른 VPN 경로를 확인하세요.",
}

var errTunnelAdapter = osError{
	"Could not start the network adapter. Keep the files of the ZIP together and close other VPNs.",
	"네트워크 어댑터를 시작하지 못했습니다. ZIP의 파일을 한 폴더에 두고 다른 VPN을 종료하세요.",
}

// localFault is a reason that the user removes on this laptop.
func localFault(err error) bool {
	return errors.Is(err, errTunnelRoutes) || errors.Is(err, errTunnelDNS) || errors.Is(err, errTunnelAdapter)
}

// Only fixed control messages can become menu text. Never display tool output.
func menuFailureDetail(line string, fallback error) error {
	switch line {
	case "failure admin":
		return adminNeeded
	case "failure approval":
		return errApprovalEnded
	case "failure link":
		return errPhoneSilent
	case "failure rollback":
		return errMenuRollback
	case "failure dns":
		return errTunnelDNS
	case "failure adapter":
		return errTunnelAdapter
	case "failure routes":
		return errTunnelRoutes
	default:
		if base, detail, ok := winroute.Split(line); ok && base == "failure routes" {
			return fmt.Errorf("%w %s", errTunnelRoutes, detail)
		}
		return fallback
	}
}

// errCleanup is every way in which a helper left its cleanup unconfirmed.
var errCleanup = osError{
	"Could not confirm that network settings were restored. Check this laptop’s routes and DNS.",
	"네트워크 설정 복구를 확인하지 못했습니다. 노트북의 경로와 DNS를 확인하세요.",
}

// errPhoneLost is errPhoneSilent for a helper that Connect does not start again.
var errPhoneLost = osError{
	"Lost contact with the phone. Check Wi-Fi and retry.",
	"휴대폰과 연결이 끊겼습니다. Wi-Fi를 확인하고 다시 시도하세요.",
}

var errNewSession = osError{
	"The phone started a new sharing session.",
	"휴대폰에서 공유를 새로 시작했습니다.",
}

// connectReason names the same reasons for Windows, Linux and the terminal,
// which have neither the Mac menu nor its settings.
func connectReason(err error) error {
	switch {
	case errors.Is(err, errMenuRollback):
		return errCleanup
	case errors.Is(err, errHelperStopped):
		return osError{"The network helper stopped. Retry and allow it again.", "네트워크 도우미가 종료됐습니다. 다시 시도한 뒤 권한을 허용하세요."}
	case errors.Is(err, errApprovalEnded):
		return osError{"The phone’s approval ended. Allow this laptop on the phone again.", "휴대폰 승인이 끝났습니다. 휴대폰에서 이 노트북을 다시 승인하세요."}
	case errors.Is(err, errTunnelDNS) && runtime.GOOS == "linux":
		return osError{"Could not set temporary DNS. Turn on systemd-resolved and check other VPNs.", "임시 DNS를 설정하지 못했습니다. systemd-resolved를 켜고 다른 VPN을 확인하세요."}
	}
	return err
}
