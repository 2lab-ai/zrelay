package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"time"
)

const linkStatsPrefix = "linkstats\t"

// A closed set of session counters. Never copy helper output directly to
// the UI: it may contain network addresses or other diagnostic detail.
type linkStats struct {
	V         int    `json:"v"`
	PhoneUs   int64  `json:"phoneUs"`
	Via       string `json:"via"`
	Active    int    `json:"active"`
	Pending   int    `json:"pending"`
	DNS       int    `json:"dns"`
	Limit     int    `json:"limit"`
	Busy      uint64 `json:"busy"`
	Lanes     int    `json:"lanes"`
	Iface     string `json:"iface"`
	Link      string `json:"link"`
	Primary   bool   `json:"primary"`
	Up        uint64 `json:"up"`
	Down      uint64 `json:"down"`
	TCP       int    `json:"tcp"`
	UDP       int    `json:"udp"`
	UDPShared bool   `json:"udpShared"`
}

var safeDevice = regexp.MustCompile(`^(utun[0-9]{1,5}|zrelay0|zRelay|en[0-9]{1,5}|eth[0-9]{1,5}|wlan[0-9]{1,5})$`)

func deviceLabel(name string) string {
	if safeDevice.MatchString(name) {
		return name
	}
	return ""
}

func (s *packetSession) snapshot() linkStats {
	p := s.flows
	p.mu.Lock()
	v := linkStats{V: 1, Via: "direct", Active: p.active.used, Pending: p.pending.used, DNS: p.active.dns, Limit: p.limit, Busy: p.busy, TCP: p.tcp, UDP: p.active.used - p.tcp}
	p.mu.Unlock()
	v.Up, v.Down = s.up.Load(), s.down.Load()
	if m := s.mux; m != nil {
		v.Via = "mux"
		m.mu.Lock()
		for i := range m.lanes {
			if c := m.lanes[i].carrier; c != nil {
				select {
				case <-c.done:
				default:
					v.Lanes++
					if c == m.udpLane && c.udpSource {
						v.UDPShared = true
					}
				}
			}
		}
		m.mu.Unlock()
	}
	return v
}

func decodeLinkStats(b []byte) (string, bool) {
	var v linkStats
	if len(b) > 512 || json.Unmarshal(b, &v) != nil || v.V != 1 || v.PhoneUs < 0 || v.PhoneUs > 1500000 ||
		v.Iface != deviceLabel(v.Iface) || v.Link != deviceLabel(v.Link) || v.Active < 0 || v.Active > muxMaxFlows ||
		v.TCP < 0 || v.TCP > v.Active || v.UDP != v.Active-v.TCP || v.Pending < 0 || v.Pending > v.Active || v.DNS < 0 || v.DNS > v.Active ||
		v.Limit < 16 || v.Limit > muxMaxFlows || v.Lanes < 0 || v.Lanes > muxCarriers || v.UDPShared && v.Lanes == 0 {
		return "", false
	}
	switch v.Via {
	case "direct":
		if v.Lanes != 0 || v.Limit > maxRelayFlows || v.Active > maxRelayFlows {
			return "", false
		}
	case "mux":
		if v.Active > v.Limit || v.Pending > muxMaxOpening {
			return "", false
		}
	default:
		return "", false
	}
	// The two ends run the same executable. Canonical encoding also
	// excludes missing, duplicate and unexpected fields.
	out, err := json.Marshal(v)
	return string(out), err == nil && bytes.Equal(out, b)
}

func (v linkStats) writeTo(c net.Conn) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err = c.SetWriteDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
		return err
	}
	defer c.SetWriteDeadline(time.Time{})
	_, err = fmt.Fprintf(c, "%s%s\n", linkStatsPrefix, b)
	return err
}
