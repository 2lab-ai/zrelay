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
	state func(bool)
	ui    uiEvents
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
