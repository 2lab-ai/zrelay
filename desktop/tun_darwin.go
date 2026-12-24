package main

import (
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

// By default macOS hands over one packet at a time: the next one leaves the
// adapter only after a read. For a fast upload that is a round trip between the
// kernel and Connect per packet. So more of them may wait for the read. The kernel
// has 512 KB for them, which is several times as much as they need.
const (
	utunPackets           = 64
	sysprotoControl       = 2  // sys/sys_domain.h
	utunMaxPendingPackets = 16 // net/if_utun.h
)

// utunDevice reads all packets that wait, up to utunPackets.
type utunDevice struct {
	tun.Device
	raw syscall.RawConn
}

func quickDevice(d tun.Device) tun.Device {
	raw, err := d.File().SyscallConn()
	if err != nil {
		return d
	}
	// Without the option there is one packet at a time, as before.
	_ = raw.Control(func(fd uintptr) {
		_ = unix.SetsockoptInt(int(fd), sysprotoControl, utunMaxPendingPackets, utunPackets)
	})
	return &utunDevice{d, raw}
}

func (d *utunDevice) BatchSize() int { return utunPackets }

func (d *utunDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	const family = 4 // bytes before each packet
	n, failed := 0, error(nil)
	err := d.raw.Read(func(fd uintptr) bool {
		for n < len(bufs) {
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
		return n, nil // An error comes again with the next read.
	}
	if err != nil {
		return 0, os.ErrClosed
	}
	return 0, failed
}
