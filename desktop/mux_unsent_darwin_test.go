package main

import (
	"context"
	"net"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The phone stops reading. Whatever the kernel already holds goes first, so
// the backlog must wait in the carrier's own queue, where new work passes it.
func TestMuxBacklogStaysOutOfTheKernel(t *testing.T) {
	phone := localTCP(t)
	client := newMuxClient(context.Background(), relay{addr: phone.Addr().String()}, 32768)
	defer client.Close()
	first, _ := warmMuxLane(t, client, phone)
	c := first.c
	c.mu.Lock()
	var streams []*muxStream
	for _, s := range c.streams {
		streams = append(streams, s)
	}
	c.mu.Unlock()
	for _, s := range streams {
		if err := within(func() error { _, err := s.Write(make([]byte, muxCredit)); return err }); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := c.conn.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	held := func() (n int) {
		if err := raw.Control(func(fd uintptr) { n, err = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_NWRITE) }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var last, same int
	for end := time.Now().Add(5 * time.Second); same < 5; time.Sleep(20 * time.Millisecond) {
		c.mu.Lock()
		queued := c.queued
		c.mu.Unlock()
		if same++; queued != last {
			last, same = queued, 0
		}
		if time.Now().After(end) {
			t.Fatal("the backlog kept moving without a reader")
		}
	}
	if n := held(); last == 0 || n > paceStart+2*(muxTCPFrame+7) {
		t.Fatalf("kernel holds %d bytes of the backlog, %d left in the queue", n, last)
	}
}
