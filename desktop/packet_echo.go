package main

import (
	"encoding/binary"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/checksum"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"net/netip"
)

// Return a candidate only for a complete, checksum-valid Echo request. The
// caller must withhold it until Android confirms a matching real Echo reply.
// The laptop's identifier, sequence and data stay local to the laptop.
func echoPacket(b []byte) (string, []byte) {
	if len(b) < 28 || len(b) > datagramMTU {
		return "", nil
	}
	off, ip, n, replyType := 20, 12, 4, byte(0)
	var initial uint16
	switch {
	case b[0] == 0x45 && b[9] == 1:
		if int(binary.BigEndian.Uint16(b[2:])) != len(b) || binary.BigEndian.Uint16(b[6:])&0x3fff != 0 || checksum.Checksum(b[:20], 0) != 0xffff || b[20] != 8 {
			return "", nil
		}
	case b[0]>>4 == 6 && b[6] == 58 && len(b) >= 48:
		off, ip, n, replyType = 40, 8, 16, 129
		if int(binary.BigEndian.Uint16(b[4:])) != len(b)-40 || b[40] != 128 {
			return "", nil
		}
		initial = header.PseudoHeaderChecksum(58, tcpip.AddrFromSlice(b[8:24]), tcpip.AddrFromSlice(b[24:40]), uint16(len(b)-40))
	default:
		return "", nil
	}
	dst, _ := netip.AddrFromSlice(b[ip+n : ip+2*n])
	if !dst.IsGlobalUnicast() || dst.IsPrivate() || b[off+1] != 0 || checksum.Checksum(b[off:], initial) != 0xffff {
		return "", nil
	}
	wire := append(make([]byte, packetOffset, len(b)+packetOffset), b...)
	p := wire[packetOffset:]
	copy(p[ip:ip+n], b[ip+n:ip+2*n])
	copy(p[ip+n:ip+2*n], b[ip:ip+n])
	if n == 4 {
		p[8], p[10], p[11] = 64, 0, 0
		binary.BigEndian.PutUint16(p[10:], ^checksum.Checksum(p[:20], 0))
	} else {
		p[7] = 64
	}
	p[off], p[off+2], p[off+3] = replyType, 0, 0
	binary.BigEndian.PutUint16(p[off+2:], ^checksum.Checksum(p[off:], initial))
	return dst.String(), wire
}

// packetTooBig answers a datagram above datagramMTU like a router would, so that the
// laptop sends smaller ones, or splits them. It returns nil for an IPv4 datagram that
// a router may split: that one can go on whole.
func packetTooBig(b []byte) []byte {
	if b[0]>>4 == 4 {
		size := int(b[0]&15) * 4
		if size < 20 || len(b) < size+8 || b[6]&0x40 == 0 {
			return nil
		}
		p := make([]byte, packetOffset+20+8+size+8)
		ip, message := header.IPv4(p[packetOffset:]), header.ICMPv4(p[packetOffset+20:])
		ip.Encode(&header.IPv4Fields{TotalLength: uint16(len(ip)), TTL: 64, Protocol: 1,
			SrcAddr: tcpip.AddrFromSlice(b[16:20]), DstAddr: tcpip.AddrFromSlice(b[12:16])})
		ip.SetChecksum(^ip.CalculateChecksum())
		message.SetType(header.ICMPv4DstUnreachable)
		message.SetCode(header.ICMPv4FragmentationNeeded)
		message.SetMTU(datagramMTU)
		copy(message[8:], b)
		message.SetChecksum(header.ICMPv4Checksum(message, 0))
		return p
	}
	// An answer may be as long as the smallest link of IPv6.
	p := make([]byte, packetOffset+header.IPv6MinimumMTU)
	ip, message := header.IPv6(p[packetOffset:]), header.ICMPv6(p[packetOffset+40:])
	src, dst := tcpip.AddrFromSlice(b[24:40]), tcpip.AddrFromSlice(b[8:24])
	ip.Encode(&header.IPv6Fields{PayloadLength: uint16(len(message)), TransportProtocol: 58, HopLimit: 64, SrcAddr: src, DstAddr: dst})
	message.SetType(header.ICMPv6PacketTooBig)
	message.SetMTU(datagramMTU)
	copy(message[8:], b)
	message.SetChecksum(header.ICMPv6Checksum(header.ICMPv6ChecksumParams{Header: message, Src: src, Dst: dst}))
	return p
}
