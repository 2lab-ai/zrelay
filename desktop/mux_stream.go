package main

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

var _ tcpStream = (*muxStream)(nil)

// Queue payloads on demand. Neither the receive window nor the UDP maximum
// is allocated up front for each idle socket.
type muxStream struct {
	c                        *muxCarrier
	id                       uint32
	udp                      bool
	from                     laptopPort
	out                      []muxFrame // for the carrier, oldest first
	waiting, share           int        // bytes in out, bytes left in this turn
	listed                   bool       // in one of the carrier's lists
	writeMu                  sync.Mutex
	ready, readFIN, writeFIN bool
	send, recv               int
	over                     int // see countLocked
	flow                     creditFlow
	queue                    [][]byte
	bytes                    int
	changed                  chan struct{}
	readBy, writeBy          time.Time
	asked                    time.Time // TCP open or first DNS query
	dns                      bool      // waiting for the first DNS reply
	err                      error
}

type muxFrame struct {
	b  []byte
	at time.Time
}

func (s *muxStream) loadLocked() *muxLoad {
	if s.udp {
		return &s.c.udp
	}
	return &s.c.tcp
}

func (s *muxStream) popLocked() []byte {
	b := s.out[0].b
	s.out[0] = muxFrame{}
	s.out = s.out[1:]
	s.waiting -= len(b)
	load := s.loadLocked()
	load.frames--
	load.bytes -= len(b)
	s.c.forgetLocked(b)
	return b
}

// expireLocked drops datagrams that waited too long, which tells their sender to
// slow down. One packet's worth always stays, so a link that pauses delays a DNS
// query but does not lose it.
func (s *muxStream) expireLocked() {
	if !s.udp {
		return
	}
	now := s.c.client.now()
	for len(s.out) > 1 && s.waiting > datagramMTU && now.Sub(s.out[0].at) > muxDatagramAge {
		s.popLocked()
	}
}

// admitLocked makes room for a datagram frame of n bytes and reports whether it
// may be queued.
//
//   - A flow with muxDatagrams waiting gives up its oldest one.
//   - Once the carrier's queue is half full, so does a flow with several
//     datagrams and more than one packet's worth waiting. A pair of queries
//     therefore stays whole.
//   - Once the carrier has no room, the longest UDP queue gives up its oldest
//     datagram, provided that the queue is longer than one packet or that the
//     datagram is old. Otherwise the new datagram is lost.
func (s *muxStream) admitLocked(n int) bool {
	s.expireLocked()
	c := s.c
	half := c.tcp.frames+c.udp.frames >= muxQueueFrames/2 || c.tcp.bytes+c.udp.bytes >= muxQueueBytes/2
	if len(s.out) >= muxDatagrams || half && len(s.out) > 1 && s.waiting > datagramMTU {
		s.popLocked()
	}
	for c.noRoomLocked(c.udp, n) {
		longest := c.longestLocked()
		if longest == nil || longest.waiting <= datagramMTU && c.client.now().Sub(longest.out[0].at) <= muxDatagramAge {
			return false
		}
		longest.popLocked()
	}
	return true
}

func (s *muxStream) signalLocked() {
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

func (s *muxStream) waitLocked(ctx context.Context, space bool, deadline time.Time) error {
	if s.changed == nil {
		s.changed = make(chan struct{})
	}
	event := s.changed
	c := s.c
	var capacity <-chan struct{}
	if space {
		if c.space == nil {
			c.space = make(chan struct{})
		}
		capacity = c.space
	}
	c.mu.Unlock()
	defer c.mu.Lock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-event:
		return nil
	case <-capacity:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timeout:
		return os.ErrDeadlineExceeded
	}
}

func (s *muxStream) retireLocked(err error, reset bool) {
	if s.err != nil {
		return
	}
	c := s.c
	s.err = err
	delete(c.streams, s.id)
	c.client.live.Add(-1)
	c.buffered -= s.bytes
	s.queue = nil
	s.bytes, s.recv = 0, 0
	s.countLocked()
	c.unclaimLocked(s.from)
	// After an orderly close the rest is still delivered. After a reset
	// nobody reads it.
	if closed := s.writeFIN && s.readFIN; !closed || !reset {
		for len(s.out) > 0 {
			s.popLocked()
		}
		if reset {
			c.queueLocked(muxReset, s.id, nil)
		}
	}
	s.signalLocked()
}

func (s *muxStream) frameLocked(typ byte, b []byte) bool {
	switch typ {
	case muxReset:
		s.retireLocked(errMuxReset, false)
	case muxBusy:
		if s.ready {
			return false
		}
		s.retireLocked(errRelayBusy, false)
	case muxReady:
		if s.ready {
			return false
		}
		s.ready = true
		if !s.udp {
			s.answeredLocked()
		}
	case muxFin:
		if !s.ready || s.udp || s.readFIN {
			return false
		}
		s.readFIN = true
	case muxWindow:
		if !s.ready || s.udp {
			return false
		}
		inc := binary.BigEndian.Uint32(b)
		most := muxCredit
		if s.c.large {
			most = muxCreditMost
		}
		if inc == 0 || inc > uint32(most-s.send) {
			return false
		}
		s.send += int(inc)
	case muxData:
		if !s.ready || s.readFIN {
			return false
		}
		if !s.udp {
			if len(b) == 0 || len(b) > muxTCPFrame || len(b) > s.recv {
				return false
			}
			s.recv -= len(b)
			if s.c.large {
				if ask := s.c.client.credit.arrive(s.c.client.now(), len(b), &s.flow); ask != 0 {
					s.c.queueLocked(muxAsk, ask, nil)
				}
			}
		} else if s.dns && !s.asked.IsZero() {
			s.dns = false
			s.answeredLocked()
		}
		if s.c.buffered+len(b) > muxStoreBytes || s.udp && len(s.queue) >= 16 {
			// Never stop reading an entire carrier for a stalled consumer.
			if !s.udp {
				s.retireLocked(errMuxReset, true)
			}
			return true
		}
		s.bytes += len(b)
		s.c.buffered += len(b)
		if n := len(s.queue); !s.udp && n > 0 && len(s.queue[n-1])+len(b) <= muxTCPFrame {
			s.queue[n-1] = append(s.queue[n-1], b...)
		} else {
			s.queue = append(s.queue, b)
		}
	default:
		return false
	}
	s.signalLocked()
	return true
}

