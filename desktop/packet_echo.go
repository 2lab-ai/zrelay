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
	if len(b) < 28 || len(b) > tunnelMTU {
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
