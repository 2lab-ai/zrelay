package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const discoveryPort = 48787

type observation struct {
	phone
	at time.Time
}

type phone struct {
	host, session, pin string
	port               int
	open, full         bool
	link               linkID
	liveness           bool
}

func (p phone) origin() string { return fmt.Sprintf("http://%s:%d/", p.host, p.port) }

func (p phone) sameSession(q phone) bool {
	return p.host == q.host && p.port == q.port && p.session == q.session && p.pin == q.pin && p.full == q.full
}

func private4(ip net.IP) bool { return ip.To4() != nil && ip.IsPrivate() }

func hex32(s string) bool {
	if len(s) != 32 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Every dynamic parameter used by the companion is covered by a fresh signature.
// No remote URLs, host names, browser flags or shell commands are accepted.
func parseReply(packet string, src *net.UDPAddr, local *net.IPNet, nonce string) (phone, bool) {
	if src == nil || src.Port != discoveryPort {
		return phone{}, false
	}
	return verifyStatement(packet, src.IP, local, nonce, false)
}
func verifyStatement(packet string, source net.IP, local *net.IPNet, nonce string, approval bool) (phone, bool) {
	if len(packet) > 512 || !peerOn(local, source) {
		return phone{}, false
	}
	kind := "ZR1"
	if approval {
		kind = "ZRA"
	}
	f := strings.Split(packet, " ")
	if len(f) != 8 || f[0] != kind || f[1] != nonce || !hex32(nonce) || f[2] != source.String() ||
		!hex32(f[4]) || len(f[5]) != 1 || f[5][0] < '0' || f[5][0] > '3' {
		return phone{}, false
	}
	port, err := strconv.Atoi(f[3])
	if err != nil || port < 1024 || port > 65535 || port == discoveryPort || f[3] != strconv.Itoa(port) {
		return phone{}, false
	}
	der, err := base64.StdEncoding.Strict().DecodeString(f[6])
	if err != nil || len(der) != 91 || base64.StdEncoding.EncodeToString(der) != f[6] {
		return phone{}, false
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return phone{}, false
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return phone{}, false
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(f[7])
	if err != nil || base64.StdEncoding.EncodeToString(sig) != f[7] {
		return phone{}, false
	}
	statement := strings.Join(f[:6], " ")
	if approval {
		// The phone signs the TCP peer it observed, never an address supplied
		// by the request. UDP discovery cannot produce an approval.
		statement += " " + local.IP.String()
	}
	sum := sha256.Sum256([]byte(statement))
	if !ecdsa.VerifyASN1(key, sum[:], sig) {
		return phone{}, false
	}
	pin := sha256.Sum256(der)
	flags := f[5][0] - '0'
	return phone{host: f[2], port: port, session: f[4], open: flags&1 != 0, full: flags&2 != 0, pin: fmt.Sprintf("%X", pin)}, true
}

func broadcast(local *net.IPNet) net.IP {
	ip := local.IP.To4()
	prefix, bits := local.Mask.Size()
	if !private4(ip) || bits != 32 || prefix < 16 || prefix > 30 {
		return nil
	}
	return net.IPv4(ip[0]|^local.Mask[0], ip[1]|^local.Mask[1], ip[2]|^local.Mask[2], ip[3]|^local.Mask[3])
}

func peerOn(local *net.IPNet, ip net.IP) bool {
	if local == nil || !private4(ip) || !local.Contains(ip) || ip.Equal(local.IP) {
		return false
	}
	bc := broadcast(local)
	return bc != nil && !ip.Equal(bc) && !ip.Equal(local.IP.Mask(local.Mask))
}

func networks() linkTable {
	all := make(linkTable)
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagBroadcast == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && broadcast(n) != nil {
				prefix, _ := n.Mask.Size()
				all[linkID{i.Index, i.HardwareAddr.String(), n.IP.String(), prefix}] = n
			}
		}
	}
	return all
}

// Gateways are scoped to the adapter that supplied them. Two active adapters
// can share the same private subnet without sharing their DHCP server.
type gatewayTable map[int][]net.IP

func (g gatewayTable) targets(link linkID, all linkTable) []net.IP {
	return destinations(all[link], g[link.index], nil)[1:]
}

