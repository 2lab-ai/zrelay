package main

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

type fileTUN struct {
	tun.Device
	file *os.File
}

func (d fileTUN) File() *os.File { return d.file }

// A pair of sockets stands for the adapter, which needs an administrator.
func TestUTUNReadsWhatWaits(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	unix.SetNonblock(fds[0], true)
	file := os.NewFile(uintptr(fds[0]), "")
	defer file.Close()
	defer unix.Close(fds[1])
	unix.SetsockoptInt(fds[0], unix.SOL_SOCKET, unix.SO_RCVBUF, 512<<10)
	unix.SetsockoptInt(fds[1], unix.SOL_SOCKET, unix.SO_SNDBUF, 512<<10)
	d := quickDevice(fileTUN{file: file})
	send := func(p ...byte) {
		if _, err := unix.Write(fds[1], append([]byte{0, 0, 0, 2}, p...)); err != nil {
			t.Error(err)
		}
	}
	bufs, sizes := make([][]byte, d.BatchSize()), make([]int, d.BatchSize())
	for i := range bufs {
		bufs[i] = make([]byte, packetOffset+tunnelMTU)
	}
	next := byte(0)
	read := func(want int) {
		t.Helper()
		n, err := d.Read(bufs, sizes, packetOffset)
		if n != want || err != nil {
			t.Fatalf("read %d packets, not %d: %v", n, want, err)
		}
		for i := range n {
			if got := bufs[i][packetOffset : packetOffset+sizes[i]]; !bytes.Equal(got, bytes.Repeat([]byte{next}, int(next)+1)) {
				t.Fatalf("packet %d: %x", next, got)
			}
			next++
		}
	}
	packets := func(from, to int) {
		for i := from; i < to; i++ {
			send(bytes.Repeat([]byte{byte(i)}, i+1)...)
		}
	}
	packets(0, 2*utunPackets+3)
	send() // without a packet
	read(utunPackets)
	read(utunPackets)
	read(3)
	go func() {
		time.Sleep(50 * time.Millisecond)
		packets(2*utunPackets+3, 2*utunPackets+4)
	}()
	read(1) // waits for it
	go func() {
		time.Sleep(50 * time.Millisecond)
		file.Close()
	}()
	if n, err := d.Read(bufs, sizes, packetOffset); n != 0 || !errors.Is(err, os.ErrClosed) {
		t.Fatalf("after the end: %d packets, %v", n, err)
	}
}
