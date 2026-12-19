package main

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestLocalLatencyRequiresFreshApproval(t *testing.T) {
	p := verifiedTestPeer()
	p.full = true
	for _, mode := range []string{"verified", "denied", "identity only", "lost", "inactive", "unpaired"} {
		t.Run(mode, func(t *testing.T) {
			var received []string
			m := &monitor{links: func() linkTable { return linkTable{p.link: sampleNetwork()} }, ui: func(state, detail string) {
				us, err := strconv.Atoi(detail)
				if state != "latency" || err != nil || us < 0 || us > 1500000 {
					t.Fatal(state, detail)
				}
				received = append(received, detail)
			}}
			if mode != "unpaired" {
				m.current.Store(&observation{p, time.Now()})
			}
			m.tunnelReady.Store(mode != "inactive")
			m.phoneLatency(context.Background(), p, func(ctx context.Context, peer phone, local *net.IPNet, approval bool) proofResult {
				if !approval || peer != p || local == nil {
					t.Fatal("invalid local challenge")
				}
				switch mode {
				case "inactive", "unpaired":
					t.Fatal("inactive link contacted")
				case "lost":
					m.current.Store(nil)
				case "denied":
					return invalidProof
				case "identity only":
					return identityProof
				}
				return approvalProof
			})
			if (mode == "verified") != (len(received) == 1) {
				t.Fatal(received)
			}
		})
	}
}