// Never search a subnet. A manual address disables broadcast and gateway lookup.
func destinations(n *net.IPNet, gateways []net.IP, host net.IP) []net.IP {
	if host != nil {
		if peerOn(n, host) {
			return []net.IP{host}
		}
		return nil
	}
	out := []net.IP{broadcast(n)}
	for _, gw := range gateways {
		if !peerOn(n, gw) {
			continue
		}
		dup := false
		for _, v := range out {
			if v.Equal(gw) {
				dup = true
			}
		}
		if !dup {
			out = append(out, gw)
		}
	}
	return out
}

func probe(ctx context.Context, link linkID, targets []net.IP, own linkTable, replies chan<- observation) {
	if len(targets) == 0 || ctx.Err() != nil {
		return
	}
	local := own[link]
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: local.IP})
	if err != nil {
		return
	}
	defer conn.Close()
	// A new pairing attempt can interrupt a pending read on any adapter.
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-finished:
		}
	}()
	const timeout = 1250 * time.Millisecond
	started := time.Now()
	if err = conn.SetDeadline(started.Add(timeout)); err != nil {
		return
	}
	outstanding := map[string]net.IP{}
	for _, dest := range targets {
		if own.owns(dest) {
			continue
		}
		nonce, err := challengeNonce()
		if err != nil {
			return
		}
		if _, err = conn.WriteToUDP([]byte("ZR1 "+nonce), &net.UDPAddr{IP: dest, Port: discoveryPort}); err == nil {
			outstanding[nonce] = dest
		}
	}
	var buffer [513]byte
	for i := 0; i < 16 && len(outstanding) > 0 && ctx.Err() == nil; i++ {
		count, src, err := conn.ReadFromUDP(buffer[:])
		if err != nil || ctx.Err() != nil || elapsed(time.Now(), started, timeout) {
			return
		}
		if count < 37 || count == len(buffer) {
			continue
		}
		nonce := string(buffer[4:36])
		dest, ok := outstanding[nonce]
		if !ok || (!dest.Equal(broadcast(local)) && !dest.Equal(src.IP)) {
			continue
		}
		if own.owns(src.IP) {
			continue
		}
		if p, valid := parseReply(string(buffer[:count]), src, local, nonce); valid {
			p.link = link
			select {
			case replies <- observation{p, time.Now()}:
			case <-ctx.Done():
				return
			}
			delete(outstanding, nonce)
		}
	}
}

// Coalesce commands without blocking the watcher on network I/O.
func (m *monitor) rediscover() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// When paired, prefer direct probes on the original local link. Otherwise
// broadcast immediately while OS-specific DHCP lookup runs in parallel.
func (m *monitor) discover(ctx context.Context, host net.IP, replies chan<- observation) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		all := m.links()
		round, cancel := context.WithCancel(ctx)
		var group sync.WaitGroup
		start := func(link linkID, targets []net.IP) {
			if len(targets) == 0 {
				return
			}
			group.Add(1)
			go func() {
				defer group.Done()
				probe(round, link, targets, all, replies)
			}()
		}
		paired := m.paired(all, host)
		if paired != nil {
			// Direct challenges continue even if broadcast or DHCP discovery
			// stops working when the phone screen is locked.
			start(paired.link, []net.IP{net.ParseIP(paired.host)})
			if m.routers == nil && host == nil && paired.needsProof(time.Now()) {
				start(paired.link, []net.IP{broadcast(all[paired.link])})
			}
			if paired.needsProof(time.Now()) {
				group.Add(1)
				go func() { defer group.Done(); m.prove(round, *paired, replies) }()
			}
		} else if m.routers != nil {
			// Never let the fastest broadcast select a phone. Send only to
			// the Wi-Fi router, even if the user specified a host.
			routers := m.routers(round)
			for link := range all {
				targets := routers.targets(link, all)
				if len(targets) == 1 && (host == nil || targets[0].Equal(host)) {
					start(link, targets)
				}
			}
		} else {
			for link, n := range all {
				start(link, destinations(n, nil, host))
			}
		}
		if paired == nil && m.routers == nil && host == nil && len(all) > 0 {
			group.Add(1)
			go func() {
				defer group.Done()
				gateways := gatewayCandidates(round)
				for link := range all {
					start(link, gateways.targets(link, all))
				}
			}()
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		case <-m.wake:
			tick.Reset(3 * time.Second)
		}
		cancel()
		group.Wait()
	}
}