func (s *muxStream) answeredLocked() {
	now := s.c.client.now()
	s.c.client.paths.add(now, now.Sub(s.asked))
}

func (s *muxStream) readPacket(limit int) ([]byte, error) {
	c := s.c
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if s.err != nil {
			return nil, s.err
		}
		if !s.readBy.IsZero() && !time.Now().Before(s.readBy) {
			return nil, os.ErrDeadlineExceeded
		}
		if len(s.queue) == 0 && s.readFIN {
			return nil, io.EOF
		}
		if len(s.queue) > 0 {
			break
		}
		if err := s.waitLocked(c.client.ctx, false, s.readBy); err != nil {
			return nil, err
		}
	}
	b := s.queue[0]
	if !s.udp && len(b) > limit {
		s.queue[0] = b[limit:]
		b = b[:limit]
	} else {
		s.queue[0] = nil
		s.queue = s.queue[1:]
	}
	c.buffered -= len(b)
	s.bytes -= len(b)
	if !s.udp {
		s.creditLocked()
	}
	return b, nil
}

func (s *muxStream) Read(p []byte) (int, error) {
	if len(p) == 0 && !s.udp {
		return 0, nil
	}
	b, err := s.readPacket(len(p))
	return copy(p, b), err
}

func (s *muxStream) Write(p []byte) (int, error) {
	if s.udp && len(p) > maxDatagram {
		return 0, io.ErrShortBuffer
	}
	if !s.udp && len(p) == 0 {
		return 0, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	c := s.c
	c.mu.Lock()
	defer c.mu.Unlock()
	written := 0
	for {
		if s.err != nil {
			return written, s.err
		}
		if s.writeFIN {
			return written, io.ErrClosedPipe
		}
		if !s.writeBy.IsZero() && !time.Now().Before(s.writeBy) {
			return written, os.ErrDeadlineExceeded
		}
		if s.dns && s.asked.IsZero() {
			s.asked = c.client.now()
		}
		if s.udp {
			if !s.admitLocked(muxHeader + len(p)) {
				return len(p), nil // Lost, as on any crowded link.
			}
		} else if full := c.fullLocked(); full || s.send == 0 {
			if err := s.waitLocked(c.client.ctx, full, s.writeBy); err != nil {
				return written, err
			}
			continue
		}
		n := len(p)
		if !s.udp {
			n = min(len(p), s.send, muxTCPFrame)
			s.send -= n
		}
		c.queueLocked(muxData, s.id, p[:n])
		written += n
		p = p[n:]
		if len(p) == 0 {
			return written, nil
		}
	}
}

func (s *muxStream) CloseWrite() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if s.udp {
		return s.closeLocked()
	}
	if !s.writeFIN {
		s.writeFIN = true
		s.c.queueLocked(muxFin, s.id, nil)
	}
	return nil
}

func (s *muxStream) closeLocked() error {
	s.retireLocked(net.ErrClosed, true)
	return nil
}

func (s *muxStream) Close() error {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.closeLocked()
}
func (s *muxStream) LocalAddr() net.Addr  { return s.c.conn.LocalAddr() }
func (s *muxStream) RemoteAddr() net.Addr { return s.c.conn.RemoteAddr() }

func (s *muxStream) setDeadlines(t time.Time, read, write bool) error {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if read {
		s.readBy = t
	}
	if write {
		s.writeBy = t
	}
	s.signalLocked()
	return nil
}
func (s *muxStream) SetDeadline(t time.Time) error      { return s.setDeadlines(t, true, true) }
func (s *muxStream) SetReadDeadline(t time.Time) error  { return s.setDeadlines(t, true, false) }
func (s *muxStream) SetWriteDeadline(t time.Time) error { return s.setDeadlines(t, false, true) }

// TCP pumps should not retain an io.Copy scratch buffer per direction per
// idle flow. Send queued data directly and grow uploads only under load.
func (s *muxStream) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for {
		p, err := s.readPacket(muxTCPFrame)
		if err == io.EOF {
			return total, nil
		}
		if err != nil {
			return total, err
		}
		n, err := w.Write(p)
		total += int64(n)
		if err != nil {
			return total, err
		}
		if n != len(p) {
			return total, io.ErrShortWrite
		}
	}
}

func (s *muxStream) ReadFrom(r io.Reader) (int64, error) {
	var total int64
	b := make([]byte, 1024)
	for {
		n, readErr := r.Read(b)
		if n > 0 {
			written, err := s.Write(b[:n])
			total += int64(written)
			if err != nil {
				return total, err
			}
			if n == len(b) && n < muxTCPFrame {
				b = make([]byte, muxTCPFrame)
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}
