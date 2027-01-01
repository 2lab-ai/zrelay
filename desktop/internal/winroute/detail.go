// Package winroute carries only fixed stages and numeric Windows diagnostics
// between the privileged helper, the engine, and the window.
package winroute

import (
	"strconv"
	"strings"
)

const (
	Link           = "R01"
	Peer           = "R02"
	Adapter        = "R03"
	Table          = "R04"
	VirtualDefault = "R05"
	SplitDefault   = "R06"
	Resolver       = "R07"
	Interface4     = "R08"
	Interface6     = "R09"
	Config4        = "R10"
	Config6        = "R11"
	Address4       = "R12"
	Address6       = "R13"
	Route4         = "R14"
	Route6         = "R15"
	DNSPath        = "R16"
	Tunnel         = "R17"
)

type Detail struct {
	Stage string
	Code  uint32
	Index uint32
}

func (d Detail) String() string {
	s := "[" + d.Stage
	if d.Code != 0 {
		s += " E" + strconv.FormatUint(uint64(d.Code), 10)
	}
	if d.Index != 0 {
		s += " IF" + strconv.FormatUint(uint64(d.Index), 10)
	}
	return s + "]"
}

// Split accepts only the canonical suffix. Extra fields, arbitrary strings,
// control characters and out-of-range values are never reflected by the helper.
func Split(sentence string) (string, Detail, bool) {
	base, tag, found := strings.Cut(sentence, " [")
	if !found || len(tag) < 4 || len(tag) > 29 || !strings.HasSuffix(tag, "]") {
		return "", Detail{}, false
	}
	fields := strings.Split(tag[:len(tag)-1], " ")
	d := Detail{Stage: fields[0]}
	switch d.Stage {
	case Link, Peer, Adapter, Table, VirtualDefault, SplitDefault, Resolver,
		Interface4, Interface6, Config4, Config6, Address4, Address6, Route4, Route6, DNSPath, Tunnel:
	default:
		return "", Detail{}, false
	}
	for _, f := range fields[1:] {
		var dst *uint32
		switch {
		case strings.HasPrefix(f, "IF"):
			dst, f = &d.Index, f[2:]
		case strings.HasPrefix(f, "E"):
			dst, f = &d.Code, f[1:]
		default:
			return "", Detail{}, false
		}
		v, err := strconv.ParseUint(f, 10, 32)
		if err != nil {
			return "", Detail{}, false
		}
		*dst = uint32(v)
	}
	if d.String() != "["+tag {
		return "", Detail{}, false
	}
	return base, d, true
}
