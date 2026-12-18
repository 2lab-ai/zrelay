package main

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	stackTCPIdle = 2 * time.Hour
	stackUDPIdle = time.Minute
	stackDNSIdle = 5 * time.Second
	// One extra byte detects truncation on datagram reads.
	stackUDPSize = maxPacket + 1
)

var (
	stackTCPBuffers = sync.Pool{New: func() any { return make([]byte, 32*1024) }}
	stackUDPBuffers = sync.Pool{New: func() any { return make([]byte, stackUDPSize) }}
)

// One timer watches both directions. One-way downloads and SSH port forwards
// remain active as long as either side is making progress.
func bridgeStackFlow(ctx context.Context, local, remote net.Conn, datagram bool, idle time.Duration) {
	started := time.Now()
	var activity atomic.Int64
	done := make(chan error, 2)
	pump := func(dst, src net.Conn) {
		pool := &stackTCPBuffers
		if datagram {
			pool = &stackUDPBuffers
		}
		buf := pool.Get().([]byte)
		defer pool.Put(buf)
		for {
			n, readErr := src.Read(buf)
			if datagram && n == len(buf) {
				// Never forward a truncated datagram.
				continue
			}
			if n > 0 || datagram && readErr == nil {
				written, err := dst.Write(buf[:n])
				if err == nil && written != n {
					err = io.ErrShortWrite
				}
				if err != nil {
					done <- err
					return
				}
				activity.Store(int64(time.Since(started)))
			}
			if readErr != nil {
				if !datagram && readErr == io.EOF {
					if half, ok := dst.(interface{ CloseWrite() error }); ok {
						readErr = half.CloseWrite()
					}
				}
				done <- readErr
				return
			}
		}
	}
	go pump(local, remote)
	go pump(remote, local)
	timer := time.NewTimer(idle)
	defer timer.Stop()
	pending := 2
wait:
	for pending > 0 {
		select {
		case <-ctx.Done():
			break wait
		case <-timer.C:
			remaining := idle - (time.Since(started) - time.Duration(activity.Load()))
			if remaining <= 0 {
				break wait
			}
			timer.Reset(remaining)
		case err := <-done:
			pending--
			if err != nil {
				break wait
			}
		}
	}
	// Close unblocks both reads and writes, even if no further packet arrives.
	local.Close()
	remote.Close()
	for ; pending > 0; pending-- {
		<-done
	}
}
