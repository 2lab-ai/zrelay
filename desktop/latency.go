package main

import (
	"context"
	"net"
	"strconv"
	"time"
)

// Compare the signed phone response with an independently measured peer RTT.
// Never forward the peer address to the phone or renew an idle approval.
func (m *monitor) phoneLatency(ctx context.Context, p phone, check func(context.Context, phone, *net.IPNet, bool) proofResult) {
	links := m.links()
	if !links.contains(p) || !m.matches(p) || !m.tunnelReady.Load() || ctx.Err() != nil {
		return
	}
	start := time.Now()
	proof := check(ctx, p, links[p.link], true)
	delay := time.Since(start)
	if proof == approvalProof && !elapsed(time.Now(), start, 1500*time.Millisecond) &&
		ctx.Err() == nil && m.matches(p) && m.tunnelReady.Load() && m.links().contains(p) {
		m.ui.emit("latency", strconv.FormatInt(delay.Microseconds(), 10))
	}
}
