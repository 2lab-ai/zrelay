package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
)

// Every line of the engine is untrusted text of limited length.
const (
	lineLimit   = 4096
	detailLimit = 240 // characters that can reach the window
	statsLimit  = 512
)

type status struct {
	state, detail string
}

// readEvents drops a line that is too long as a whole, so its end can never
// pass for an event.
func readEvents(in io.Reader, report func(status)) error {
	lines := bufio.NewReaderSize(in, lineLimit)
	long := false
	for {
		line, err := lines.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			long = true
			continue
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !long {
			if s, ok := event(strings.TrimRight(string(line), "\r\n")); ok {
				report(s)
			}
		}
		long = false
	}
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
	case "linkstats":
		return status{name, detail}, len(detail) <= statsLimit
	case "pairing", "invalid", "searching", "approval", "connecting", "tunnel",
		"browser", "disconnected", "error", "fatal":
		return status{name, clean(detail)}, true
	}
	return status{}, false
}

// clean keeps visible characters only. Control, direction and zero-width
// characters could make a message look like something else.
func clean(text string) string {
	kept := []rune(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "")))
	if len(kept) > detailLimit {
		kept = append(kept[:detailLimit-1], '…')
	}
	return strings.TrimSpace(string(kept))
}

// linkStats holds the counters that the window shows.
type linkStats struct {
	V       int    `json:"v"`
	PhoneUs int64  `json:"phoneUs"`
	Active  int    `json:"active"`
	Pending int    `json:"pending"`
	Limit   int    `json:"limit"`
	TCP     int    `json:"tcp"`
	Up      uint64 `json:"up"`
	Down    uint64 `json:"down"`
}

func parseStats(detail string) (linkStats, bool) {
	var v linkStats
	if len(detail) > statsLimit || json.Unmarshal([]byte(detail), &v) != nil {
		return linkStats{}, false
	}
	ok := v.V == 1 && v.PhoneUs >= 0 && v.PhoneUs <= 1500000 &&
		v.Limit >= 16 && v.Limit <= 32768 && v.Active >= 0 && v.Active <= v.Limit &&
		v.Pending >= 0 && v.Pending <= v.Active && v.TCP >= 0 && v.TCP <= v.Active
	return v, ok
}

// request is what a person compares with the phone before allowing it.
type request struct{ code, address string }

var requestText = regexp.MustCompile(`^([0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}) · ([0-9.]{7,15})$`)

func parseRequest(detail string) (request, bool) {
	part := requestText.FindStringSubmatch(detail)
	if part == nil {
		return request{}, false
	}
	address, err := netip.ParseAddr(part[2])
	return request{part[1], part[2]}, err == nil && address.Is4()
}

func pairingCode(text string) string {
	code := strings.NewReplacer("-", "", " ", "").Replace(text)
	if _, err := hex.DecodeString(code); err != nil || len(code) != 12 {
		return ""
	}
	return strings.ToUpper(code)
}
