package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip/header"
)

func openSourceCarrier(t *testing.T, phone *net.TCPListener, option string) *net.TCPConn {
	t.Helper()
	c := receiveMuxRequest(t, phone)
	if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\nX-ZRelay-Mux: 1\r\nX-ZRelay-Capacity: 32768\r\n"+option+"\r\n"); err != nil {
		t.Fatal(err)
	}
	return c
}

func readSourceOpen(t *testing.T, c net.Conn, id uint32, target []byte) uint16 {
	t.Helper()
	var h [7]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		t.Fatal(err)
	}
	if h[0] != 9 || binary.BigEndian.Uint32(h[1:]) != id || int(binary.BigEndian.Uint16(h[5:])) != len(target)+2 {
		t.Fatalf("expected source-aware UDP open, got frame type %d, length %d", h[0], binary.BigEndian.Uint16(h[5:]))
	}
	body := make([]byte, len(target)+2)
	if _, err := io.ReadFull(c, body); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body[:len(target)], target) {
		t.Fatal("destination changed in source-aware open")
	}
	token := binary.BigEndian.Uint16(body[len(target):])
	if token == 0 {
		t.Fatal("zero source token")
	}
	return token
}

const udpOffer = "X-ZRelay-UDP-Source: 1\r\n"

func TestMuxSourceNegotiatesBothResponses(t *testing.T) {
	for _, tc := range []struct {
		name, status, carrier string
		shared                bool
	}{
		{"both", "1", udpOffer, true}, {"absent", "", udpOffer, false}, {"carrier absent", "1", "", false},
		{"unsupported status", "2", udpOffer, false}, {"duplicate status", "1, 1", udpOffer, false},
		{"duplicate carrier", "1", udpOffer + udpOffer, false}, {"unknown carrier", "1", "X-ZRelay-UDP-Source: 2\r\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/status" {
					t.Error("unexpected status request")
				}
				w.Header().Set("X-ZRelay-Mux", "1")
				w.Header().Set("X-ZRelay-Capacity", "32768")
				if tc.status != "" {
					w.Header().Set("X-ZRelay-UDP-Source", tc.status)
				}
				fmt.Fprint(w, "approved")
			}))
			defer server.Close()
			p := phone{host: "127.0.0.1", port: server.Listener.Addr().(*net.TCPAddr).Port, full: true, link: linkID{address: "127.0.0.1"}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			limit, udpSource, approved := relayCapabilities(ctx, p)
			if !approved || limit != 32768 {
				t.Fatal("optional source feature blocked approved mux")
			}
			phone := localTCP(t)
			s := newPacketSession(ctx, relay{addr: phone.Addr().String(), muxCapacity: limit, udpSource: udpSource})
			d := &memoryTUN{inbound: make(chan []byte, 1), outbound: make(chan []byte, 1), done: make(chan struct{})}
			t.Cleanup(func() { close(d.done) })
			startForward(t, func(run context.Context) error { stop := context.AfterFunc(run, cancel); defer stop(); return s.run(d) })
			d.inbound <- pressureDatagram(51799, 443, "one")
			c := openSourceCarrier(t, phone, tc.carrier)
			if !tc.shared {
				expectMuxFrame(t, c, 2, 1, "\x01\x01\x01\x01\x01\xbb")
				sendMuxFrame(t, c, 3, 1, "")
				expectMuxFrame(t, c, 4, 1, "one")
				if s.snapshot().UDPShared {
					t.Fatal("reported unnegotiated UDP sharing")
				}
				return
			}
			first := readSourceOpen(t, c, 1, []byte{1, 1, 1, 1, 1, 187})
			sendMuxFrame(t, c, 3, 1, "")
			expectMuxFrame(t, c, 4, 1, "one")
			if !s.snapshot().UDPShared {
				t.Fatal("negotiated UDP lane absent")
			}
			// Grow past a lane-width change. Each destination gets its own
			// logical stream but must use the first origin's source token.
			for i := 2; i <= 36; i++ {
				src := uint16(51799)
				if i == 36 {
					src++
				}
				pkt := append(make([]byte, 8), "two"...)
				header.UDP(pkt).Encode(&header.UDPFields{SrcPort: src, DstPort: uint16(i), Length: uint16(len(pkt))})
				d.inbound <- laptopPacket("192.0.2.2", 17, pkt, 6)
				token := readSourceOpen(t, c, uint32(i), []byte{192, 0, 2, 2, 0, byte(i)})
				if (token == first) != (i < 36) {
					t.Fatalf("wrong UDP source association at stream %d", i)
				}
				sendMuxFrame(t, c, 3, uint32(i), "")
				expectMuxFrame(t, c, 4, uint32(i), "two")
			}
			d.inbound <- laptopTCP(header.TCPFlagSyn, 10, 0, "")
			tcp := openSourceCarrier(t, phone, udpOffer)
			expectMuxFrame(t, tcp, 1, 1, "\x01\x01\x01\x01\xff\xff")
			if got := s.snapshot(); got.Lanes != 2 || !got.UDPShared {
				t.Fatalf("bulk TCP mixed with UDP %+v", got)
			}
			c.Close()
			deadline := time.Now().Add(time.Second)
			for s.snapshot().UDPShared {
				if time.Now().After(deadline) {
					t.Fatal("dead UDP carrier still reported")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}

func TestMuxSourceCarrierRefusal(t *testing.T) {
	for _, status := range []string{"503 Service Unavailable", "403 Forbidden", "200 OK"} {
		t.Run(status, func(t *testing.T) {
			phone := localTCP(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			client := newMuxClient(ctx, relay{addr: phone.Addr().String(), udpSource: true}, 32768)
			defer client.Close()
			done := make(chan error, 1)
			go func() { _, err := client.openTCP(ctx, "192.0.2.1:443"); done <- err }()
			tcp := openSourceCarrier(t, phone, udpOffer)
			expectMuxFrame(t, tcp, 1, 1, "\xc0\x00\x02\x01\x01\xbb")
			sendMuxFrame(t, tcp, 3, 1, "")
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			open := func(port int) {
				go func() { _, err := client.openUDPFrom(ctx, fmt.Sprintf("192.0.2.2:%d", port), 51800); done <- err }()
			}
			open(20)
			udp := receiveMuxRequest(t, phone)
			fmt.Fprintf(udp, "HTTP/1.1 %s\r\nContent-Length: 0\r\n\r\n", status)
			udp.Close()
			if status != "503 Service Unavailable" {
				if err := <-done; err != errMuxProtocol {
					t.Fatalf("denial retried or ignored: %v", err)
				}
				return
			}
			first := readSourceOpen(t, tcp, 2, []byte{192, 0, 2, 2, 0, 20})
			sendMuxFrame(t, tcp, 3, 2, "")
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			// The retry window may lapse while an originating socket is in use.
			time.Sleep(275 * time.Millisecond)
			open(21)
			if readSourceOpen(t, tcp, 3, []byte{192, 0, 2, 2, 0, 21}) != first {
				t.Fatal("fallback changed a live UDP mapping")
			}
			sendMuxFrame(t, tcp, 3, 3, "")
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMuxSourceIPv6(t *testing.T) {
	phone := localTCP(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := newMuxClient(ctx, relay{addr: phone.Addr().String(), udpSource: true}, 32768)
	defer client.Close()
	done := make(chan error, 1)
	go func() { _, err := client.openUDPFrom(ctx, "[2001:db8::5]:443", 65535); done <- err }()
	c := openSourceCarrier(t, phone, udpOffer)
	target := []byte{32, 1, 13, 184, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 1, 187}
	if readSourceOpen(t, c, 1, target) == 65535 {
		t.Fatal("sent the local socket port")
	}
	sendMuxFrame(t, c, 3, 1, "")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	go func() { _, err := client.openUDPFrom(ctx, "[2001:db8::5]:443", 0); done <- err }()
	old := openSourceCarrier(t, phone, udpOffer)
	expectMuxFrame(t, old, 2, 1, string(target))
	sendMuxFrame(t, old, 3, 1, "")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestMuxSourceTokenRange(t *testing.T) {
	client := newMuxClient(context.Background(), relay{}, 32768)
	defer client.Close()
	for _, ipv6 := range []bool{false, true} {
		var used [1 << 16]bool
		for port := 1; port <= 65535; port++ {
			id := client.udpToken(ipv6, uint16(port))
			if id == 0 || int(id) == port || used[id] || id != client.udpToken(ipv6, uint16(port)) {
				t.Fatal("invalid, duplicated or unstable source token")
			}
			used[id] = true
		}
	}
}
