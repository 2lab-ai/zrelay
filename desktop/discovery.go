package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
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
	open               bool
}

func (p phone) origin() string { return fmt.Sprintf("http://%s:%d/", p.host, p.port) }

func (p phone) sameSession(q phone) bool {
	return p.host == q.host && p.port == q.port && p.session == q.session && p.pin == q.pin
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
	if len(packet) > 512 || src == nil || src.Port != discoveryPort || !peerOn(local, src.IP) {
		return phone{}, false
	}
	f := strings.Split(packet, " ")
	if len(f) != 8 || f[0] != "ZR1" || f[1] != nonce || !hex32(nonce) || f[2] != src.IP.String() ||
		!hex32(f[4]) || (f[5] != "0" && f[5] != "1") {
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
	sum := sha256.Sum256([]byte(strings.Join(f[:6], " ")))
	if !ecdsa.VerifyASN1(key, sum[:], sig) {
		return phone{}, false
	}
	pin := sha256.Sum256(der)
	return phone{host: f[2], port: port, session: f[4], open: f[5] == "1", pin: fmt.Sprintf("%X", pin)}, true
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

func networks() []*net.IPNet {
	var all []*net.IPNet
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagBroadcast == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && broadcast(n) != nil {
				all = append(all, n)
			}
		}
	}
	return all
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

func probe(ctx context.Context, local *net.IPNet, targets []net.IP, own []*net.IPNet, replies chan<- observation) {
	if len(targets) == 0 {
		return
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: local.IP})
	if err != nil {
		return
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(1250 * time.Millisecond)); err != nil {
		return
	}
	outstanding := map[string]net.IP{}
	for _, dest := range targets {
		var r [16]byte
		if _, err = rand.Read(r[:]); err != nil {
			return
		}
		nonce := hex.EncodeToString(r[:])
		if _, err = conn.WriteToUDP([]byte("ZR1 "+nonce), &net.UDPAddr{IP: dest, Port: discoveryPort}); err == nil {
			outstanding[nonce] = dest
		}
	}
	var buffer [513]byte
	for i := 0; i < 16 && len(outstanding) > 0 && ctx.Err() == nil; i++ {
		count, src, err := conn.ReadFromUDP(buffer[:])
		if err != nil {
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
		self := false
		for _, n := range own {
			if n.IP.Equal(src.IP) {
				self = true
				break
			}
		}
		if self {
			continue
		}
		if p, valid := parseReply(string(buffer[:count]), src, local, nonce); valid {
			select {
			case replies <- observation{p, time.Now()}:
			case <-ctx.Done():
				return
			}
			delete(outstanding, nonce)
		}
	}
}

// Send broadcast immediately, while OS-specific DHCP lookup runs in parallel.
// Each unicast probe receives its own challenge and bound UDP socket.
func discover(ctx context.Context, host net.IP, replies chan<- observation) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		all := networks()
		var group sync.WaitGroup
		start := func(n *net.IPNet, targets []net.IP) {
			if len(targets) == 0 {
				return
			}
			group.Add(1)
			go func() {
				defer group.Done()
				probe(ctx, n, targets, all, replies)
			}()
		}
		for _, n := range all {
			start(n, destinations(n, nil, host))
		}
		if host == nil && len(all) > 0 {
			gateways := gatewayCandidates()
			if ctx.Err() != nil {
				return
			}
			for _, n := range all {
				start(n, destinations(n, gateways, nil)[1:])
			}
		}
		group.Wait()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
