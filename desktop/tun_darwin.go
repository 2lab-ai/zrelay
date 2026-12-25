package main

import (
	"io"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// By default macOS hands over one packet at a time: the next one leaves the
// adapter only after a read. For a fast upload that is a round trip between the
// kernel and Connect per packet, so more of them may wait for the read then.
const (
	utunPackets           = 16
	sysprotoControl       = 2  // sys/sys_domain.h
	utunMaxPendingPackets = 16 // net/if_utun.h

	utunLook  = 64   // packets that decide
	utunFull  = 1000 // bytes, the packet of an upload
	utunAgain = time.Second
	utunMost  = 16 * time.Second
)

// utunDevice reads all packets that wait during an upload, otherwise one at a time.
type utunDevice struct {
	tun.Device
	raw     syscall.RawConn
	waiting int // packets that may wait
	seen    int // since the last decision
	full    int
	changed time.Time
	pause   time.Duration // before the next try with more packets
}

func quickDevice(d tun.Device) tun.Device {
	raw, err := d.File().SyscallConn()
	if err != nil {
		return d
	}
	return &utunDevice{Device: d, raw: raw, waiting: 1}
}

func (d *utunDevice) BatchSize() int { return utunPackets }

func (d *utunDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	const family = 4 // bytes before each packet
	n, most, failed := 0, min(d.waiting, len(bufs)), error(nil)
	err := d.raw.Read(func(fd uintptr) bool {
		for n < most {
			size, err := unix.Read(int(fd), bufs[n][offset-family:])
			switch {
			case err == unix.EINTR:
				continue
			case err == unix.EAGAIN:
				return n > 0
			case err != nil:
				failed = os.NewSyscallError("read", err)
				return true
			case size == 0:
				failed = io.EOF
				return true
			case size > family:
				sizes[n] = size - family
				n++
			}
		}
		return true
	})
	if n > 0 {
		d.follow(sizes[:n])
		return n, nil // An error comes again with the next read.
	}
	if err != nil {
		return 0, os.ErrClosed
	}
	return 0, failed
}

// follow looks at the packets of the laptop. Full ones are an upload, and more of
// them may wait. If an app writes tiny pieces without Nagle's algorithm, one packet
// is better: while its pieces cannot leave, macOS joins them. They become full
// packets then, so the next try takes longer each time that they get small again.
func (d *utunDevice) follow(sizes []int) {
	for _, n := range sizes {
		d.seen++
		if n >= utunFull {
			d.full++
		}
	}
	if d.seen < utunLook {
		return
	}
	upload, now := d.full*4 >= d.seen, time.Now()
	d.seen, d.full = 0, 0
	switch since := now.Sub(d.changed); {
	case upload && d.waiting == 1 && since >= d.pause:
		d.allow(utunPackets)
	case !upload && d.waiting > 1:
		if d.pause = 2 * d.pause; since > utunAgain {
			d.pause = 0
		}
		d.pause = min(max(d.pause, utunAgain), utunMost)
		d.allow(1)
	default:
		return
	}
	d.changed = now
}

// allow sets how many packets may wait. Without the option there is one, as always.
func (d *utunDevice) allow(packets int) {
	d.waiting = packets
	_ = d.raw.Control(func(fd uintptr) {
		_ = unix.SetsockoptInt(int(fd), sysprotoControl, utunMaxPendingPackets, packets)
	})
}
