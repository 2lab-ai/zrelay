package main

import (
	"bytes"
	"encoding/binary"
	"net/netip"

	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/checksum"
	"github.com/metacubex/gvisor/pkg/tcpip/header"
)

var (
	stackLocal4 = netip.MustParseAddr(tunnelSource4IP)
	stackLocal6 = netip.MustParseAddr(tunnelSource6IP)
)

// Restrict the remote side to public unicast. IsGlobalUnicast alone includes
// private, shared and documentation addresses. Reject mapped and transition
// addresses rather than interpreting a second, embedded destination.
func stackPublicIP(ip netip.Addr) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is4() {
		a := ip.As4()
		switch a[0] {
		case 0:
			return false
		case 100:
			return a[1] < 64 || a[1] > 127
		case 192:
			return !(a[1] == 0 && (a[2] == 0 || a[2] == 2) || a[1] == 88 && a[2] == 99)
		case 198:
			return !(a[1] == 18 || a[1] == 19 || a[1] == 51 && a[2] == 100)
		case 203:
			return !(a[1] == 0 && a[2] == 113)
		}
		return a[0] < 224
	}
	a := ip.As16()
	return a[0]&0xe0 == 0x20 &&
		!(a[0] == 0x20 && a[1] == 0x01 && (a[2] < 2 || a[2] == 0x0d && a[3] == 0xb8)) &&
		!(a[0] == 0x20 && a[1] == 0x02) && !(a[0] == 0x3f && a[1] == 0xff && a[2] < 16)
}

type stackPacket struct {
	network tcpip.NetworkProtocolNumber
	target  netip.Addr
	echo    bool
}

// Validate the host's source address and destination before netstack can create
// an endpoint. Accept plain, unfragmented packets only. In particular, no echo
// request can reach a local ICMP handler and generate a synthetic ping result.
func inspectStackPacket(b []byte) (stackPacket, bool) {
	var p stackPacket
	if len(b) < 20 || len(b) > systemTunnelMTU {
		return p, false
	}
	var next byte
	var addresses, segment []byte
	switch b[0] >> 4 {
	case 4:
		if b[0] != 0x45 || int(binary.BigEndian.Uint16(b[2:])) != len(b) ||
			binary.BigEndian.Uint16(b[6:])&0xbfff != 0 || b[8] == 0 ||
			netip.AddrFrom4([4]byte(b[12:16])) != stackLocal4 ||
			checksum.Checksum(b[:20], 0) != 0xffff {
			return p, false
		}
		p.network = header.IPv4ProtocolNumber
		p.target = netip.AddrFrom4([4]byte(b[16:20]))
		next, addresses, segment = b[9], b[12:20], b[20:]
	case 6:
		if len(b) < 40 || int(binary.BigEndian.Uint16(b[4:])) != len(b)-40 ||
			b[7] == 0 || netip.AddrFrom16([16]byte(b[8:24])) != stackLocal6 {
			return p, false
		}
		p.network = header.IPv6ProtocolNumber
		p.target = netip.AddrFrom16([16]byte(b[24:40]))
		next, addresses, segment = b[6], b[8:40], b[40:]
	default:
		return p, false
	}
	if !stackPublicIP(p.target) || len(segment) < 8 {
		return p, false
	}
	switch next {
	case 1:
		p.echo = p.target.Is4() && segment[0] == 8 && segment[1] == 0 &&
			checksum.Checksum(segment, 0) == 0xffff
		return p, p.echo
	case 6:
		if len(segment) < 20 || segment[12]>>4 < 5 || int(segment[12]>>4)*4 > len(segment) {
			return p, false
		}
	case 17:
		if int(binary.BigEndian.Uint16(segment[4:])) != len(segment) {
			return p, false
		}
	default:
		return p, false
	}
	if binary.BigEndian.Uint16(segment) == 0 || binary.BigEndian.Uint16(segment[2:]) == 0 {
		return p, false
	}
	if next == 17 && binary.BigEndian.Uint16(segment[6:]) == 0 {
		return p, p.target.Is4() // UDP checksum omission is permitted only on IPv4.
	}
	// Both pseudo-headers reduce to address bytes plus protocol and length
	// for packets shorter than 64 KiB. The remaining words are zero.
	sum := checksum.Checksum(addresses, uint16(len(segment))+uint16(next))
	return p, checksum.Checksum(segment, sum) == 0xffff
}

// Only accept the matching real reply. Reuse the pooled IPv4 request storage
// after the relay has finished reading it, replacing all ICMP bytes.
func stackEchoReply(packet, reply []byte) bool {
	if len(packet) < 28 || len(reply) != len(packet)-20 || reply[0] != 0 || reply[1] != 0 ||
		checksum.Checksum(reply, 0) != 0xffff || !bytes.Equal(packet[24:], reply[4:]) {
		return false
	}
	source := [4]byte(packet[12:16])
	copy(packet[12:16], packet[16:20])
	copy(packet[16:20], source[:])
	packet[8] = 64
	packet[10], packet[11] = 0, 0
	checksum.Put(packet[10:], ^checksum.Checksum(packet[:20], 0))
	copy(packet[20:], reply)
	return true
}
