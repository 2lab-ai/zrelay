package main

import (
	"net"

	"golang.org/x/sys/unix"
)

// unsentGate returns a wait for the moment when the kernel has fewer than limit
// bytes left that it has not sent. Data in flight does not count, so this
// limits delay without limiting speed.
func unsentGate(conn net.Conn) func(limit int) error {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return nil
	}
	raw, err := tcp.SyscallConn()
	if err != nil {
		return nil
	}
	current := 0
	poll := make([]unix.PollFd, 1)
	return func(limit int) error {
		return raw.Write(func(fd uintptr) bool {
			if limit != current {
				current = limit
				// Without it the kernel buffers as much as it likes.
				_ = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT, limit)
			}
			poll[0] = unix.PollFd{Fd: int32(fd), Events: unix.POLLOUT}
			n, err := unix.Poll(poll, 0)
			return n != 0 || err != nil // On an error, let the write itself decide.
		})
	}
}
